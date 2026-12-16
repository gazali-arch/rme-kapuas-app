package loket

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Galat pendaftaran di titik jejaring desa. Pesannya aman ditampilkan kepada petugas.
var (
	ErrTitikTidakAda  = errors.New("titik layanan tidak dikenal")
	ErrTitikLuarDesa  = errors.New("titik layanan ini bukan di desa penugasan Anda")
	ErrDesaLuarUnit   = errors.New("desa penugasan bukan wilayah kerja Puskesmas ini")
	ErrSudahTerdaftar = errors.New("pasien sudah terdaftar dan belum selesai dilayani hari ini")
	ErrNakesKosong    = errors.New("nama nakes pemeriksa kosong")
	ErrPenjaminTakSah = errors.New("penjamin tidak dikenal")
	ErrBPJSTidakAktif = errors.New("kepesertaan BPJS tidak aktif; daftarkan sebagai Umum")
	ErrPasienTidakAda = errors.New("pasien tidak ditemukan")
	ErrJenisJejaring  = errors.New("pilih jenis kunjungan: sakit, sehat (ANC, imunisasi, KB, konseling), atau CKG")
)

// JenisJejaring adalah jenis kunjungan yang dilayani di Pustu: sakit, sehat (ANC, imunisasi, KB, konseling), dan CKG.
var JenisJejaring = []string{"Sakit", "Sehat", "CKG"}

// JenisJejaringSah menyatakan jenis kunjungan dapat didaftarkan di Pustu.
func JenisJejaringSah(j string) bool {
	for _, x := range JenisJejaring {
		if x == j {
			return true
		}
	}
	return false
}

// kunciNomor adalah kunci urutan nomor antrean: per unit, poli, dan tanggal; titik jejaring punya urutan sendiri.
func kunciNomor(unitID, poli, titik, tgl string) string {
	if titik != "" {
		return unitID + "|" + poli + "|" + titik + "|" + tgl
	}
	return unitID + "|" + poli + "|" + tgl
}

// TitikByID mengembalikan titik layanan jejaring menurut ID. Titik tidak berubah setelah dimuat, jadi aman dibaca
// tanpa kunci.
func (s *Store) TitikByID(id string) (TitikLayanan, bool) {
	for _, t := range s.Titik {
		if t.ID == id {
			return t, true
		}
	}
	return TitikLayanan{}, false
}

