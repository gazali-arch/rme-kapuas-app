package loket

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// KuotaDokter adalah batas lunak jumlah pasien per dokter per hari (peringatan, bukan penolakan).
const KuotaDokter = 25

// Peran contoh yang mencatat aksi pada prototipe ini.
const PeranLoket = "loket_kasir"

// Baris menggabungkan kunjungan dengan pasien dan poli untuk tampilan daftar.
type Baris struct {
	K    Kunjungan
	P    Pasien
	Poli Poli
}

// Aktif menyatakan kunjungan masih berjalan (belum selesai atau batal).
func (k Kunjungan) Aktif() bool {
	return k.Status == "MENUNGGU" || k.Status == "DIPANGGIL" || k.Status == "DIPERIKSA"
}

func (s *Store) seed() {
	desa := "Mantangai"
	var pilihan []string
	for _, d := range s.Desa {
		if d.Puskesmas == "Puskesmas Mantangai" {
			pilihan = append(pilihan, d.Nama)
		}
	}
	if len(pilihan) == 0 && len(s.Desa) > 0 {
		pilihan = []string{s.Desa[0].Nama}
	}
	if len(pilihan) > 0 {
		desa = pilihan[0]
	}
	pick := func(i int) string {
		if len(pilihan) == 0 {
			return desa
		}
		return pilihan[i%len(pilihan)]
	}
	tgl := func(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }
	contoh := []Pasien{
		{NIK: "9999000000000001", Nama: "Siti Aminah Dummy", JK: "P", TempatLahir: "Kuala Kapuas", TglLahir: tgl(1990, 3, 14), Alamat: "Jl. Contoh No. 1", Desa: pick(0), Telepon: "081200000001", NoBPJS: "0009990000001", StatusBPJS: "AKTIF"},
		{NIK: "9999000000000002", Nama: "Budi Santoso Dummy", JK: "L", TempatLahir: "Palangka Raya", TglLahir: tgl(1978, 11, 2), Alamat: "Jl. Contoh No. 2", Desa: pick(1), Telepon: "081200000002", StatusBPJS: "-"},
		{NIK: "9999000000000003", Nama: "Rina Marlina Dummy", JK: "P", TempatLahir: "Kuala Kapuas", TglLahir: tgl(1995, 7, 21), Alamat: "Jl. Contoh No. 3", Desa: pick(2), NoBPJS: "0009990000003", StatusBPJS: "NONAKTIF"},
		{NIK: "9999000000000004", Nama: "Ahmad Fauzi Dummy", JK: "L", TempatLahir: "Mantangai", TglLahir: tgl(1962, 1, 30), Alamat: "Jl. Contoh No. 4", Desa: pick(0), NoBPJS: "0009990000004", StatusBPJS: "AKTIF"},
		{NIK: "9999000000000005", Nama: "Dewi Lestari Dummy", JK: "P", TempatLahir: "Kuala Kapuas", TglLahir: tgl(2001, 9, 9), Alamat: "Jl. Contoh No. 5", Desa: pick(1), StatusBPJS: "-"},
		{NIK: "9999000000000006", Nama: "Yohanes Dummy", JK: "L", TempatLahir: "Mantangai", TglLahir: tgl(2019, 5, 17), Alamat: "Jl. Contoh No. 6", Desa: pick(2), NoBPJS: "0009990000006", StatusBPJS: "AKTIF"},
		{NIK: "9999000000000007", Nama: "Norhayati Dummy", JK: "P", TempatLahir: "Kuala Kapuas", TglLahir: tgl(1985, 12, 5), Alamat: "Jl. Contoh No. 7", Desa: pick(0), StatusBPJS: "-"},
		{NIK: "9999000000000008", Nama: "Paulus Dummy", JK: "L", TempatLahir: "Palangka Raya", TglLahir: tgl(1999, 4, 25), Alamat: "Jl. Contoh No. 8", Desa: pick(1), StatusBPJS: "-"},
		{NIK: "9999000000000009", Nama: "Marlina Dummy", JK: "P", TempatLahir: "Mantangai", TglLahir: tgl(1970, 8, 8), Alamat: "Jl. Contoh No. 9", Desa: pick(2), NoBPJS: "0009990000009", StatusBPJS: "AKTIF"},
		{NIK: "9999000000000010", Nama: "Hendra Dummy", JK: "L", TempatLahir: "Kuala Kapuas", TglLahir: tgl(1988, 2, 19), Alamat: "Jl. Contoh No. 10", Desa: pick(0), StatusBPJS: "-"},
		// Balita contoh untuk paket CKG balita: umur tetap 30 bulan saat data contoh dibuat.
		{NIK: "9999000000000011", Nama: "Aisyah Balita Dummy", JK: "P", TempatLahir: "Kuala Kapuas", TglLahir: lahirBulanLalu(s.Now(), 30), Alamat: "Jl. Contoh No. 11", Desa: pick(1), NoBPJS: "0009990000011", StatusBPJS: "AKTIF"},
	}
	ids := make([]string, 0, len(contoh))
	for _, p := range contoh {
		p.Verifikasi = "Terverifikasi Dukcapil/IHS (simulasi)"
		p.WAOptIn = p.Telepon != ""
		saved, err := s.TambahPasien(p, audit.Sebagai("seed"))
		if err == nil {
			ids = append(ids, saved.ID)
		}
	}
	u := s.UnitByID("pkm-mantangai")
	if len(ids) < 4 {
		return
	}
	type reg struct {
		idx                          int
		poli, nakes, penjamin, jenis string
	}
	for _, r := range []reg{
		{0, "UMUM", "dr. Contoh A", "BPJS", "Sakit"},
		{1, "UMUM", "dr. Contoh A", "UMUM", "Sakit"},
		{3, "PTM", "dr. Contoh A", "BPJS", "Sakit"},
		{5, "ANAK", "Ns. Contoh E", "BPJS", "Sakit"},
	} {
		if _, err := s.DaftarKunjungan(u, ids[r.idx], r.poli, r.nakes, r.penjamin, r.jenis, audit.Sebagai("seed")); err != nil {
			continue
		}
	}
	s.mu.Lock()
	s.audit = audit.NewMemori() // jejak awal dari data contoh tidak ditampilkan
	s.mu.Unlock()
}

