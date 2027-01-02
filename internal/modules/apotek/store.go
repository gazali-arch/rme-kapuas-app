package apotek

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// BarisSerah adalah satu obat pada penyerahan: jumlah diminta resep, diberikan, dan batch yang dipakai.
type BarisSerah struct {
	KFA     string    `json:"kfa"`
	Nama    string    `json:"nama"`
	Dosis   string    `json:"dosis,omitempty"`
	Aturan  string    `json:"aturan,omitempty"`
	Diminta int       `json:"diminta"`
	Diberi  int       `json:"diberi"`
	Alokasi []Alokasi `json:"alokasi,omitempty"`
	// TebusLuar: obat ditandai dokter "tebus di luar (stok kosong)". Tidak memotong stok dan bukan kekurangan stok.
	TebusLuar bool `json:"tebus_luar,omitempty"`
	// Racikan: baris induk resep racikan (Diminta dan Diberi dalam satuan jadi, tanpa alokasi stok). Bahan-bahannya
	// mengikuti sebagai baris BahanRacik yang memotong stok. Racikan dibuat semua-atau-tidak: bila stok salah satu bahan
	// kurang, tidak ada bahan yang dipotong dan induk tercatat Diberi 0. Bentuk: lihat rajal.BentukResepRacikan.
	Racikan bool   `json:"racikan,omitempty"`
	Bentuk  string `json:"bentuk,omitempty"`
	// BahanRacik: satu bahan racikan. Diminta adalah stok yang dipotong (bulat); Hitung adalah kebutuhan tepat;
	// Rincian adalah masukan dokter yang dipakai menghitung; KurangBahan adalah kekurangan stok bahan ini.
	BahanRacik  bool   `json:"bahan_racik,omitempty"`
	Hitung      string `json:"hitung,omitempty"`
	Rincian     string `json:"rincian,omitempty"`
	Narkotika   bool   `json:"narkotika,omitempty"`
	KurangBahan int    `json:"kurang_bahan,omitempty"`
}

// Kurang menyatakan selisih yang belum dapat diberikan karena stok tidak cukup. Baris tebus luar selalu 0. Baris bahan
// racikan melaporkan kekurangan stok bahannya sendiri, sedangkan induk racikan melaporkan seluruh racikan yang tidak
// dapat dibuat.
func (b BarisSerah) Kurang() int {
	switch {
	case b.TebusLuar:
		return 0
	case b.BahanRacik:
		return b.KurangBahan
	}
	return b.Diminta - b.Diberi
}

// TanpaJumlah menyatakan jumlah obat belum diisi penulis resep; obat ini tidak diserahkan sebelum dikonfirmasi.
func (b BarisSerah) TanpaJumlah() bool { return b.Diminta <= 0 }

// Penyerahan adalah catatan obat yang diserahkan untuk satu kunjungan.
type Penyerahan struct {
	VID       string       `json:"vid"`
	Unit      string       `json:"facility_id"`
	Waktu     time.Time    `json:"waktu"`
	OlehID    string       `json:"oleh_id"`
	OlehNama  string       `json:"oleh_nama"`
	OlehPeran string       `json:"oleh_peran"`
	Penerima  string       `json:"penerima"`
	Telaah    []string     `json:"telaah"`
	Catatan   string       `json:"catatan,omitempty"`
	Baris     []BarisSerah `json:"baris"`
	Lokasi    string       `json:"lokasi,omitempty"` // kosong: Apotek; "desa:<kode>": diserahkan di Pustu
}