// TitikDesa mengembalikan titik layanan pada satu desa, urut nama.
func (s *Store) TitikDesa(kodeDesa string) []TitikLayanan {
	var out []TitikLayanan
	for _, t := range s.Titik {
		if t.KodeDesa == kodeDesa {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out
}

// DesaByKode mengembalikan desa wilayah kerja menurut kode.
func (s *Store) DesaByKode(kode string) (DesaOpsi, bool) {
	for _, d := range s.Desa {
		if d.Kode == kode {
			return d, true
		}
	}
	return DesaOpsi{}, false
}

// DesaDiUnit menyatakan desa termasuk wilayah kerja unit.
func (s *Store) DesaDiUnit(kode string, u Unit) bool {
	d, ok := s.DesaByKode(kode)
	return ok && d.Puskesmas == u.Nama
}

// JejaringHariIni mengembalikan kunjungan hari ini di titik layanan satu desa pada unit, menurut urutan daftar.
func (s *Store) JejaringHariIni(u Unit, kodeDesa string) []Baris {
	s.mu.Lock()
	defer s.mu.Unlock()
	tgl := s.Now().Format("2006-01-02")
	var out []Baris
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if s.unitOf[id] != u.ID || k.Tanggal != tgl || k.TitikLayanan == "" {
			continue
		}
		if t, ok := s.TitikByID(k.TitikLayanan); !ok || t.KodeDesa != kodeDesa {
			continue
		}
		if b, ok := s.baris(id); ok {
			out = append(out, b)
		}
	}
	return out
}

// DaftarKunjunganJejaring mendaftarkan kunjungan sakit di titik jejaring desa oleh nakes Pustu sendiri (tanpa
// Loket). Titik harus berada di desa penugasan, dan desa harus wilayah kerja unit. Pasien umum dikenai retribusi
// pemeriksaan rawat jalan (tarif A.1 Perda 1/2024) yang dipungut nakes Pustu lalu disetorkan ke Puskesmas;
// kunjungan BPJS ditanggung JKN.
func (s *Store) DaftarKunjunganJejaring(u Unit, desa, pasienID, titikID, nakes, penjamin, jenis string, oleh audit.Pelaku) (Kunjungan, error) {
	return s.daftarJejaring(u, desa, pasienID, titikID, nakes, penjamin, jenis, layananBawaan(jenis), oleh)
}

func (s *Store) daftarJejaring(u Unit, desa, pasienID, titikID, nakes, penjamin, jenis, layanan string, oleh audit.Pelaku) (Kunjungan, error) {
	t, ok := s.TitikByID(titikID)
	switch {
	case !ok:
		return Kunjungan{}, ErrTitikTidakAda
	case t.KodeDesa != desa:
		return Kunjungan{}, ErrTitikLuarDesa
	case !s.DesaDiUnit(desa, u):
		return Kunjungan{}, ErrDesaLuarUnit
	case nakes == "":
		return Kunjungan{}, ErrNakesKosong
	case penjamin != "UMUM" && penjamin != "BPJS":
		return Kunjungan{}, ErrPenjaminTakSah
	case !JenisJejaringSah(jenis):
		return Kunjungan{}, ErrJenisJejaring
	}
	poli, ok := PoliByKode("PUSTU")
	if !ok {
		return Kunjungan{}, errors.New("poli jejaring tidak terdaftar")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now().Truncate(time.Microsecond) // presisi timestamptz PostgreSQL; juga kunci partisi
	tgl := now.Format("2006-01-02")
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		// Layanan yang sama pada hari yang sama ditolak; layanan lain (mis. ANC lalu imunisasi bayinya) boleh.
		sama := (k.Layanan != "" && k.Layanan == layanan) || (k.Layanan == "" && k.Jenis == jenis)
		if k.PasienID == pasienID && k.TitikLayanan != "" && sama && k.Tanggal == tgl && s.unitOf[id] == u.ID && k.Aktif() {
			return Kunjungan{}, ErrSudahTerdaftar
		}
	}
	p, ok := s.pasien[pasienID]
	if !ok {
		return Kunjungan{}, ErrPasienTidakAda
	}
	if penjamin == "BPJS" && p.StatusBPJS != "AKTIF" {
		return Kunjungan{}, ErrBPJSTidakAktif
	}
	kunci := kunciNomor(u.ID, poli.Kode, t.ID, tgl)
	s.seqNomor[kunci]++
	s.seqKun++
	k := &Kunjungan{
		ID: fmt.Sprintf("V-%04d", s.seqKun), PasienID: pasienID, PoliKode: poli.Kode, Nakes: nakes,
		Penjamin: penjamin, Jenis: jenis, Tanggal: tgl, Daftar: now, Status: "MENUNGGU",
		Nomor: fmt.Sprintf("%s-%03d", poli.Prefix, s.seqNomor[kunci]), TitikLayanan: t.ID, Layanan: layanan,
		Bayar: Pembayaran{Status: "BELUM"},
	}
	switch {
	case penjamin == "BPJS":
		k.Bayar = Pembayaran{Status: "DITANGGUNG_JKN"}
	case jenis != "Sakit":
		// Kunjungan sehat dan CKG tidak dikenai tarif pemeriksaan rawat jalan (sama dengan di gedung Puskesmas).
		k.Bayar = Pembayaran{Status: "TANPA_RETRIBUSI", Metode: "-"}
	default:
		t, ok := s.tarif("A.1")
		if !ok {
			break
		}
		// Perda Kab. Kapuas 1/2024 Pasal 67: retribusi pelayanan kesehatan juga berlaku di puskesmas pembantu.
		k.Bayar.Items = []Item{{Kode: t.Kode, Uraian: t.Uraian, Satuan: t.Satuan, Tarif: t.Tarif, Qty: 1, Jumlah: t.Tarif}}
		k.Bayar.Total = t.Tarif
	}
	s.unitOf[k.ID] = u.ID
	if err := s.simpanKunjungan(*k); err != nil {
		delete(s.unitOf, k.ID)
		s.seqNomor[kunci]--
		s.seqKun--
		return Kunjungan{}, err
	}
	s.kunjungan[k.ID] = k
	s.urutan = append(s.urutan, k.ID)
	s.catat(oleh, "CREATE kunjungan Pustu", k.ID+" "+t.Nama)
	return *k, nil
}

// ErrBukanPustu: kunjungan bukan di titik layanan desa penugasan.
var ErrBukanPustu = errors.New("kunjungan ini bukan di titik layanan desa Anda")

// jejaringDesa memastikan kunjungan id adalah kunjungan Pustu unit u di desa. s.mu dipegang.
func (s *Store) jejaringDesa(u Unit, desa, id string) (*Kunjungan, TitikLayanan, error) {
	k, ok := s.kunjungan[id]
	if !ok || s.unitOf[id] != u.ID || k.TitikLayanan == "" {
		return nil, TitikLayanan{}, ErrBukanPustu
	}
	t, ok := s.TitikByID(k.TitikLayanan)
	if !ok || t.KodeDesa != desa {
		return nil, TitikLayanan{}, ErrBukanPustu
	}
	return k, t, nil
}

// BayarJejaring mencatat retribusi tunai yang diterima nakes Pustu. Kuitansi bernomor sama dengan kuitansi Puskesmas
// (pendapatan Puskesmas) dan ditandai dipungut di titik layanan itu sampai disetorkan.
func (s *Store) BayarJejaring(u Unit, desa, id, nakes string, oleh audit.Pelaku) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, t, err := s.jejaringDesa(u, desa, id)
	if err != nil {
		return err
	}
	return s.bayar(u, id, "Tunai", []string{t.ID, nakes}, oleh)
}