// KunjunganByID mengembalikan satu baris lengkap.
func (s *Store) KunjunganByID(id string) (Baris, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.baris(id)
}

func (s *Store) baris(id string) (Baris, bool) {
	k, ok := s.kunjungan[id]
	if !ok {
		return Baris{}, false
	}
	p, ok := s.pasien[k.PasienID]
	if !ok {
		return Baris{}, false
	}
	poli, _ := PoliByKode(k.PoliKode)
	cp := salin(k)
	return Baris{K: cp, P: *p, Poli: poli}, true
}

// UnitKunjungan mengembalikan ID unit tempat kunjungan didaftarkan.
func (s *Store) UnitKunjungan(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unitOf[id]
}

// HariIni mengembalikan seluruh kunjungan hari ini di gedung unit, menurut urutan daftar. Kunjungan di titik
// jejaring desa (Pustu) tidak termasuk; lihat JejaringHariIni.
// Bila poli tidak kosong, hanya poli itu. UGD (prioritas merah) selalu di atas.
func (s *Store) HariIni(u Unit, poli string) []Baris {
	s.mu.Lock()
	defer s.mu.Unlock()
	tgl := s.Now().Format("2006-01-02")
	var out []Baris
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if s.unitOf[id] != u.ID || k.Tanggal != tgl || (poli != "" && k.PoliKode != poli) || k.TitikLayanan != "" {
			continue
		}
		if b, ok := s.baris(id); ok {
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return (out[i].K.Prioritas == "MERAH") && (out[j].K.Prioritas != "MERAH")
	})
	return out
}

