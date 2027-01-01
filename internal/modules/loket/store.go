package loket

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Store menyimpan seluruh data prototipe di memori. Data hilang saat server dimulai ulang.
type Store struct {
	mu        sync.Mutex
	Units     []Unit
	Desa      []DesaOpsi
	Tarif     []Tarif
	sensitif  map[string]bool // kode tarif sensitif (data/tarif/tarif-sensitif.csv); uraiannya disamarkan di layar Kasir
	Titik     []TitikLayanan  // titik layanan jejaring desa (Pustu, Polindes, Poskesdes)
	Posyandu  []PosyanduOpsi  // Posyandu (data/wilayah/posyandu.csv)
	pasien    map[string]*Pasien
	indeks    indeksPasien // indeks pencarian turunan dari pasien; hanya diubah lewat masukkanPasien dan bangunIndeksPasien
	kunjungan map[string]*Kunjungan
	urutan    []string // ID kunjungan menurut waktu daftar
	seqPas    int
	seqKun    int
	seqNomor  map[string]int
	seqKw     map[string]int
	unitOf    map[string]string // ID kunjungan ke ID unit
	audit     audit.Pencatat
	simpan    Penyimpan // nil berarti hanya di memori
	Now       func() time.Time
	sumberKas SumberPenerimaan // penerimaan rawat inap untuk rekap kas (nil: hanya rawat jalan); dipasang SetSumberPenerimaan
	redamBuka peredamBuka      // peredam audit pembukaan pasien luar jangkauan (tidak memakai s.mu)
	// kuitansiBatal memberi tahu registri QR bahwa kuitansi dibatalkan (nil di mode tanpa database); lihat SetKuitansiBatal.
	kuitansiBatal PemberitahuKuitansiBatal
}

// NewStore membaca data referensi dari fsys dan mengisi data dummy.
func NewStore(fsys fs.FS) (*Store, error) {
	units, err := loadUnits(fsys)
	if err != nil {
		return nil, err
	}
	desa, err := loadDesa(fsys)
	if err != nil {
		return nil, err
	}
	tarif, err := loadTarif(fsys)
	if err != nil {
		return nil, err
	}
	titik, err := loadTitik(fsys)
	if err != nil {
		return nil, err
	}
	pos, err := loadPosyandu(fsys)
	if err != nil {
		return nil, err
	}
	sensitif, err := loadTarifSensitif(fsys)
	if err != nil {
		return nil, err
	}
	if err := periksaSensitif(sensitif, tarif); err != nil {
		return nil, err
	}
	s := &Store{
		Units: units, Desa: desa, Tarif: tarif, sensitif: sensitif, Titik: titik, Posyandu: pos,
		pasien: map[string]*Pasien{}, kunjungan: map[string]*Kunjungan{},
		seqNomor: map[string]int{}, seqKw: map[string]int{}, unitOf: map[string]string{},
		Now:   func() time.Time { return time.Now().In(WIB) },
		audit: audit.NewMemori(),
	}
	s.seed()
	return s, nil
}

// JumlahEntri mengembalikan jumlah pasien dan kunjungan yang tersimpan di memori (O(1), tanpa pemindaian data).
func (s *Store) JumlahEntri() (pasien, kunjungan int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pasien), len(s.kunjungan)
}

// UnitByID mengembalikan unit menurut ID, atau unit bawaan (Mantangai) bila tidak ada.
func (s *Store) UnitByID(id string) Unit {
	for _, u := range s.Units {
		if u.ID == id {
			return u
		}
	}
	for _, u := range s.Units {
		if u.ID == "pkm-mantangai" {
			return u
		}
	}
	return s.Units[0]
}

// PoliUntuk mengembalikan poli gedung Puskesmas yang tersedia pada unit (UGD hanya untuk Rawat Inap). Layanan
// jejaring desa (Pustu) tidak termasuk.
func (s *Store) PoliUntuk(u Unit) []Poli {
	var out []Poli
	for _, p := range daftarPoli {
		if (p.HanyaRanap && !u.Ranap()) || p.Jejaring {
			continue
		}
		out = append(out, p)
	}
	return out
}