// SetoranPustu adalah ringkasan retribusi Pustu satu desa: yang belum disetor dan yang menunggu diterima kasir.
type SetoranPustu struct {
	BelumDisetor []Baris
	TotalBelum   int
	Menunggu     []RingkasSetor // sudah disetor, belum diterima kasir Puskesmas
}

// RingkasSetor adalah satu setoran retribusi Pustu.
type RingkasSetor struct {
	No, Titik, DisetorOleh, DiterimaOleh string
	Disetor, Diterima                    time.Time
	Jumlah, Total                        int
}

// RetribusiPustu meringkas retribusi Pustu desa (kodeDesa kosong: seluruh Pustu unit) dalam jendela memori.
func (s *Store) RetribusiPustu(u Unit, kodeDesa string) SetoranPustu {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out SetoranPustu
	grup := map[string]*RingkasSetor{}
	var urut []string
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if s.unitOf[id] != u.ID || k.Bayar.DipungutDi == "" || k.Bayar.Status != "LUNAS" {
			continue
		}
		t, ok := s.TitikByID(k.Bayar.DipungutDi)
		if !ok || (kodeDesa != "" && t.KodeDesa != kodeDesa) {
			continue
		}
		if k.Bayar.Setoran == nil {
			if b, ok := s.baris(id); ok {
				out.BelumDisetor = append(out.BelumDisetor, b)
				out.TotalBelum += k.Bayar.Total
			}
			continue
		}
		st := k.Bayar.Setoran
		g, ada := grup[st.No]
		if !ada {
			g = &RingkasSetor{No: st.No, Titik: t.Nama, DisetorOleh: st.DisetorOleh, Disetor: st.Disetor, DiterimaOleh: st.DiterimaOleh, Diterima: st.Diterima}
			grup[st.No] = g
			urut = append(urut, st.No)
		}
		g.Jumlah++
		g.Total += k.Bayar.Total
	}
	for _, no := range urut {
		out.Menunggu = append(out.Menunggu, *grup[no])
	}
	return out
}

// Galat setoran.
var (
	ErrTanpaSetoran  = errors.New("tidak ada retribusi yang belum disetor")
	ErrSetoranTakAda = errors.New("setoran tidak ditemukan atau sudah diterima")
)

// SetorPustu menandai seluruh retribusi desa yang belum disetor sebagai satu setoran ke Puskesmas.
func (s *Store) SetorPustu(u Unit, kodeDesa, nakes string, oleh audit.Pelaku) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now().Truncate(time.Microsecond)
	no := fmt.Sprintf("ST/%s/%s/%s", strings.ToUpper(strings.TrimPrefix(u.ID, "pkm-")), strings.ReplaceAll(kodeDesa, ".", ""), now.In(WIB).Format("20060102-150405"))
	var ubah []*Kunjungan
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if s.unitOf[id] != u.ID || k.Bayar.DipungutDi == "" || k.Bayar.Status != "LUNAS" || k.Bayar.Setoran != nil {
			continue
		}
		if t, ok := s.TitikByID(k.Bayar.DipungutDi); ok && t.KodeDesa == kodeDesa {
			ubah = append(ubah, k)
		}
	}
	if len(ubah) == 0 {
		return "", ErrTanpaSetoran
	}
	total := 0
	for _, k := range ubah {
		baru := salin(k)
		baru.Bayar.Setoran = &Setor{No: no, Disetor: now, DisetorOleh: nakes}
		if err := s.simpanKunjungan(baru); err != nil {
			return "", err
		}
		*k = baru
		total += k.Bayar.Total
	}
	s.catat(oleh, "SETOR retribusi Pustu", fmt.Sprintf("%s %d kuitansi Rp%d", no, len(ubah), total))
	return no, nil
}

// TerimaSetoranPustu dicatat kasir Puskesmas saat uang setoran Pustu diterima.
func (s *Store) TerimaSetoranPustu(u Unit, no, kasir string, oleh audit.Pelaku) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now().Truncate(time.Microsecond)
	n, total := 0, 0
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if s.unitOf[id] != u.ID || k.Bayar.Setoran == nil || k.Bayar.Setoran.No != no || !k.Bayar.Setoran.Diterima.IsZero() {
			continue
		}
		baru := salin(k)
		baru.Bayar.Setoran.Diterima, baru.Bayar.Setoran.DiterimaOleh = now, kasir
		if err := s.simpanKunjungan(baru); err != nil {
			return err
		}
		*k = baru
		n++
		total += k.Bayar.Total
	}
	if n == 0 {
		return ErrSetoranTakAda
	}
	s.catat(oleh, "TERIMA setoran Pustu", fmt.Sprintf("%s %d kuitansi Rp%d", no, n, total))
	return nil
}