// Penyimpan menulis stok dan penyerahan ke database. Serahkan wajib atomik: semua potongan stok, mutasi, dan catatan
// penyerahan tersimpan bersama atau tidak sama sekali.
type Penyimpan interface {
	AdaStok(ctx context.Context) (bool, error)
	TambahStok(ctx context.Context, b Batch) (int64, error)
	MuatStok(ctx context.Context) ([]Batch, error)
	MuatPenyerahan(ctx context.Context, sejak time.Time) ([]Penyerahan, error)
	Serahkan(ctx context.Context, p Penyerahan, visitedAt time.Time) error
	Terima(ctx context.Context, b Batch, keterangan, oleh string) (int64, error)
	Koreksi(ctx context.Context, unit string, id int64, lama, baru int, jenis, alasan, oleh string) error
	EditCepat(ctx context.Context, unit string, id int64, nama, kfa string, lama, baru int, alasan, oleh string) error
	MutasiTerbaru(ctx context.Context, unit string, sejak time.Time, batas int) ([]Mutasi, error)
	RekapMutasi(ctx context.Context, unit string, awal, akhir time.Time) ([]RekapMutasi, error)
	RekapPemakaian(ctx context.Context, unit string, sejak, sampai time.Time) ([]PemakaianObat, error)
	Kirim(ctx context.Context, d Distribusi, langkah []Langkah) ([]int64, error)
	TerimaKiriman(ctx context.Context, d Distribusi, langkah []Langkah) ([]int64, error)
	MuatDistribusi(ctx context.Context, sejak time.Time) ([]Distribusi, error)
	KirimSBBK(ctx context.Context, sb SBBK) (string, []int64, error)
	MuatSBBK(ctx context.Context, sejak time.Time) ([]SBBK, error)
	SBBKByNomor(ctx context.Context, nomor string) (SBBK, bool, error)
	KoreksiSBBK(ctx context.Context, k SBBKKoreksi) (string, []int64, error)
	MuatSBBKKoreksi(ctx context.Context, sejak time.Time) ([]SBBKKoreksi, error)
	SBBKKoreksiBySBBK(ctx context.Context, sbbkNomor string) (SBBKKoreksi, bool, error)
	SimpanPengajuanLPLPO(ctx context.Context, p PengajuanLPLPO) error
	SetujuiPengajuanLPLPO(ctx context.Context, p PengajuanLPLPO) error
	MuatPengajuanLPLPO(ctx context.Context, sejak time.Time) ([]PengajuanLPLPO, error)
}

// Galat penyerahan yang boleh ditampilkan.
var (
	ErrSudahDiserahkan = errors.New("obat untuk kunjungan ini sudah diserahkan")
	ErrBelumSelesai    = errors.New("resep belum dapat diproses: pemeriksaan belum diselesaikan dan ditandatangani")
	ErrTanpaResep      = errors.New("kunjungan ini tidak memiliki resep")
	ErrTelaah          = errors.New("lengkapi ketiga telaah resep (administratif, farmasetik, klinis) sebelum menyerahkan")
	ErrPenerima        = errors.New("tulis nama penerima obat")
	ErrStokBerubah     = errors.New("stok berubah saat diproses; muat ulang halaman lalu ulangi")
)

// TelaahResep adalah tiga aspek telaah resep (Permenkes 74/2016 tentang standar pelayanan kefarmasian di Puskesmas).
var TelaahResep = []struct{ Kode, Nama, Ket string }{
	{"administratif", "Administratif", "Identitas pasien, umur, berat badan, nama dokter, tanggal resep"},
	{"farmasetik", "Farmasetik", "Bentuk dan kekuatan sediaan, dosis, jumlah, stabilitas"},
	{"klinis", "Klinis", "Indikasi, alergi, duplikasi, interaksi, kontraindikasi"},
}