// PoliByKode mengembalikan poli menurut kode.
func PoliByKode(kode string) (Poli, bool) {
	for _, p := range daftarPoli {
		if p.Kode == kode {
			return p, true
		}
	}
	return Poli{}, false
}

// Jam pelayanan rawat jalan WIB (informasi dari Puskesmas Kapuas; berlaku umum, belum per Puskesmas).
// Pegawai masuk 07.00 dan pulang 14.00; jam kerja itu tidak dipakai untuk menutup pendaftaran.
//
//	Senin–Kamis 07.30–11.30, Jumat 07.30–10.30, Sabtu 07.30–11.00, Minggu tutup. UGD 24 jam.
var jamHari = map[time.Weekday][2][2]int{
	time.Monday: {{7, 30}, {11, 30}}, time.Tuesday: {{7, 30}, {11, 30}}, time.Wednesday: {{7, 30}, {11, 30}},
	time.Thursday: {{7, 30}, {11, 30}}, time.Friday: {{7, 30}, {10, 30}}, time.Saturday: {{7, 30}, {11, 0}},
}

// JamPerHari mengembalikan jam pelayanan rawat jalan tiap hari (Senin–Minggu) untuk tampilan pengaturan.
func JamPerHari() [][2]string {
	var out [][2]string
	for _, d := range []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday} {
		nama := [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}[d]
		if j, ok := jamHari[d]; ok {
			out = append(out, [2]string{nama, fmt.Sprintf("%02d.%02d–%02d.%02d", j[0][0], j[0][1], j[1][0], j[1][1])})
		} else {
			out = append(out, [2]string{nama, "Tutup"})
		}
	}
	return out
}

// JamRingkas mengembalikan jam rawat jalan sebagai baris-baris ringkas, hari berurutan yang jamnya sama digabung,
// mis. "Senin–Kamis 07.30–11.30", "Jumat 07.30–10.30", "Sabtu 07.30–11.00". Hari tutup tidak dimasukkan.
func JamRingkas() []string {
	var out []string
	hari := JamPerHari()
	for i := 0; i < len(hari); {
		j := i
		for j+1 < len(hari) && hari[j+1][1] == hari[i][1] {
			j++
		}
		if hari[i][1] != "Tutup" {
			nama := hari[i][0]
			if j > i {
				nama += "–" + hari[j][0]
			}
			out = append(out, nama+" "+hari[i][1])
		}
		i = j + 1
	}
	return out
}

// Jadwal mengembalikan teks jam layanan poli pada hari now dan apakah sedang buka.
func Jadwal(p Poli, now time.Time) (string, bool) {
	if p.Duapuluhempat {
		return "24 jam", true
	}
	j, ok := jamHari[now.Weekday()]
	if !ok {
		return "Tutup (Minggu)", false
	}
	buka := time.Date(now.Year(), now.Month(), now.Day(), j[0][0], j[0][1], 0, 0, now.Location())
	tutup := time.Date(now.Year(), now.Month(), now.Day(), j[1][0], j[1][1], 0, 0, now.Location())
	teks := fmt.Sprintf("%02d.%02d–%02d.%02d", j[0][0], j[0][1], j[1][0], j[1][1])
	return teks, !now.Before(buka) && now.Before(tutup)
}

// Query adalah masukan pencarian pasien.
type Query struct{ Q, Nama, Tgl, Desa string }