// BarisJejaring adalah rekap satu titik layanan jejaring desa dalam satu periode. Titik tanpa kunjungan tetap
// tercantum dengan angka 0 (Zero Reporting, AGENTS 2).
type BarisJejaring struct {
	Titik                 TitikLayanan
	Desa                  string
	Sakit, Sehat, CKG     int
	Umum, BPJS            int
	Retribusi, Disetorkan int // rupiah: dipungut di titik ini dan yang sudah diterima kasir Puskesmas
}

// Total adalah jumlah kunjungan.
func (b BarisJejaring) Total() int { return b.Sakit + b.Sehat + b.CKG }

// RekapJejaring merekap kunjungan dan retribusi per titik layanan jejaring unit dalam [dari, sampai). kodeDesa
// kosong berarti seluruh desa wilayah kerja. Kunjungan batal tidak dihitung.
func (s *Store) RekapJejaring(u Unit, kodeDesa string, dari, sampai time.Time) []BarisJejaring {
	idx := map[string]int{}
	var out []BarisJejaring
	for _, d := range s.Desa {
		if d.Puskesmas != u.Nama || (kodeDesa != "" && d.Kode != kodeDesa) {
			continue
		}
		for _, t := range s.TitikDesa(d.Kode) {
			idx[t.ID] = len(out)
			out = append(out, BarisJejaring{Titik: t, Desa: d.Nama})
		}
	}
	for _, b := range s.KunjunganPeriode(u, dari, sampai) {
		i, ok := idx[b.K.TitikLayanan]
		if !ok {
			continue
		}
		x := &out[i]
		switch b.K.Jenis {
		case "Sakit":
			x.Sakit++
		case "Sehat":
			x.Sehat++
		case "CKG":
			x.CKG++
		}
		if b.K.Penjamin == "BPJS" {
			x.BPJS++
		} else {
			x.Umum++
		}
	}
	// Retribusi dihitung menurut titik tempat dipungut dan tanggal bayar.
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		i, ok := idx[k.Bayar.DipungutDi]
		if !ok || s.unitOf[id] != u.ID || k.Bayar.Status != "LUNAS" || k.Bayar.Dibayar.Before(dari) || !k.Bayar.Dibayar.Before(sampai) {
			continue
		}
		out[i].Retribusi += k.Bayar.Total
		if k.Bayar.Setoran != nil && !k.Bayar.Setoran.Diterima.IsZero() {
			out[i].Disetorkan += k.Bayar.Total
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Desa != out[j].Desa {
			return out[i].Desa < out[j].Desa
		}
		return out[i].Titik.Nama < out[j].Titik.Nama
	})
	return out
}

// PosyanduByID mengembalikan Posyandu menurut ID.
func (s *Store) PosyanduByID(id string) (PosyanduOpsi, bool) {
	for _, p := range s.Posyandu {
		if p.ID == id {
			return p, true
		}
	}
	return PosyanduOpsi{}, false
}

// PosyanduUnit mengembalikan Posyandu di desa wilayah kerja unit, urut desa lalu nama.
func (s *Store) PosyanduUnit(u Unit) []PosyanduOpsi {
	desa := map[string]string{}
	for _, d := range s.Desa {
		if d.Puskesmas == u.Nama {
			desa[d.Kode] = d.Nama
		}
	}
	var out []PosyanduOpsi
	for _, p := range s.Posyandu {
		if _, ok := desa[p.KodeDesa]; ok {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if desa[out[i].KodeDesa] != desa[out[j].KodeDesa] {
			return desa[out[i].KodeDesa] < desa[out[j].KodeDesa]
		}
		return out[i].Nama < out[j].Nama
	})
	return out
}

// PosyanduDiUnit menyatakan Posyandu berada di wilayah kerja unit.
func (s *Store) PosyanduDiUnit(id string, u Unit) bool {
	p, ok := s.PosyanduByID(id)
	return ok && s.DesaDiUnit(p.KodeDesa, u)
}

// PasienDesa mengembalikan salinan pasien yang tinggal di desa (nama desa), urut ID. Dipakai daftar sasaran
// Posyandu untuk mode tanpa sinyal; pemanggil hanya meneruskan kolom minimum.
func (s *Store) PasienDesa(namaDesa string) []Pasien {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Pasien
	for _, p := range s.urutPasien() {
		if p.Desa == namaDesa {
			out = append(out, *p)
		}
	}
	return out
}
