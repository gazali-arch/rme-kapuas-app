package loket

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// indeksPasien adalah struktur bantu pencarian pasien di Store. Seluruh isinya dilindungi Store.mu (tidak ada kunci
// sendiri) dan diturunkan dari Store.pasien: pasien tidak pernah diubah atau dihapus setelah masuk, jadi indeks hanya
// bertambah lewat Store.masukkanPasien (satu pasien) atau Store.bangunIndeksPasien (muat awal). Tes
// TestSemuaTulisanPasienLewatIndeks menjaga agar tidak ada jalur tulis lain ke Store.pasien.
//
// Kunci pencarian disimpan dua tingkat (satu ID per kunci, ID tambahan hanya bila ada kunci kembar) supaya hemat
// memori: kunci memakai ulang string milik Pasien, sehingga yang bertambah hanyalah isi peta.
type indeksPasien struct {
	// kunci memetakan NIK, NoRM (huruf besar), NoBPJS, dan NIKIbu yang tidak kosong ke ID pasien. Cari memakai satu
	// kunci untuk keempat kolom itu, jadi satu peta cukup. Pemanggil yang butuh kolom tertentu wajib memeriksa ulang.
	kunci      map[string]string
	kunciLebih map[string][]string
	// nama memetakan hash 64-bit (nama huruf kecil, tanggal lahir, desa) ke ID pasien. Hash hanya penyaring:
	// pemanggil memverifikasi kecocokan persis pada kandidatnya.
	nama      map[uint64]string
	namaLebih map[uint64][]string
	// idUrut berisi ID pasien yang sudah digabung, terurut menurut teks (bukan angka), sama dengan urutan pemindaian lama.
	// idBaru menampung ID yang ditambahkan sesudahnya (tidak terurut); urut() menggabungkannya. Menyisip langsung ke
	// idUrut memindahkan seluruh isi slice (O(N)) di bawah Store.mu pada hampir setiap pendaftaran, sebab setelah ID
	// melewati P-9999 ID baru ("P-10000", ...) urut menurut teks di tengah, bukan di ujung.
	idUrut  []string
	idBaru  []string
	darurat int // jumlah pasien darurat
}

func (x *indeksPasien) siap(kapasitas int) {
	if x.kunci == nil {
		x.kunci = make(map[string]string, 3*kapasitas) // NIK, NoRM, dan sebagian besar NoBPJS per pasien
		x.kunciLebih = map[string][]string{}
		x.nama = make(map[uint64]string, kapasitas)
		x.namaLebih = map[uint64][]string{}
	}
}

func (x *indeksPasien) kosongkan() { *x = indeksPasien{} }

// tambahKunci mencatat id di bawah kunci k. ID yang sama dua kali pada satu kunci (dua kolom satu pasien bernilai sama)
// dicatat sekali.
func (x *indeksPasien) tambahKunci(k, id string) {
	if k == "" {
		return
	}
	pertama, ada := x.kunci[k]
	switch {
	case !ada:
		x.kunci[k] = id
	case pertama != id && !slices.Contains(x.kunciLebih[k], id):
		x.kunciLebih[k] = append(x.kunciLebih[k], id)
	}
}

func (x *indeksPasien) tambahNama(h uint64, id string) {
	pertama, ada := x.nama[h]
	switch {
	case !ada:
		x.nama[h] = id
	case pertama != id && !slices.Contains(x.namaLebih[h], id):
		x.namaLebih[h] = append(x.namaLebih[h], id)
	}
}

// catat memasukkan satu pasien ke peta kunci, peta nama, dan penghitung darurat (bukan ke idUrut).
func (x *indeksPasien) catat(p *Pasien) {
	x.tambahKunci(p.NIK, p.ID)
	x.tambahKunci(strings.ToUpper(p.NoRM), p.ID)
	x.tambahKunci(p.NoBPJS, p.ID)
	x.tambahKunci(p.NIKIbu, p.ID)
	x.tambahNama(hashNama(p.Nama, p.TglLahir, p.Desa), p.ID)
	if p.Darurat {
		x.darurat++
	}
}

// tambah memasukkan satu pasien baru (O(1)); ID-nya digabung ke idUrut oleh urut() saat dibutuhkan. Pemanggil menjamin ID
// belum ada (Store.masukkanPasien memeriksanya).
func (x *indeksPasien) tambah(p *Pasien) {
	x.siap(0)
	x.catat(p)
	x.idBaru = append(x.idBaru, p.ID)
}

// urut mengembalikan semua ID terurut menurut teks. Mengubah indeks (menggabung idBaru), jadi hanya boleh dipanggil dengan
// Store.mu.Lock(); bila mu kelak menjadi RWMutex, pemanggilnya tidak boleh memakai RLock. ID yang ditambahkan sejak panggilan terakhir diurutkan lalu
// digabung dengan idUrut (merge O(N), satu kali per batch tambahan, bukan per pasien).
func (x *indeksPasien) urut() []string {
	if len(x.idBaru) == 0 {
		return x.idUrut
	}
	slices.Sort(x.idBaru)
	gabung := make([]string, 0, len(x.idUrut)+len(x.idBaru))
	a, b := x.idUrut, x.idBaru
	for len(a) > 0 && len(b) > 0 {
		if a[0] <= b[0] {
			gabung, a = append(gabung, a[0]), a[1:]
		} else {
			gabung, b = append(gabung, b[0]), b[1:]
		}
	}
	gabung = append(append(gabung, a...), b...)
	x.idUrut, x.idBaru = gabung, nil
	return x.idUrut
}

