package spm

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"time"
	_ "time/tzdata" // Asia/Jakarta tersedia di semua mesin
)

// Mode menentukan tingkat identitas pada ekspor.
type Mode string

const (
	// ModeTerbatas: nama dan NIK tersamar. Satu-satunya mode untuk indikator sensitif.
	ModeTerbatas Mode = "terbatas"
	// ModeLengkap: nama dan NIK asli, hanya untuk indikator non-sensitif.
	ModeLengkap Mode = "lengkap"
)

// Pemenuhan adalah status pemenuhan standar.
type Pemenuhan string

const (
	Terpenuhi       Pemenuhan = "Terpenuhi"
	Belum           Pemenuhan = "Belum"
	TidakDiketahui  Pemenuhan = "Tidak diketahui"
	formatTanggalID           = "2006-01-02"
)

// wib adalah zona waktu pemformatan tanggal bukti.
var wib = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return l
	}
	return time.FixedZone("WIB", 7*3600)
}()

// BarisSumber adalah masukan dari pemanggil. Medan alamat rinci, Ekstra, serta identitas asli tidak pernah disalin ke
// BarisBukti dan ditandai json:"-" agar tidak ikut terserialisasi.
type BarisSumber struct {
	PasienID  string    `json:"-"`
	Nama, NIK string    `json:"-"`
	Tanggal   time.Time `json:"tanggal"`
	Pemenuhan Pemenuhan `json:"pemenuhan"`
	Desa      string    `json:"desa"`
	Kecamatan string    `json:"kecamatan"`

	Jalan  string            `json:"-"`
	RT     string            `json:"-"`
	RW     string            `json:"-"`
	NoHP   string            `json:"-"`
	Ekstra map[string]string `json:"-"`
}

// BarisBukti adalah satu baris ekspor. Hanya kolom daftar putih; tidak ada field SOAP, resep, diagnosis, jalan, RT/RW, HP.
type BarisBukti struct {
	PseudonymID string `json:"pseudonym_id"`
	Indikator   string `json:"indikator"`
	Tanggal     string `json:"tanggal"`
	Pemenuhan   string `json:"pemenuhan"`
	Desa        string `json:"desa"`
	Kecamatan   string `json:"kecamatan"`
	Nama        string `json:"nama,omitempty"`
	NIK         string `json:"nik,omitempty"`
}

// KolomCSV adalah urutan kolom CSV.
var KolomCSV = []string{"pseudonym_id", "indikator", "tanggal", "pemenuhan", "desa", "kecamatan", "nama", "nik"}

// Hasil adalah keluaran Ekspor. Barisnya tidak diekspor: satu-satunya jalan data keluar adalah TulisCSV atau
// MarshalJSON pada Hasil yang hanya dibuat Ekspor setelah audit tercatat.
type Hasil struct{ baris []BarisBukti }

// Jumlah mengembalikan banyak baris.
func (h *Hasil) Jumlah() int {
	if h == nil {
		return 0
	}
	return len(h.baris)
}

// MarshalJSON menyerialisasi baris sebagai larik JSON.
func (h Hasil) MarshalJSON() ([]byte, error) {
	if h.baris == nil {
		return []byte("[]"), nil
	}
	b, err := json.Marshal(h.baris)
	if err != nil {
		return nil, fmt.Errorf("spm: menyerialisasi hasil: %w", err)
	}
	return b, nil
}

// siapkan memvalidasi dan mengubah baris sumber untuk tepat satu indikator.
func siapkan(indikator string, sumber []BarisSumber, kunci []byte, mode Mode) ([]BarisBukti, error) {
	ind, err := CariIndikator(indikator)
	if err != nil {
		return nil, err
	}
	if mode != ModeTerbatas && mode != ModeLengkap {
		return nil, fmt.Errorf("spm: mode %q tidak dikenal", mode)
	}
	if ind.Sensitif && mode == ModeLengkap {
		return nil, fmt.Errorf("spm: mode lengkap ditolak untuk indikator sensitif %s", ind.Kode)
	}
	if err := kunciSah(kunci); err != nil {
		return nil, err
	}
	hasil := make([]BarisBukti, 0, len(sumber))
	for i, s := range sumber {
		if s.Tanggal.IsZero() {
			return nil, fmt.Errorf("spm: baris %d: tanggal kosong", i)
		}
		switch s.Pemenuhan {
		case Terpenuhi, Belum, TidakDiketahui:
		default:
			return nil, fmt.Errorf("spm: baris %d: pemenuhan %q tidak valid", i, s.Pemenuhan)
		}
		pid, err := Pseudonim(kunci, ind.Kode, s.PasienID)
		if err != nil {
			return nil, fmt.Errorf("spm: baris %d: %w", i, err)
		}
		al, err := AlamatTerbatas(s.Desa, s.Kecamatan)
		if err != nil {
			return nil, fmt.Errorf("spm: baris %d: %w", i, err)
		}
		b := BarisBukti{PseudonymID: pid, Indikator: ind.Kode, Tanggal: s.Tanggal.In(wib).Format(formatTanggalID),
			Pemenuhan: string(s.Pemenuhan), Desa: al.Desa, Kecamatan: al.Kecamatan}
		if mode == ModeLengkap {
			b.Nama, b.NIK = strings.TrimSpace(s.Nama), strings.TrimSpace(s.NIK)
		} else {
			b.Nama, b.NIK = SamarkanNama(s.Nama), SamarkanNIK(s.NIK)
		}
		hasil = append(hasil, b)
	}
	return hasil, nil
}