// Store menyimpan stok dan penyerahan di memori, ditulis lebih dulu ke Penyimpan bila dipasang.
type Store struct {
	mu     sync.Mutex
	rj     *rajal.Store
	stok   map[string][]*Batch // per Puskesmas
	serah  map[string]Penyerahan
	mutasi []Mutasi // mode tanpa database
	// distribusi adalah kiriman obat ke Pustu (urut waktu kirim); distUrut mencegah tabrakan ID pada mikrodetik sama.
	distribusi []*Distribusi
	distUrut   int
	// sbbk adalah surat bukti barang keluar GFK (urut waktu); sbbkUrut menghitung nomor urut per tahun (mode tanpa database).
	sbbk           []*SBBK
	sbbkUrut       map[int]int
	sbbkKoreksi    map[string]*SBBKKoreksi // kunci: nomor SBBK asal
	sbbkKorUrut    map[int]int
	lplpoPengajuan map[string]*PengajuanLPLPO // kunci: unit|YYYY-MM
	sbbkDikoreksi  PemberitahuSBBKDikoreksi   // nil di mode tanpa database; lihat SetSBBKDikoreksi
	simpan         Penyimpan
	retur          PenyimpanRetur // nil tanpa database: retur obat rawat inap nonaktif (retur.go)
	rawat          SumberRawat    // catatan rawat inap untuk pengajuan retur
	nextID         int64
	Now            func() time.Time
	// Param adalah parameter LPLPO berversi (dimuat saat server mulai).
	Param []ParameterLPLPO
}

// NewStore membuat Store dengan stok contoh di setiap Puskesmas (prototipe).
func NewStore(rj *rajal.Store) *Store {
	s := &Store{
		rj: rj, stok: map[string][]*Batch{}, serah: map[string]Penyerahan{},
		sbbkUrut: map[int]int{}, sbbkKoreksi: map[string]*SBBKKoreksi{}, sbbkKorUrut: map[int]int{},
		lplpoPengajuan: map[string]*PengajuanLPLPO{}, Now: rj.Lk.Now,
	}
	for _, b := range s.contoh() {
		s.nextID++
		b.ID = s.nextID
		cp := b
		s.stok[b.Unit] = append(s.stok[b.Unit], &cp)
	}
	return s
}