// Ringkas menghitung kunjungan aktif per poli untuk hari ini.
func (s *Store) Ringkas(u Unit) map[string]int {
	out := map[string]int{}
	for _, b := range s.HariIni(u, "") {
		if b.K.Aktif() {
			out[b.K.PoliKode]++
		}
	}
	return out
}

// KunjunganNakes menghitung kunjungan hari ini (tidak batal) untuk satu nakes pada unit.
func (s *Store) KunjunganNakes(u Unit, nakes string) int {
	n := 0
	for _, b := range s.HariIni(u, "") {
		if b.K.Nakes == nakes && b.K.Status != "BATAL" {
			n++
		}
	}
	return n
}

// AdaAktif menyatakan pasien sudah punya kunjungan aktif di poli itu hari ini.
func (s *Store) AdaAktif(u Unit, pasienID, poli string) bool {
	for _, b := range s.HariIni(u, poli) {
		if b.K.PasienID == pasienID && b.K.Aktif() {
			return true
		}
	}
	return false
}

// UbahStatus mengubah status antrean. Transisi yang diizinkan: MENUNGGU→DIPANGGIL→DIPERIKSA→SELESAI,
// MENUNGGU→DIPERIKSA (ruang periksa memulai langsung), MENUNGGU/DIPANGGIL→BATAL, dan DIPANGGIL→MENUNGGU.
func (s *Store) UbahStatus(id, status string, oleh audit.Pelaku) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.kunjungan[id]
	if !ok {
		return errors.New("kunjungan tidak ditemukan")
	}
	allowed := map[string][]string{
		"MENUNGGU":  {"DIPANGGIL", "DIPERIKSA", "BATAL"},
		"DIPANGGIL": {"DIPERIKSA", "MENUNGGU", "BATAL"},
		"DIPERIKSA": {"SELESAI"},
	}
	for _, a := range allowed[k.Status] {
		if a == status {
			// Pembatalan memakai status, bukan penghapusan (AGENTS Bagian 3 nomor 3).
			aksi := "UPDATE kunjungan"
			if status == "BATAL" {
				aksi = "CANCEL kunjungan"
			}
			baru := salin(k)
			baru.Status = status
			if err := s.simpanKunjungan(baru); err != nil {
				return err
			}
			s.catat(oleh, aksi, id+" "+k.Status+"→"+status)
			*k = baru
			return nil
		}
	}
	return fmt.Errorf("status %s tidak dapat diubah ke %s", k.Status, status)
}

// TambahItem menambah baris tarif pada rincian yang belum dibayar.
func (s *Store) TambahItem(id, kode string, qty int, oleh audit.Pelaku) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.kunjungan[id]
	if !ok {
		return errors.New("kunjungan tidak ditemukan")
	}
	if k.Bayar.Status != "BELUM" {
		return errors.New("rincian sudah ditutup dan tidak dapat diubah")
	}
	if qty < 1 || qty > 99 {
		return errors.New("jumlah harus antara 1 dan 99")
	}
	t, ok := s.tarif(kode)
	if !ok {
		return errors.New("kode tarif tidak dikenal")
	}
	baru := salin(k)
	ada := false
	for i := range baru.Bayar.Items {
		if baru.Bayar.Items[i].Kode == kode {
			baru.Bayar.Items[i].Qty += qty
			baru.Bayar.Items[i].Jumlah = baru.Bayar.Items[i].Qty * t.Tarif
			ada = true
			break
		}
	}
	if !ada {
		baru.Bayar.Items = append(baru.Bayar.Items, Item{Kode: t.Kode, Uraian: t.Uraian, Satuan: t.Satuan, Tarif: t.Tarif, Qty: qty, Jumlah: qty * t.Tarif})
	}
	s.hitung(&baru)
	if err := s.simpanKunjungan(baru); err != nil {
		return err
	}
	*k = baru
	s.catat(oleh, "UPDATE rincian", id)
	return nil
}