// TulisCSV menulis baris ke CSV. Sel yang diawali = + - @ tab atau CR diberi awalan apostrof (injeksi rumus
// spreadsheet); apostrof itu tampil literal di spreadsheet.
func (h *Hasil) TulisCSV(w io.Writer) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(KolomCSV); err != nil {
		return fmt.Errorf("spm: tulis csv: %w", err)
	}
	if h != nil {
		for _, b := range h.baris {
			rec := []string{b.PseudonymID, b.Indikator, b.Tanggal, b.Pemenuhan, b.Desa, b.Kecamatan, b.Nama, b.NIK}
			for i, v := range rec {
				if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
					rec[i] = "'" + v
				}
			}
			if err := cw.Write(rec); err != nil {
				return fmt.Errorf("spm: tulis csv: %w", err)
			}
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("spm: tulis csv: %w", err)
	}
	return nil
}

// Aksi audit.
const (
	AksiEksporBukti = "EXPORT_SPM_EVIDENCE"
	// AksiEksporDitolak dicatat untuk percobaan ekspor yang ditolak kebijakan.
	AksiEksporDitolak = "DENIED " + AksiEksporBukti
)

// Pencatat adalah antarmuka audit minimal.
type Pencatat interface {
	Catat(aksi, target string) error
}

func pencatatNil(p Pencatat) bool {
	if p == nil {
		return true
	}
	switch v := reflect.ValueOf(p); v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Func, reflect.Slice, reflect.Chan, reflect.Interface:
		return v.IsNil()
	}
	return false
}

// panggilCatat memanggil pencatat tanpa pernah menjalankan panic ke pemanggil.
func panggilCatat(p Pencatat, aksi, target string) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("spm: pencatat audit gagal tak terduga")
		}
	}()
	if err := p.Catat(aksi, target); err != nil {
		return fmt.Errorf("spm: mencatat audit: %w", err)
	}
	return nil
}

func bersihAuditField(nama, v string) error {
	if strings.TrimSpace(v) == "" || strings.ContainsAny(v, ";=\r\n") {
		return fmt.Errorf("spm: %s audit kosong atau tidak valid", nama)
	}
	return nil
}

func tulisAudit(p Pencatat, aksi, pelaku, fasilitasID, indikator, mode string, jumlah int) error {
	if pencatatNil(p) {
		return errors.New("spm: pencatat audit tidak tersedia")
	}
	if err := bersihAuditField("pelaku", pelaku); err != nil {
		return err
	}
	if err := bersihAuditField("fasilitas", fasilitasID); err != nil {
		return err
	}
	target := fmt.Sprintf("indikator=%s;mode=%s;baris=%d;fasilitas=%s;pelaku=%s", indikator, mode, jumlah, fasilitasID, pelaku)
	if err := panggilCatat(p, aksi, target); err != nil {
		return fmt.Errorf("spm: catat audit: %w", err)
	}
	return nil
}

// Catat menulis audit ekspor. Target hanya memuat indikator, mode, jumlah baris, fasilitas, dan pelaku. Mode harus
// ModeTerbatas atau ModeLengkap; pelaku dan fasilitasID tidak boleh kosong atau memuat ; = CR LF.
func Catat(p Pencatat, pelaku, fasilitasID, indikator string, mode Mode, jumlah int) error {
	if _, err := CariIndikator(indikator); err != nil {
		return err
	}
	if mode != ModeTerbatas && mode != ModeLengkap {
		return fmt.Errorf("spm: mode %q tidak dikenal", mode)
	}
	return tulisAudit(p, AksiEksporBukti, pelaku, fasilitasID, indikator, string(mode), jumlah)
}

// catatTolak mencatat penolakan; galat penolakan asli tetap dikembalikan walau pencatatan gagal.
func catatTolak(p Pencatat, pelaku, fasilitasID, indikator string, mode Mode, jumlah int, tolak error) error {
	ind := "tak_dikenal"
	if _, err := CariIndikator(indikator); err == nil {
		ind = indikator
	}
	m := "tidak_valid"
	if mode == ModeTerbatas || mode == ModeLengkap {
		m = string(mode)
	}
	if err := tulisAudit(p, AksiEksporDitolak, pelaku, fasilitasID, ind, m, jumlah); err != nil {
		return errors.Join(tolak, err)
	}
	return tolak
}

// Ekspor menyiapkan baris, mencatat audit, lalu baru mengembalikan Hasil. Bila audit gagal, tidak ada data keluar.
// Penolakan kebijakan (indikator tak dikenal, mode tak dikenal, mode lengkap pada indikator sensitif) dicatat sebagai
// "DENIED EXPORT_SPM_EVIDENCE". fasilitasID adalah id Puskesmas/unit asal data (isolasi tenant).
func Ekspor(p Pencatat, pelaku, fasilitasID, indikator string, sumber []BarisSumber, kunci []byte, mode Mode) (*Hasil, error) {
	ind, err := CariIndikator(indikator)
	if err != nil {
		return nil, catatTolak(p, pelaku, fasilitasID, indikator, mode, len(sumber), err)
	}
	if mode != ModeTerbatas && mode != ModeLengkap {
		return nil, catatTolak(p, pelaku, fasilitasID, indikator, mode, len(sumber), fmt.Errorf("spm: mode %q tidak dikenal", mode))
	}
	if ind.Sensitif && mode == ModeLengkap {
		return nil, catatTolak(p, pelaku, fasilitasID, indikator, mode, len(sumber),
			fmt.Errorf("spm: mode lengkap ditolak untuk indikator sensitif %s", ind.Kode))
	}
	baris, err := siapkan(indikator, sumber, kunci, mode)
	if err != nil {
		return nil, err
	}
	if err := Catat(p, pelaku, fasilitasID, indikator, mode, len(baris)); err != nil {
		return nil, err
	}
	return &Hasil{baris: baris}, nil
}