// contoh menyusun stok dummy: dua batch per obat paket resep contoh (ED dekat dan jauh), ditambah satu batch
// kedaluwarsa pada obat pertama untuk menunjukkan bahwa batch kedaluwarsa tidak dipakai.
func (s *Store) contoh() []Batch {
	now := s.Now()
	hari := func(n int) time.Time {
		y, m, d := now.AddDate(0, 0, n).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	var out []Batch
	// GFK Kabupaten menyimpan stok jauh lebih besar daripada Puskesmas (sumber SBBK).
	for _, kfa := range s.rj.Cat.KFAPaket() {
		nama := kfa
		if o, ok := s.rj.Cat.Obat(kfa); ok {
			nama = o.Nama
		}
		kode := kfa[max(0, len(kfa)-4):]
		out = append(out,
			Batch{Unit: UnitGFK, KFA: kfa, Nama: nama, Batch: "GFK" + kode + "A", ED: hari(120), Jumlah: 5000},
			Batch{Unit: UnitGFK, KFA: kfa, Nama: nama, Batch: "GFK" + kode + "B", ED: hari(700), Jumlah: 20000})
	}
	for _, u := range s.rj.Lk.Units {
		for i, kfa := range s.rj.Cat.KFAPaket() {
			nama := kfa
			if o, ok := s.rj.Cat.Obat(kfa); ok {
				nama = o.Nama
			}
			kode := kfa[max(0, len(kfa)-4):]
			out = append(out,
				Batch{Unit: u.ID, KFA: kfa, Nama: nama, Batch: "DMY" + kode + "A", ED: hari(40), Jumlah: 20},
				Batch{Unit: u.ID, KFA: kfa, Nama: nama, Batch: "DMY" + kode + "B", ED: hari(400), Jumlah: 300})
			if i == 0 {
				out = append(out, Batch{Unit: u.ID, KFA: kfa, Nama: nama, Batch: "DMY" + kode + "X", ED: hari(-10), Jumlah: 50})
			}
		}
	}
	return out
}

// PakaiPenyimpan menyambungkan Store ke database: stok contoh disalin bila tabel stok masih kosong (lingkungan uji),
// lalu stok dan penyerahan 90 hari terakhir dimuat.
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan, isiContoh bool) error {
	ada, err := p.AdaStok(ctx)
	if err != nil {
		return fmt.Errorf("periksa stok: %w", err)
	}
	if !ada && isiContoh {
		for _, b := range s.contoh() {
			if _, err := p.TambahStok(ctx, b); err != nil {
				return fmt.Errorf("salin stok contoh: %w", err)
			}
		}
	}
	stok, err := p.MuatStok(ctx)
	if err != nil {
		return fmt.Errorf("muat stok: %w", err)
	}
	serah, err := p.MuatPenyerahan(ctx, s.Now().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat penyerahan: %w", err)
	}
	dist, err := p.MuatDistribusi(ctx, s.Now().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat distribusi: %w", err)
	}
	sbbk, err := p.MuatSBBK(ctx, s.Now().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat SBBK: %w", err)
	}
	sbbkKor, err := p.MuatSBBKKoreksi(ctx, s.Now().Add(-loket.JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat SBBK koreksi: %w", err)
	}
	pengajuan, err := p.MuatPengajuanLPLPO(ctx, s.Now().AddDate(-2, 0, 0))
	if err != nil {
		return fmt.Errorf("muat pengajuan LPLPO: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sbbk = nil
	for i := range sbbk {
		x := sbbk[i]
		s.sbbk = append(s.sbbk, &x)
	}
	s.sbbkKoreksi = map[string]*SBBKKoreksi{}
	for i := range sbbkKor {
		cp := salinSBBKKoreksi(sbbkKor[i])
		s.sbbkKoreksi[cp.SBBKNomor] = &cp
	}
	s.lplpoPengajuan = map[string]*PengajuanLPLPO{}
	for i := range pengajuan {
		cp := pengajuan[i].salin()
		s.lplpoPengajuan[kunciPengajuan(cp.Unit, cp.Bulan)] = &cp
	}
	s.stok, s.serah, s.simpan = map[string][]*Batch{}, map[string]Penyerahan{}, p
	s.retur, _ = p.(PenyimpanRetur)
	for i := range stok {
		b := stok[i]
		s.stok[b.Unit] = append(s.stok[b.Unit], &b)
	}
	for _, x := range serah {
		s.serah[x.VID] = x
	}
	s.distribusi = nil
	for i := range dist {
		d := dist[i]
		s.distribusi = append(s.distribusi, &d)
	}
	return nil
}

// JumlahEntri mengembalikan jumlah penyerahan, batch stok, distribusi, dan SBBK di memori tanpa memindai isi transaksi.
func (s *Store) JumlahEntri() (penyerahan, batch, distribusi, sbbk int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, bs := range s.stok {
		batch += len(bs)
	}
	return len(s.serah), batch, len(s.distribusi), len(s.sbbk)
}

// salinStok mengembalikan salinan stok satu lokasi di Puskesmas (LokasiApotek untuk Apotek).
func (s *Store) salinStok(unit, lokasi string) []Batch {
	out := make([]Batch, 0, len(s.stok[unit]))
	for _, b := range s.stok[unit] {
		if b.Lokasi == lokasi {
			out = append(out, *b)
		}
	}
	return out
}

// Stok mengembalikan stok Apotek Puskesmas, urut nama obat lalu ED.
func (s *Store) Stok(unit string) []Batch { return s.StokLokasi(unit, LokasiApotek) }

// StokLokasi mengembalikan stok satu lokasi, urut nama obat lalu ED.
func (s *Store) StokLokasi(unit, lokasi string) []Batch {
	s.mu.Lock()
	out := s.salinStok(unit, lokasi)
	s.mu.Unlock()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Nama != out[j].Nama {
			return out[i].Nama < out[j].Nama
		}
		return out[i].ED.Before(out[j].ED)
	})
	return out
}

// Penyerahan mengembalikan catatan penyerahan kunjungan.
func (s *Store) Penyerahan(vid string) (Penyerahan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.serah[vid]
	return p, ok
}

// PenyerahanPeriode mengembalikan penyerahan pada unit dalam rentang waktu [sejak, sampai).
// Pembaca ini hanya dipakai agregasi read-only e-Kinerja.
func (s *Store) PenyerahanPeriode(unit string, sejak, sampai time.Time) []Penyerahan {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Penyerahan, 0)
	for _, p := range s.serah {
		if p.Unit == unit && !p.Waktu.Before(sejak) && p.Waktu.Before(sampai) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Waktu.Before(out[j].Waktu) })
	return out
}