// Cari mencari pasien dengan kecocokan tepat. Tidak ada penelusuran daftar bebas.
// Mengembalikan hasil dan pesan bila masukan belum memenuhi syarat.
func (s *Store) Cari(q Query) ([]Pasien, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kunci := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(q.Q), " ", ""))
	nama := strings.ToLower(strings.TrimSpace(q.Nama))
	switch {
	case kunci != "":
		// NIK, nomor RM, nomor BPJS, dan NIK ibu kandung (menemukan anak-anaknya yang belum punya NIK; ASIK: pencarian
		// dengan data ibu/wali) dicari lewat satu indeks; hasil terurut menurut teks ID, tanpa batas jumlah.
		return s.salinPasienID(s.indeks.idKunci(kunci)), ""
	case nama != "" || q.Tgl != "" || q.Desa != "":
		if nama == "" || q.Tgl == "" || q.Desa == "" {
			return nil, "Pencarian nama wajib mengisi Nama, Tanggal Lahir, dan Desa sekaligus."
		}
		tgl, err := time.Parse("2006-01-02", q.Tgl)
		if err != nil {
			return nil, "Format tanggal lahir tidak valid."
		}
		var out []Pasien
		// Hash hanya menyaring kandidat; kecocokan persis diperiksa ulang pada tiap kandidat.
		for _, id := range s.indeks.idNama(strings.TrimSpace(q.Nama), tgl, q.Desa) {
			if p, ok := s.pasien[id]; ok && strings.ToLower(p.Nama) == nama && p.TglLahir.Equal(tgl) && p.Desa == q.Desa {
				out = append(out, *p)
			}
		}
		return out, ""
	}
	return nil, ""
}

// urutPasien mengembalikan semua pasien terurut menurut teks ID. Urutan dijaga indeks, jadi tidak mengurutkan ulang.
// Pemanggil memegang s.mu.
func (s *Store) urutPasien() []*Pasien {
	urut := s.indeks.urut()
	out := make([]*Pasien, 0, len(urut))
	for _, id := range urut {
		out = append(out, s.pasien[id])
	}
	return out
}

// PasienByID mengembalikan salinan pasien.
func (s *Store) PasienByID(id string) (Pasien, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pasien[id]
	if !ok {
		return Pasien{}, false
	}
	return *p, true
}

// ErrNIKGanda dikembalikan bila NIK sudah terdaftar.
var ErrNIKGanda = errors.New("nik sudah terdaftar")

// TambahPasien menyimpan pasien baru dan mengembalikan salinannya. NIK harus unik.
func (s *Store) TambahPasien(p Pasien, oleh audit.Pelaku) (Pasien, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.NIK != "" {
		// Hanya kolom NIK yang dihitung ganda: pasien yang NIK ibunya, nomor BPJS-nya, atau nomor RM-nya kebetulan sama
		// dengan NIK ini bukan duplikat (ibu boleh mendaftar setelah bayinya terdaftar dengan NIK ibu).
		if x, ada := s.pasienDenganNIK(p.NIK); ada {
			return *x, ErrNIKGanda
		}
	}
	s.seqPas++
	p.ID = fmt.Sprintf("P-%04d", s.seqPas)
	p.NoRM = fmt.Sprintf("RM-%06d", 100000+s.seqPas)
	if err := s.simpanPasien(p); err != nil {
		s.seqPas--
		return Pasien{}, err
	}
	if err := s.masukkanPasien(&p); err != nil {
		s.seqPas--
		return Pasien{}, err
	}
	s.catat(oleh, "CREATE pasien", p.ID)
	return p, nil
}

// SeqDarurat mengembalikan nomor urut pasien darurat berikutnya.
func (s *Store) SeqDarurat() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.indeks.darurat + 1
}

func (s *Store) entri(oleh audit.Pelaku, aksi, target string) Aksi {
	e := audit.Baru(oleh, aksi, target)
	e.Waktu = s.Now()
	return e
}

func (s *Store) catat(oleh audit.Pelaku, aksi, target string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.audit.Catat(ctx, s.entri(oleh, aksi, target)); err != nil {
		log.Printf("jejak aktivitas tidak tercatat: %v", err)
	}
}

// SetAudit mengganti pencatat jejak aktivitas (mis. ke PostgreSQL). Dipanggil sekali saat server mulai.
func (s *Store) SetAudit(p audit.Pencatat) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audit = p
}