// bangun membangun ulang seluruh indeks dari peta pasien: append semua ID lalu urutkan sekali (O(N log N)).
func (x *indeksPasien) bangun(pasien map[string]*Pasien) {
	x.kosongkan()
	x.siap(len(pasien))
	x.idUrut, x.idBaru = make([]string, 0, len(pasien)), nil
	for _, p := range pasien {
		x.catat(p)
		x.idUrut = append(x.idUrut, p.ID)
	}
	slices.Sort(x.idUrut)
}

// idKunci mengembalikan ID pasien yang kolom NIK, NoRM, NoBPJS, atau NIKIbu-nya bernilai k, terurut menurut teks dan tanpa ganda.
func (x *indeksPasien) idKunci(k string) []string {
	pertama, ada := x.kunci[k]
	if !ada {
		return nil
	}
	return urutUnik(append([]string{pertama}, x.kunciLebih[k]...))
}

// idNama mengembalikan ID kandidat untuk nama, tanggal lahir, dan desa (belum diverifikasi), terurut menurut teks.
func (x *indeksPasien) idNama(nama string, tgl time.Time, desa string) []string {
	h := hashNama(nama, tgl, desa)
	pertama, ada := x.nama[h]
	if !ada {
		return nil
	}
	return urutUnik(append([]string{pertama}, x.namaLebih[h]...))
}

func urutUnik(ids []string) []string {
	if len(ids) > 1 {
		slices.Sort(ids)
		ids = slices.Compact(ids)
	}
	return ids
}

// hashNama adalah FNV-1a 64-bit atas nama (huruf kecil per rune, sama dengan strings.ToLower), tanggal lahir (detik dan
// nanodetik, sama dengan time.Equal), dan desa (persis). Tanpa alokasi.
func hashNama(nama string, tgl time.Time, desa string) uint64 {
	h := uint64(14695981039346656037)
	for _, r := range nama {
		h = fnvTambah(h, uint64(uint32(unicode.ToLower(r))), 4) // #nosec G115 -- rune dari range string tidak negatif; hanya pola bit untuk hash
	}
	h = fnvTambah(h, 0xFF, 1)                     // pemisah: bukan awal rune sah
	h = fnvTambah(h, uint64(tgl.Unix()), 8)       // #nosec G115 -- detik bisa negatif (sebelum 1970); yang dipakai pola bit untuk hash, wrap disengaja
	h = fnvTambah(h, uint64(tgl.Nanosecond()), 4) // #nosec G115 -- 0..999999999
	h = fnvTambah(h, 0xFE, 1)
	for i := 0; i < len(desa); i++ {
		h = fnvTambah(h, uint64(desa[i]), 1)
	}
	return h
}

// fnvTambah mencampurkan n byte terendah dari v (byte rendah dulu) ke hash FNV-1a.
func fnvTambah(h, v uint64, n int) uint64 {
	for i := 0; i < n; i++ {
		h ^= v & 0xFF
		h *= 1099511628211
		v >>= 8
	}
	return h
}

// errPasienAda: ID pasien sudah terpakai. Pasien tidak pernah diganti setelah masuk, jadi indeks tidak boleh menerima ID
// yang sama dua kali (kunci dan penghitung darurat akan ganda).
var errPasienAda = errors.New("id pasien sudah terpakai")

// masukkanPasien menaruh pasien baru ke Store.pasien dan indeks. Pemanggil memegang s.mu. Satu-satunya jalur tulis ke
// Store.pasien selain muat awal (bangunIndeksPasien).
func (s *Store) masukkanPasien(p *Pasien) error {
	if _, ada := s.pasien[p.ID]; ada {
		return fmt.Errorf("masukkan pasien %s: %w", p.ID, errPasienAda)
	}
	s.pasien[p.ID] = p
	s.indeks.tambah(p)
	return nil
}

// bangunIndeksPasien membangun ulang indeks setelah Store.pasien diisi massal (muat awal). Pemanggil memegang s.mu.
func (s *Store) bangunIndeksPasien() { s.indeks.bangun(s.pasien) }

// pasienDenganNIK mengembalikan pasien yang kolom NIK-nya persis nik. ID terkecil bila ada lebih dari satu. Kandidat dari
// indeks bersama (NoRM, NoBPJS, NIKIbu) diperiksa ulang agar tidak cocok lewat kolom lain. Pemanggil memegang s.mu.
func (s *Store) pasienDenganNIK(nik string) (*Pasien, bool) {
	for _, id := range s.indeks.idKunci(nik) {
		if p, ok := s.pasien[id]; ok && p.NIK == nik {
			return p, true
		}
	}
	return nil, false
}

// salinPasienID mengembalikan salinan pasien untuk id (urutan dipertahankan). Pemanggil memegang s.mu.
func (s *Store) salinPasienID(ids []string) []Pasien {
	var out []Pasien
	for _, id := range ids {
		if p, ok := s.pasien[id]; ok {
			out = append(out, *p)
		}
	}
	return out
}