// TerapkanUsulan memasukkan usulan ke rincian yang belum dibayar. Idempoten: baris yang sudah ada dinaikkan jumlahnya
// hanya sampai jumlah usulan, tidak pernah dikurangi atau digandakan.
func (s *Store) TerapkanUsulan(id string, usulan []Usulan, oleh audit.Pelaku) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.kunjungan[id]
	if !ok {
		return 0, errors.New("kunjungan tidak ditemukan")
	}
	if k.Bayar.Status != "BELUM" {
		return 0, errors.New("rincian sudah ditutup dan tidak dapat diubah")
	}
	baru := salin(k)
	kode := s.terapkanKe(&baru, usulan)
	if len(kode) == 0 {
		return 0, nil
	}
	if err := s.simpanKunjungan(baru); err != nil {
		return 0, err
	}
	*k = baru
	s.catat(oleh, "UPDATE rincian usulan", id)
	return len(kode), nil
}

// terapkanKe memasukkan usulan ke salinan kunjungan (tanpa menyimpan) dan mengembalikan kode tarif yang berubah.
// Baris yang sudah ada dinaikkan hanya sampai jumlah usulan; total dihitung ulang bila ada yang berubah. s.mu dipegang.
func (s *Store) terapkanKe(baru *Kunjungan, usulan []Usulan) []string {
	var kode []string
	for _, u := range usulan {
		t, ok := s.tarif(u.Kode)
		if !ok || u.Qty < 1 || u.Qty > 99 {
			continue
		}
		ada := false
		for i := range baru.Bayar.Items {
			if it := &baru.Bayar.Items[i]; it.Kode == u.Kode {
				ada = true
				if it.Qty < u.Qty {
					it.Qty, it.Jumlah = u.Qty, u.Qty*it.Tarif
					kode = append(kode, u.Kode)
				}
				break
			}
		}
		if !ada {
			baru.Bayar.Items = append(baru.Bayar.Items, Item{Kode: t.Kode, Uraian: t.Uraian, Satuan: t.Satuan, Tarif: t.Tarif, Qty: u.Qty, Jumlah: u.Qty * t.Tarif})
			kode = append(kode, u.Kode)
		}
	}
	if len(kode) > 0 {
		s.hitung(baru)
	}
	return kode
}

// HapusItem membuang satu baris dari rincian yang belum dibayar (draf, bukan rekam medis).
func (s *Store) HapusItem(id string, idx int, oleh audit.Pelaku) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.kunjungan[id]
	if !ok {
		return errors.New("kunjungan tidak ditemukan")
	}
	if k.Bayar.Status != "BELUM" {
		return errors.New("rincian sudah ditutup dan tidak dapat diubah")
	}
	if idx < 0 || idx >= len(k.Bayar.Items) {
		return errors.New("baris tidak ditemukan")
	}
	baru := salin(k)
	baru.Bayar.Items = append(baru.Bayar.Items[:idx], baru.Bayar.Items[idx+1:]...)
	s.hitung(&baru)
	if err := s.simpanKunjungan(baru); err != nil {
		return err
	}
	*k = baru
	s.catat(oleh, "UPDATE rincian", id)
	return nil
}

func (s *Store) hitung(k *Kunjungan) {
	total := 0
	for _, it := range k.Bayar.Items {
		total += it.Jumlah
	}
	k.Bayar.Total = total
}

// Bayar menutup rincian. Metode: "Tunai" atau "QRIS (simulasi)".
func (s *Store) Bayar(u Unit, id, metode string, oleh audit.Pelaku) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bayar(u, id, metode, nil, oleh)
}

// AlasanTanpaUsulan adalah kode baku alasan membayar tanpa memasukkan usulan layanan. Tidak ada teks bebas.
type AlasanTanpaUsulan struct {
	Kode  string
	Label string
}