// Jejak mengembalikan n aktivitas terakhir satu Puskesmas (terbaru lebih dulu).
func (s *Store) Jejak(facilityID string, n int) []Aksi {
	s.mu.Lock()
	p := s.audit
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := p.Terbaru(ctx, facilityID, n)
	if err != nil {
		log.Printf("baca jejak aktivitas: %v", err)
		return nil
	}
	return out
}

// DaftarKunjungan membuat kunjungan baru dan mengembalikan salinannya.
//
// Jalur ini tidak mengambil persetujuan administrasi/asuransi (dipakai seed, Rawat Jalan, dan Pustu); kunjungan BPJS yang
// dibuat lewatnya tampil "belum dicatat". Formulir Loket memakai DaftarKunjunganBerpersetujuan.
func (s *Store) DaftarKunjungan(u Unit, pasienID, poliKode, nakes, penjamin, jenis string, oleh audit.Pelaku) (Kunjungan, error) {
	return s.daftarKunjungan(u, pasienID, poliKode, nakes, penjamin, jenis, Persetujuan{}, false, oleh)
}

// DaftarKunjunganBerpersetujuan mendaftarkan kunjungan dari formulir Loket. Penjamin BPJS wajib membawa persetujuan
// administrasi/asuransi yang sah (Permenkes 24/2022 Pasal 34 ayat 7); untuk penjamin Umum persetujuan diabaikan.
func (s *Store) DaftarKunjunganBerpersetujuan(u Unit, pasienID, poliKode, nakes, penjamin, jenis string, ps Persetujuan, oleh audit.Pelaku) (Kunjungan, error) {
	return s.daftarKunjungan(u, pasienID, poliKode, nakes, penjamin, jenis, ps, true, oleh)
}