func rencana(stok []Batch, resep []rajal.Resep, now time.Time) []BarisSerah {
	out := make([]BarisSerah, 0, len(resep))
	sisa := append([]Batch(nil), stok...)
	// ambil memilih batch FEFO dan mengurangi salinan stok, supaya obat yang sama pada dua baris resep (atau pada
	// racikan dan baris biasa) tidak memakai stok yang sama dua kali.
	ambil := func(kfa string, jumlah int) (al []Alokasi, kurang int) {
		al, kurang = FEFO(sisa, kfa, jumlah, now)
		for _, a := range al {
			for i := range sisa {
				if sisa[i].ID == a.BatchID {
					sisa[i].Jumlah -= a.Jumlah
				}
			}
		}
		return al, kurang
	}
	for _, r := range resep {
		if r.Racikan != nil {
			cadangan := append([]Batch(nil), sisa...)
			baris, ok := rencanaRacikan(r, ambil)
			if !ok { // racikan tidak lengkap: kembalikan stok yang tadi dicoba ambil
				sisa = cadangan
			}
			out = append(out, baris...)
			continue
		}
		if r.TebusLuar { // ditebus di luar: stok tidak disentuh
			out = append(out, BarisSerah{KFA: r.Kfa, Nama: r.Nama, Dosis: r.Dosis, Aturan: r.Aturan, Diminta: r.Jumlah, TebusLuar: true})
			continue
		}
		al, kurang := ambil(r.Kfa, r.Jumlah)
		out = append(out, BarisSerah{KFA: r.Kfa, Nama: r.Nama, Dosis: r.Dosis, Aturan: r.Aturan, Diminta: r.Jumlah,
			Diberi: r.Jumlah - kurang, Alokasi: al})
	}
	return out
}

// rencanaRacikan menghasilkan baris induk racikan lalu satu baris per bahan. Stok bahan dipotong dalam sediaan bulat
// (dibulatkan ke atas untuk non-narkotika; narkotika sudah dijamin bulat oleh rajal.Resep.Hitung). Racikan semua-atau-
// tidak: bila stok satu bahan kurang, stok tidak disentuh (ok false, pemanggil membuang perubahan) dan induk
// tercatat Diberi 0. Bila perhitungan gagal (data tidak sah), induk dibuat tanpa jumlah sehingga tidak diserahkan.
func rencanaRacikan(r rajal.Resep, ambil func(string, int) ([]Alokasi, int)) (baris []BarisSerah, ok bool) {
	induk := BarisSerah{Nama: r.Nama, Dosis: r.Dosis, Aturan: r.Aturan, Diminta: r.Jumlah, Diberi: r.Jumlah, Racikan: true, Bentuk: r.Bentuk,
		TebusLuar: r.TebusLuar}
	if r.TebusLuar {
		induk.Diberi = 0
		return []BarisSerah{induk}, true
	}
	kb, err := r.Hitung()
	if err != nil {
		induk.Diminta, induk.Diberi = 0, 0
		return []BarisSerah{induk}, true
	}
	out := []BarisSerah{induk}
	lengkap := true
	for _, k := range kb {
		al, kurang := ambil(k.Kfa, k.Stok)
		lengkap = lengkap && kurang == 0
		out = append(out, BarisSerah{KFA: k.Kfa, Nama: k.Nama, Diminta: k.Stok, Diberi: k.Stok - kurang, Alokasi: al,
			BahanRacik: true, Hitung: k.Tepat, Rincian: k.Rincian, Narkotika: k.Narkotika, KurangBahan: kurang})
	}
	if !lengkap {
		out[0].Diberi = 0
		for i := 1; i < len(out); i++ {
			out[i].Diberi, out[i].Alokasi = 0, nil
		}
	}
	return out, lengkap
}