// DaftarAlasanTanpaUsulan memuat alasan baku yang sah, berurutan seperti pada formulir.
var DaftarAlasanTanpaUsulan = []AlasanTanpaUsulan{
	{"OBAT_SENDIRI", "Pasien membawa obat sendiri"},
	{"PEMERIKSAAN_BATAL", "Pemeriksaan dibatalkan"},
	{"DITANGGUNG_PROGRAM", "Ditanggung program"},
	{"LAINNYA", "Lainnya"},
}

// LabelAlasanTanpaUsulan mengembalikan label alasan baku; ok false bila kode bukan alasan sah.
func LabelAlasanTanpaUsulan(kode string) (label string, ok bool) {
	for _, a := range DaftarAlasanTanpaUsulan {
		if a.Kode == kode {
			return a.Label, true
		}
	}
	return "", false
}

// OpsiBayar mengatur perlakuan usulan layanan yang belum masuk rincian saat membayar.
// Usulan tidak kosong: usulan diterapkan lebih dulu dalam satu penyimpanan yang sama dengan pembayaran.
// TanpaUsulan berisi kode alasan baku bila kasir sengaja membayar tanpa memasukkan usulan.
type OpsiBayar struct {
	Usulan      []Usulan
	TanpaUsulan string
}

// BayarOpsi menutup rincian seperti Bayar, dengan perlakuan usulan menurut opsi. Menerapkan usulan lalu membayar
// bersifat atomik: bila pembayaran gagal, rincian tidak berubah. Usulan dan TanpaUsulan tidak boleh dipakai bersamaan.
func (s *Store) BayarOpsi(u Unit, id, metode string, opsi OpsiBayar, oleh audit.Pelaku) error {
	if opsi.TanpaUsulan != "" {
		if _, ok := LabelAlasanTanpaUsulan(opsi.TanpaUsulan); !ok {
			return errors.New("alasan bayar tanpa usulan tidak sah")
		}
		if len(opsi.Usulan) > 0 {
			return errors.New("usulan tidak boleh dimasukkan sekaligus dibayar tanpa usulan")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bayarOpsi(u, id, metode, nil, opsi, oleh)
}

// bayar menutup rincian; dipungut berisi titik dan nama nakes bila retribusi dipungut di Pustu. s.mu dipegang.
func (s *Store) bayar(u Unit, id, metode string, dipungut []string, oleh audit.Pelaku) error {
	return s.bayarOpsi(u, id, metode, dipungut, OpsiBayar{}, oleh)
}

func (s *Store) bayarOpsi(u Unit, id, metode string, dipungut []string, opsi OpsiBayar, oleh audit.Pelaku) error {
	k, ok := s.kunjungan[id]
	if !ok {
		return errors.New("kunjungan tidak ditemukan")
	}
	if k.Bayar.Status != "BELUM" {
		return errors.New("rincian sudah ditutup")
	}
	if metode != "Tunai" && metode != "QRIS (simulasi)" {
		return errors.New("metode pembayaran tidak dikenal")
	}
	now := s.Now()
	baru := salin(k)
	diterapkan := 0
	if len(opsi.Usulan) > 0 {
		diterapkan = len(s.terapkanKe(&baru, opsi.Usulan))
	}
	baru.Bayar.TanpaUsulan = opsi.TanpaUsulan
	penanda := ""
	if opsi.TanpaUsulan != "" {
		penanda = " tanpa usulan " + opsi.TanpaUsulan
	}
	if baru.Bayar.Total == 0 {
		baru.Bayar.Status = "TANPA_RETRIBUSI"
		baru.Bayar.Metode = "-"
		baru.Bayar.Dibayar = now
		if err := s.simpanKunjungan(baru); err != nil {
			return err
		}
		*k = baru
		if diterapkan > 0 {
			s.catat(oleh, "UPDATE rincian usulan", id)
		}
		s.catat(oleh, "UPDATE pembayaran", id+" tanpa retribusi"+penanda)
		return nil
	}
	kunci := u.ID + "|" + now.Format("200601")
	s.seqKw[kunci]++
	baru.Bayar.NoKuitansi = fmt.Sprintf("KW/%s/%s/%04d", strings.ToUpper(strings.TrimPrefix(u.ID, "pkm-")), now.Format("2006/01"), s.seqKw[kunci])
	baru.Bayar.Status = "LUNAS"
	baru.Bayar.Metode = metode
	baru.Bayar.Dibayar = now
	if len(dipungut) == 2 {
		baru.Bayar.DipungutDi, baru.Bayar.DipungutOl = dipungut[0], dipungut[1]
	}
	if err := s.simpanKunjungan(baru); err != nil {
		s.seqKw[kunci]--
		return err
	}
	*k = baru
	if diterapkan > 0 {
		s.catat(oleh, "UPDATE rincian usulan", id)
	}
	s.catat(oleh, "UPDATE pembayaran", id+" "+k.Bayar.NoKuitansi+penanda)
	return nil
}

// PemberitahuKuitansiBatal dipanggil setelah kuitansi berhasil dibatalkan (di luar kunci Store), mis. untuk menandai
// QR kuitansi itu DIBATALKAN di registri verifikasi. Galatnya hanya dicatat; pembatalan sudah tersimpan.
type PemberitahuKuitansiBatal func(ctx context.Context, nomor, unitID, alasan string, waktu time.Time) error

// SetKuitansiBatal memasang PemberitahuKuitansiBatal. Dipanggil sekali saat server mulai.
func (s *Store) SetKuitansiBatal(f PemberitahuKuitansiBatal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kuitansiBatal = f
}

// BatalkanKuitansi membatalkan kuitansi lunas pada hari pembayaran tanpa menghapus riwayatnya.
func (s *Store) BatalkanKuitansi(u Unit, id, alasan string, oleh audit.Pelaku) error {
	nomor, waktu, alasan, err := s.batalkanKuitansi(u, id, alasan, oleh)
	if err != nil {
		return err
	}
	s.mu.Lock()
	f := s.kuitansiBatal
	s.mu.Unlock()
	if f == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := f(ctx, nomor, u.ID, alasan, waktu); err != nil {
		// Pembatalan sudah tersimpan. Registri QR masih menganggap kuitansi SAH sampai dokumen ini keluar dari jendela
		// memori (selama di memori, verifikasi memakai keadaan hidup dan menolak kuitansi yang sudah dibatalkan).
		log.Printf("registri QR: kuitansi %s dibatalkan tetapi status registri gagal diubah: %v", nomor, err)
		s.Catat(oleh, "REGISTRI_QR_GAGAL kuitansi batal", id+" "+nomor)
	}
	return nil
}

// batalkanKuitansi membatalkan kuitansi di bawah kunci Store dan mengembalikan nomor yang dibatalkan.
func (s *Store) batalkanKuitansi(u Unit, id, alasan string, oleh audit.Pelaku) (string, time.Time, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.kunjungan[id]
	if !ok || s.unitOf[id] != u.ID {
		return "", time.Time{}, "", errors.New("kunjungan tidak ditemukan pada unit ini")
	}
	if k.Bayar.Status != "LUNAS" || k.Bayar.NoKuitansi == "" {
		return "", time.Time{}, "", errors.New("hanya kuitansi yang lunas yang dapat dibatalkan")
	}
	if k.Bayar.Setoran != nil {
		return "", time.Time{}, "", errors.New("retribusi Pustu ini sudah disetorkan; kuitansi tidak dapat dibatalkan")
	}
	now := s.Now()
	if k.Bayar.Dibayar.IsZero() || k.Bayar.Dibayar.In(WIB).Format("2006-01-02") != now.In(WIB).Format("2006-01-02") {
		return "", time.Time{}, "", errors.New("kuitansi hanya dapat dibatalkan pada hari pembayaran")
	}
	alasan = strings.TrimSpace(alasan)
	jumlahKarakter := utf8.RuneCountInString(alasan)
	if jumlahKarakter < 10 || jumlahKarakter > 200 {
		return "", time.Time{}, "", errors.New("alasan pembatalan harus 10–200 karakter")
	}

	baru := salin(k)
	baru.Bayar.Batal = append(baru.Bayar.Batal, KuitansiBatal{
		NoKuitansi: k.Bayar.NoKuitansi,
		Total:      k.Bayar.Total,
		Metode:     k.Bayar.Metode,
		Dibayar:    k.Bayar.Dibayar,
		Items:      append([]Item(nil), k.Bayar.Items...),
		Alasan:     alasan,
		OlehNama:   oleh.Username,
		OlehPeran:  oleh.Peran,
		Waktu:      now,
	})
	baru.Bayar.Status = "BELUM"
	baru.Bayar.NoKuitansi = ""
	baru.Bayar.Metode = ""
	baru.Bayar.Dibayar = time.Time{}
	baru.Bayar.DipungutDi, baru.Bayar.DipungutOl = "", ""
	baru.Bayar.TanpaUsulan = ""
	if err := s.simpanKunjungan(baru); err != nil {
		return "", time.Time{}, "", err
	}
	*k = baru
	batal := k.Bayar.Batal[len(k.Bayar.Batal)-1]
	s.catat(oleh, "CANCEL kuitansi", id+" "+batal.NoKuitansi)
	return batal.NoKuitansi, now, alasan, nil
}

// KunjunganPasien mengembalikan kunjungan hari ini milik satu pasien pada unit.
func (s *Store) KunjunganPasien(u Unit, pasienID string) []Baris {
	var out []Baris
	for _, b := range s.HariIni(u, "") {
		if b.K.PasienID == pasienID {
			out = append(out, b)
		}
	}
	return out
}

// Catat menambahkan satu baris ke jejak aktivitas atas nama modul lain.
func (s *Store) Catat(oleh audit.Pelaku, aksi, target string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catat(oleh, aksi, target)
}

// lahirBulanLalu mengembalikan tanggal 1 pada bulan yang berjarak n bulan sebelum now (umur tepat n bulan penuh).
func lahirBulanLalu(now time.Time, n int) time.Time {
	return time.Date(now.Year(), now.Month()-time.Month(n), 1, 0, 0, 0, 0, time.UTC)
}

// BarisUnit adalah satu kunjungan beserta Puskesmas tempat kunjungan itu.
type BarisUnit struct {
	Baris
	UnitID string
}

// RiwayatPasien mengembalikan seluruh kunjungan pasien yang termuat di memori (semua Puskesmas), terbaru lebih dulu.
// Kunjungan batal tidak disertakan.
func (s *Store) RiwayatPasien(pasienID string) []BarisUnit {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []BarisUnit
	for i := len(s.urutan) - 1; i >= 0; i-- {
		id := s.urutan[i]
		k := s.kunjungan[id]
		if k == nil || k.PasienID != pasienID || k.Status == "BATAL" {
			continue
		}
		if b, ok := s.baris(id); ok {
			out = append(out, BarisUnit{Baris: b, UnitID: s.unitOf[id]})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].K.Daftar.After(out[j].K.Daftar) })
	return out
}

// KunjunganPeriode mengembalikan kunjungan tidak batal pada unit dengan waktu daftar dalam [dari, sampai).
func (s *Store) KunjunganPeriode(u Unit, dari, sampai time.Time) []Baris {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Baris
	for _, id := range s.urutan {
		k := s.kunjungan[id]
		if k == nil || s.unitOf[id] != u.ID || k.Status == "BATAL" || k.Daftar.Before(dari) || !k.Daftar.Before(sampai) {
			continue
		}
		if b, ok := s.baris(id); ok {
			out = append(out, b)
		}
	}
	return out
}