func (s *Store) daftarKunjungan(u Unit, pasienID, poliKode, nakes, penjamin, jenis string, ps Persetujuan, wajibSetuju bool, oleh audit.Pelaku) (Kunjungan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pasien[pasienID]
	if !ok {
		return Kunjungan{}, errors.New("pasien tidak ditemukan")
	}
	poli, ok := PoliByKode(poliKode)
	if !ok {
		return Kunjungan{}, errors.New("poli tidak dikenal")
	}
	if poli.HanyaRanap && !u.Ranap() {
		return Kunjungan{}, errors.New("poli ini tidak tersedia di Puskesmas non-Rawat Inap")
	}
	if poli.Jejaring {
		return Kunjungan{}, errors.New("layanan Pustu didaftarkan oleh nakes Pustu, bukan di Loket")
	}
	if penjamin != "UMUM" && penjamin != "BPJS" {
		return Kunjungan{}, errors.New("penjamin tidak dikenal")
	}
	if penjamin == "BPJS" && p.StatusBPJS != "AKTIF" {
		return Kunjungan{}, errors.New("kepesertaan BPJS tidak aktif; daftarkan sebagai Umum")
	}
	if !jenisSah(poli, jenis) {
		return Kunjungan{}, errors.New("jenis kunjungan tidak sesuai dengan poli")
	}
	if !nakesSah(poli, nakes) {
		return Kunjungan{}, errors.New("tenaga kesehatan tidak sesuai dengan poli")
	}
	if penjamin != "BPJS" {
		ps = Persetujuan{}
	} else if wajibSetuju {
		if err := ps.Validasi(); err != nil {
			return Kunjungan{}, fmt.Errorf("persetujuan administrasi/asuransi: %w", err)
		}
	}
	now := s.Now().Truncate(time.Microsecond) // presisi timestamptz PostgreSQL; juga kunci partisi
	tgl := now.Format("2006-01-02")
	kunci := kunciNomor(u.ID, poli.Kode, "", tgl)
	s.seqNomor[kunci]++
	s.seqKun++
	k := &Kunjungan{
		ID: fmt.Sprintf("V-%04d", s.seqKun), PasienID: pasienID, PoliKode: poli.Kode, Nakes: nakes,
		Penjamin: penjamin, Jenis: jenis, Tanggal: tgl, Daftar: now, Status: "MENUNGGU", Persetujuan: ps,
		Nomor: fmt.Sprintf("%s-%03d", poli.Prefix, s.seqNomor[kunci]),
	}
	if poli.Kode == "UGD" {
		k.Prioritas = "MERAH"
	}
	if penjamin == "BPJS" {
		k.Bayar = Pembayaran{Status: "DITANGGUNG_JKN"}
	} else {
		k.Bayar = Pembayaran{Status: "BELUM"}
		if jenis == "Sakit" {
			kode := "A.1"
			if poli.Kode == "UGD" {
				kode = "A.2"
			}
			if t, ok := s.tarif(kode); ok {
				k.Bayar.Items = []Item{{Kode: t.Kode, Uraian: t.Uraian, Satuan: t.Satuan, Tarif: t.Tarif, Qty: 1, Jumlah: t.Tarif}}
				k.Bayar.Total = t.Tarif
			}
		}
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
	target := k.ID + " " + k.Nomor
	if !ps.Kosong() {
		target += " " + ps.KodeAudit() // hanya kode baku, bukan isian bebas
	}
	s.catat(oleh, "CREATE kunjungan", target)
	return *k, nil
}

func (s *Store) tarif(kode string) (Tarif, bool) {
	for _, t := range s.Tarif {
		if t.Kode == kode {
			return t, true
		}
	}
	return Tarif{}, false
}

// JenisUntuk mengembalikan jenis kunjungan yang boleh dipilih pada poli.
func JenisUntuk(p Poli) []string {
	if p.Jenis == "Sehat" {
		return []string{"Sehat", "CKG", "Lainnya"}
	}
	return []string{"Sakit"}
}

func jenisSah(p Poli, jenis string) bool {
	for _, j := range JenisUntuk(p) {
		if j == jenis {
			return true
		}
	}
	return false
}

func nakesSah(p Poli, nakes string) bool {
	for _, n := range p.Nakes {
		if n == nakes {
			return true
		}
	}
	return false
}

// UraianGenerikLab menggantikan nama tes sensitif pada tampilan Kasir.
const UraianGenerikLab = "Pemeriksaan laboratorium"

// NamaPublik adalah nama poli pada TV ruang tunggu dan layar kasir. Poli sensitif memakai nama generik.
func (p Poli) NamaPublik() string {
	if p.Sensitif {
		return "Ruang Periksa"
	}
	return p.Nama
}

// UraianTampil mengembalikan uraian tarif untuk layar petugas non-klinis. Tarif sensitif disamarkan; kode, tarif,
// dan jumlah tidak berubah dan data tersimpan tidak disentuh.
func (s *Store) UraianTampil(kode, uraian string) string {
	if s.sensitif[kode] {
		return UraianGenerikLab
	}
	return uraian
}

// TarifTampil menyalin tarif dengan uraian yang aman ditampilkan.
func (s *Store) TarifTampil(t Tarif) Tarif {
	t.Uraian = s.UraianTampil(t.Kode, t.Uraian)
	return t
}

func (s *Store) itemTampil(in []Item) []Item {
	if in == nil {
		return nil
	}
	out := make([]Item, len(in))
	for i, it := range in {
		it.Uraian = s.UraianTampil(it.Kode, it.Uraian)
		out[i] = it
	}
	return out
}

// Tampilkan mengembalikan salinan baris untuk layar/kuitansi Kasir dengan uraian sensitif disamarkan.
func (s *Store) Tampilkan(b Baris) Baris {
	b.K.Bayar.Items = s.itemTampil(b.K.Bayar.Items)
	if len(b.K.Bayar.Batal) > 0 {
		batal := make([]KuitansiBatal, len(b.K.Bayar.Batal))
		copy(batal, b.K.Bayar.Batal)
		for i := range batal {
			batal[i].Items = s.itemTampil(batal[i].Items)
		}
		b.K.Bayar.Batal = batal
	}
	return b
}