// Rencana menghitung pengambilan stok FEFO dari Apotek untuk resep tanpa mengubah stok.
func (s *Store) Rencana(unit string, resep []rajal.Resep) []BarisSerah {
	return s.RencanaLokasi(unit, LokasiApotek, resep)
}

// RencanaLokasi menghitung pengambilan stok FEFO dari satu lokasi tanpa mengubah stok.
func (s *Store) RencanaLokasi(unit, lokasi string, resep []rajal.Resep) []BarisSerah {
	s.mu.Lock()
	stok := s.salinStok(unit, lokasi)
	s.mu.Unlock()
	return rencana(stok, resep, s.Now())
}

// Permintaan adalah isian layar penyerahan.
type Permintaan struct {
	// Lokasi stok yang dipotong: LokasiApotek, atau sub-stok desa untuk penyerahan di Pustu.
	Lokasi string
	// Jejaring: penyerahan oleh nakes Pustu. Telaah resep adalah kewenangan apoteker sehingga tidak diwajibkan di sini.
	Jejaring            bool
	Unit, VID           string
	VisitedAt           time.Time
	Resep               []rajal.Resep
	Telaah              []string
	Penerima, Catatan   string
	OlehID, Nama, Peran string
}

// Serahkan memeriksa telaah dan penerima, menghitung FEFO dari stok terkini, menyimpan ke database (bila ada) dalam
// satu transaksi, lalu memotong stok di memori. Kunci Store dipegang sepanjang proses sehingga dua penyerahan tidak
// menghitung dari stok yang sama.
func (s *Store) Serahkan(ctx context.Context, q Permintaan, oleh audit.Pelaku) (Penyerahan, error) {
	if len(q.Resep) == 0 {
		return Penyerahan{}, ErrTanpaResep
	}
	ada := map[string]bool{}
	for _, t := range q.Telaah {
		ada[t] = true
	}
	for _, t := range TelaahResep {
		if !ada[t.Kode] && !q.Jejaring {
			return Penyerahan{}, ErrTelaah
		}
	}
	q.Penerima = strings.Join(strings.Fields(q.Penerima), " ")
	if q.Penerima == "" || len([]rune(q.Penerima)) > 80 {
		return Penyerahan{}, ErrPenerima
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, sudah := s.serah[q.VID]; sudah {
		return Penyerahan{}, ErrSudahDiserahkan
	}
	p := Penyerahan{VID: q.VID, Unit: q.Unit, Waktu: s.Now().Truncate(time.Microsecond), OlehID: q.OlehID, OlehNama: q.Nama,
		OlehPeran: q.Peran, Penerima: q.Penerima, Catatan: strings.TrimSpace(q.Catatan), Telaah: q.Telaah,
		Baris: rencana(s.salinStok(q.Unit, q.Lokasi), q.Resep, s.Now()), Lokasi: q.Lokasi}
	if s.simpan != nil {
		if err := s.simpan.Serahkan(ctx, p, q.VisitedAt); err != nil {
			return Penyerahan{}, fmt.Errorf("simpan penyerahan: %w", err)
		}
	}
	for _, b := range p.Baris {
		for _, a := range b.Alokasi {
			if x := s.batch(q.Unit, a.BatchID); x != nil {
				x.Jumlah -= a.Jumlah
				s.catatMutasi(Mutasi{Unit: q.Unit, Waktu: p.Waktu, KFA: x.KFA, Nama: x.Nama, Batch: x.Batch, Jumlah: -a.Jumlah,
					Jenis: JenisKeluarResep, Oleh: q.Nama, VID: q.VID})
			}
		}
	}
	s.serah[q.VID] = p
	s.rj.Lk.Catat(oleh, "DISPENSE obat", q.VID)
	return p, nil
}
