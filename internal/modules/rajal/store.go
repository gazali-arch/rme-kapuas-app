package rajal

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Dx adalah satu diagnosis pada pemeriksaan. Diagnosis pertama adalah diagnosis utama.
type Dx struct {
	Kode    string `json:"kode"`
	Display string `json:"display"`
	Alias   string `json:"alias,omitempty"`
	// Kasus "B" (baru) atau "L" (lama) untuk Formulir 11, 13, dan 14. Kosong pada data lama: dihitung dengan KasusBawaan.
	Kasus string `json:"kasus,omitempty"`
}

// Kasus diagnosis (Tabel 14 Lampiran Permenkes 31/2019).
const (
	KasusBaru = "B" // datang berobat untuk pertama kalinya pada sakit tersebut
	KasusLama = "L" // datang berobat kedua kalinya atau lebih pada episode sakit yang sama
)

// KategoriICD mengembalikan 3 karakter pertama kode ICD-10 (mis. "J06.9" menjadi "J06").
func KategoriICD(kode string) string {
	if i := strings.IndexByte(kode, '.'); i >= 0 {
		return kode[:i]
	}
	return kode
}

// KasusBawaan mengisi awal status kasus: baru bila pasien belum pernah berobat dengan sakit (kategori ICD-10) itu
// pada kunjungan sebelumnya yang termuat; selain itu lama. Episode sakit adalah penilaian pemeriksa, sehingga
// pemeriksa mengubahnya ke kasus baru bila kunjungan ini episode sakit yang baru.
func (s *Store) KasusBawaan(vid, kode string) string {
	b, ok := s.Lk.KunjunganByID(vid)
	if !ok {
		return KasusBaru
	}
	kat := KategoriICD(kode)
	for _, r := range s.Lk.RiwayatPasien(b.P.ID) {
		if r.K.ID == vid || !r.K.Daftar.Before(b.K.Daftar) {
			continue
		}
		for _, d := range s.Get(r.K.ID).Dx {
			if KategoriICD(d.Kode) == kat {
				return KasusLama
			}
		}
	}
	return KasusBaru
}

// Resep adalah satu baris obat.
type Resep struct {
	Kfa     string `json:"kfa"`
	Nama    string `json:"nama"`
	Bentuk  string `json:"bentuk,omitempty"`
	Dosis   string `json:"dosis,omitempty"`
	Aturan  string `json:"aturan,omitempty"`
	Catatan string `json:"catatan,omitempty"`
	Jumlah  int    `json:"jumlah"`
	Paket   bool   `json:"paket,omitempty"` // berasal dari paket contoh
	// Lanjutan: obat di luar daftar pelimpahan wewenang Pustu yang diberikan sebagai lanjutan resep dokter Puskesmas.
	Lanjutan bool `json:"lanjutan,omitempty"`
	// TebusLuar: stok kosong, pasien menebus obat di luar. Baris ini tidak memotong stok Apotek dan tidak masuk usulan
	// tagihan obat, tetapi tetap tampil di resep dan etiket dengan keterangan "tebus di luar".
	TebusLuar bool `json:"tebus_luar,omitempty"`
	// Racikan: resep racikan (puyer, kapsul, atau salep). Kfa berisi kunci RACIK-n (bukan kode KFA); bahan-bahannya memuat kode KFA masing-masing.
	// Jumlah adalah jumlah satuan jadi (kapsul, bungkus, atau pot). Lihat racikan.go.
	Racikan *Racikan `json:"racikan,omitempty"`
}

// Encounter memuat isi pemeriksaan satu kunjungan.
type Encounter struct {
	VID       string
	Fields    map[string]string
	Multi     map[string][]string // isian pilihan ganda: lab, edukasi
	Dx        []Dx
	Resep     []Resep
	Tindakan  []Tindakan // tindakan medis terstruktur (ICD-9-CM, KPTL)
	Selesai   bool
	SelesaiAt time.Time
	Diabaikan []string     // peringatan kesiapan yang diabaikan dokter saat menyelesaikan
	Templates []string     // kode template contoh yang diterapkan
	TTD       *TandaTangan // tanda tangan elektronik pemeriksa saat diselesaikan
	// PemeriksaID adalah UserID dokter pertama yang memulai atau mengisi kunjungan. Kosong pada kunjungan lama atau
	// bila belum ada dokter (lihat bolehHIV).
	PemeriksaID string
}

// ErrTerkunci dikembalikan bila pemeriksaan sudah selesai (terkunci).
var ErrTerkunci = errors.New("pemeriksaan sudah selesai dan terkunci; perubahan hanya lewat Addendum (tombol Addendum di bawah pemeriksaan)")

// bagian menentukan isian yang boleh disimpan per bagian formulir.
var bagian = map[string]struct{ fields, multi []string }{
	"anamnesis": {fields: []string{"keluhan_utama", "keluhan_penyerta", "rpd", "rpk", "alergi_jenis", "alergi_ket", "riwayat_obat"}},
	"fisik": {fields: []string{"td_sis", "td_dia", "suhu", "nadi", "napas", "spo2", "kesadaran", "tb", "bb",
		"f_kepala", "f_mata", "f_tht", "f_leher", "f_dada", "f_perut", "f_ekstremitas", "f_kulit", "psikologis"}},
	"penunjang":   {fields: []string{"penunjang_ket"}, multi: []string{"lab"}},
	"soap":        {fields: []string{"soap_s", "soap_o", "soap_a", "soap_p"}},
	"tatalaksana": {fields: []string{"tindakan"}, multi: []string{"edukasi"}},
	"sehat": {fields: append([]string{"td_sis", "td_dia", "suhu", "nadi", "napas", "tb", "bb", "lila",
		"imun_vaksin", "imun_batch", "imun_ed", "imun_dosis", "anc_uk", "anc_ket", "kb_metode", "kb_ket", "konseling_topik", "catatan_sehat",
		"anc_kunjungan", "anc_tfu", "anc_djj", "anc_presentasi", "anc_ttd", "anc_status_t", "anc_rekomendasi",
		"nifas_kf", "nifas_lokhia", "nifas_ket", "kb_kunjungan", "kb_pasca_salin", "kb_ic",
		"neo_kn", "neo_ikterus", "neo_tali_pusat", "neo_asi", "neo_ket", "imun_kipi", "imun_kipi_waktu", "imun_kipi_ket"}, KodeANCTambahan()...),
		multi: []string{"layanan", "anc_butir", "nifas_butir", "neo_butir", "imun_kipi_gejala"}},
	"ckg": {fields: []string{"tb", "bb", "lp", "td_sis", "td_dia", "td_sis2", "td_dia2", "gds", "gds2", "gdp", "hb",
		"mata", "telinga", "gigi", "kulit", "catatan_ckg"}},
	"ckg_alih": {fields: []string{"dialihkan_ke"}},
	"luring":   {fields: []string{"klien_id", "waktu_catat"}}, // asal catatan dari mode tanpa sinyal Pustu
	"rumah":    {fields: []string{"kr_alasan", "kr_hasil", "kr_tindak", "kr_catatan"}, multi: []string{"kr_kelompok", "kr_kegiatan"}},
	"akhir":    {fields: []string{"prognosis", "rtl", "tgl_kontrol", "tujuan_rujuk", "kondisi_keluar", "cara_keluar"}},
}

// Store menyimpan pemeriksaan di memori, dan ke Penyimpan (PostgreSQL) bila tersambung.
type Store struct {
	mu     sync.Mutex
	enc    map[string]*Encounter
	simpan Penyimpan
	// Addendum append-only per kunjungan (lihat addendum.go).
	add       map[string][]Addendum
	addSeq    int64
	simpanAdd PenyimpanAddendum
	Cat       *Catalog
	Lk        *loket.Store
	Nowf      func() time.Time
}

// NewStore membuat Store di atas Loket dan katalog.
func NewStore(lk *loket.Store, cat *Catalog) *Store {
	return &Store{enc: map[string]*Encounter{}, Cat: cat, Lk: lk, Nowf: lk.Now}
}

// JumlahEntri mengembalikan jumlah pemeriksaan dan kunjungan ber-addendum di memori (O(1), tanpa pemindaian data).
func (s *Store) JumlahEntri() (pemeriksaan, addendum int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.enc), len(s.add)
}

func newEncounter(vid string) *Encounter {
	return &Encounter{VID: vid, Fields: map[string]string{}, Multi: map[string][]string{}}
}

// Get mengembalikan salinan pemeriksaan (kosong bila belum ada).
func (s *Store) Get(vid string) Encounter {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.enc[vid]
	if !ok {
		return *newEncounter(vid)
	}
	return salinEnc(e)
}

// salinEnc membuat salinan dalam (deep copy) agar perubahan bisa dibatalkan bila penyimpanan gagal.
func salinEnc(e *Encounter) Encounter {
	cp := *e
	cp.Fields = map[string]string{}
	for k, v := range e.Fields {
		cp.Fields[k] = v
	}
	cp.Multi = map[string][]string{}
	for k, v := range e.Multi {
		cp.Multi[k] = append([]string(nil), v...)
	}
	cp.Dx = append([]Dx(nil), e.Dx...)
	cp.Resep = append([]Resep(nil), e.Resep...)
	cp.Tindakan = append([]Tindakan(nil), e.Tindakan...)
	cp.Diabaikan = append([]string(nil), e.Diabaikan...)
	cp.Templates = append([]string(nil), e.Templates...)
	if e.TTD != nil {
		t := *e.TTD
		cp.TTD = &t
	}
	return cp
}

// edit menjalankan fn pada pemeriksaan yang belum terkunci.
func (s *Store) edit(vid string, oleh audit.Pelaku, aksi string, fn func(e *Encounter) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.enc[vid]
	if !ok {
		e = newEncounter(vid)
	}
	if e.Selesai {
		return ErrTerkunci
	}
	baru := salinEnc(e)
	if err := fn(&baru); err != nil {
		return err
	}
	if err := s.simpanEnc(baru); err != nil {
		return err
	}
	s.enc[vid] = &baru
	s.Lk.Catat(oleh, aksi, vid)
	return nil
}

// Simpan menyimpan isian satu bagian formulir. Hanya isian yang ada di daftar putih bagian itu yang diterima.
func (s *Store) Simpan(vid, nama string, single map[string]string, multi map[string][]string, oleh audit.Pelaku) error {
	return s.SimpanTahan(vid, nama, single, multi, oleh, nil)
}

// SimpanTahan seperti Simpan, tetapi isian yang tercantum di tahan tidak ditulis: nilai tersimpan dipertahankan
// (bukan dikosongkan). Penahanan terjadi di dalam kunci yang sama dengan penulisan, jadi tidak ada celah balapan
// antara membaca nilai lama dan menyimpan.
func (s *Store) SimpanTahan(vid, nama string, single map[string]string, multi map[string][]string, oleh audit.Pelaku, tahan []string) error {
	return s.SimpanTahanLab(vid, nama, single, multi, oleh, tahan, nil)
}

// SimpanTahanLab seperti SimpanTahan. Bila tahanLab tidak nil, order lab (multi "lab") yang dinilai true oleh tahanLab
// tidak dapat diubah lewat simpan ini: yang sudah tersimpan dipertahankan dan yang dikirim diabaikan. Dipakai bagi
// sesi yang tidak berhak atas order lab sensitif (formulir tidak menampilkannya).
func (s *Store) SimpanTahanLab(vid, nama string, single map[string]string, multi map[string][]string, oleh audit.Pelaku, tahan []string, tahanLab func(string) bool) error {
	b, ok := bagian[nama]
	if ok && nama == "akhir" {
		b.fields = append(append([]string(nil), b.fields...), KodeIsianRujukan()...)
	}
	if ok && nama == "sehat" && s.Cat != nil {
		// Isian terstruktur nifas dan neonatus dimuat dari data, jadi ditambahkan pada daftar putih saat dipakai.
		b.fields = append(append([]string(nil), b.fields...), s.Cat.KodeIsianKIA()...)
		b.fields = append(b.fields, s.Cat.KodeUBMTunggal()...)
		b.multi = append(append([]string(nil), b.multi...), s.Cat.KodeUBMGanda()...)
	}
	if !ok && nama == "geriatri" && s.Cat.Lansia != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.Lansia.Kode()}, true
	}
	if !ok && nama == "mtbs" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeMTBS()}, true
	}
	if !ok && nama == "gigi" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeGigi()}, true
	}
	if !ok && nama == "askep" && s.Cat != nil {
		tunggal, ganda := s.Cat.KodeAskep()
		b, ok = struct{ fields, multi []string }{fields: tunggal, multi: ganda}, true
	}
	if !ok && nama == "gizi" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeGizi()}, true
	}
	if !ok && nama == "tb" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeTB()}, true
	}
	if !ok && nama == "ptm" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodePTM()}, true
	}
	if !ok && nama == "ckg_balita" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeBalita()}, true
	}
	if !ok && nama == "hiv" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeHIVTunggal(), multi: s.Cat.KodeHIVGanda()}, true
	}
	if !ok && nama == "ghpr" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeGHPRTunggal(), multi: s.Cat.KodeGHPRGanda()}, true
	}
	if !ok && nama == "anthrax" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeAnthraxTunggal(), multi: s.Cat.KodeAnthraxGanda()}, true
	}
	if !ok && nama == "indera" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeInderaTunggal(), multi: s.Cat.KodeInderaGanda()}, true
	}
	if !ok && nama == BagianGeriLanjut && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeGeriTunggal()}, true
	}
	if !ok && nama == "smpk" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeSMPKTunggal(), multi: s.Cat.KodeSMPKGanda()}, true
	}
	if !ok && nama == "ckg_sekolah" && s.Cat != nil {
		b, ok = struct{ fields, multi []string }{fields: s.Cat.KodeSekolah()}, true
	}
	if !ok {
		return fmt.Errorf("bagian %q tidak dikenal", nama)
	}
	return s.edit(vid, oleh, "UPDATE pemeriksaan", func(e *Encounter) error {
		for _, f := range b.fields {
			if slices.Contains(tahan, f) {
				continue
			}
			e.Fields[f] = strings.TrimSpace(single[f])
		}
		for _, f := range b.multi {
			if slices.Contains(tahan, f) {
				continue
			}
			baru := append([]string(nil), multi[f]...)
			if f == "lab" && tahanLab != nil {
				baru = baru[:0]
				for _, k := range multi[f] {
					if !tahanLab(k) {
						baru = append(baru, k)
					}
				}
				for _, k := range e.Multi[f] {
					if tahanLab(k) {
						baru = append(baru, k)
					}
				}
			}
			e.Multi[f] = baru
		}
		return nil
	})
}

// TambahDx menambah diagnosis (diagnosis pertama menjadi utama).
func (s *Store) TambahDx(vid, kode, alias string, oleh audit.Pelaku) error {
	return s.TambahDxJaga(vid, kode, alias, oleh, nil)
}

// TambahDxJaga seperti TambahDx, tetapi diagnosis HIV ditolak (ErrHIVTertutup) bila izin tidak nil dan menolak kunjungan
// ini. Penilaian terjadi di bawah kunci yang sama dengan penulisan.
func (s *Store) TambahDxJaga(vid, kode, alias string, oleh audit.Pelaku, izin IzinHIV) error {
	i, ok := s.Cat.ICD(kode)
	if !ok {
		return errors.New("kode ICD-10 tidak dikenal")
	}
	kasus := s.KasusBawaan(vid, i.Kode)
	return s.edit(vid, oleh, "CREATE diagnosis", func(e *Encounter) error {
		if izin != nil && DxHIV([]Dx{{Kode: kode}, {Kode: i.Kode}}) && !izin(*e) {
			return ErrHIVTertutup
		}
		for _, d := range e.Dx {
			if d.Kode == kode {
				return errors.New("diagnosis sudah ada")
			}
		}
		e.Dx = append(e.Dx, Dx{Kode: i.Kode, Display: i.Display, Alias: alias, Kasus: kasus})
		return nil
	})
}

// HapusDx membuang diagnosis dari draf. Pemeriksaan yang sudah selesai tidak dapat diubah.
func (s *Store) HapusDx(vid string, idx int, oleh audit.Pelaku) error {
	return s.HapusDxJaga(vid, idx, oleh, nil)
}

// HapusDxJaga seperti HapusDx dengan penjagaan diagnosis HIV di bawah kunci penulisan (lihat TambahDxJaga).
func (s *Store) HapusDxJaga(vid string, idx int, oleh audit.Pelaku, izin IzinHIV) error {
	return s.edit(vid, oleh, "UPDATE diagnosis", func(e *Encounter) error {
		if dxIdxTertutup(e, idx, izin) {
			return ErrHIVTertutup
		}
		if idx < 0 || idx >= len(e.Dx) {
			return errors.New("diagnosis tidak ditemukan")
		}
		e.Dx = append(e.Dx[:idx], e.Dx[idx+1:]...)
		return nil
	})
}

// UtamakanDx memindahkan diagnosis ke urutan pertama.
func (s *Store) UtamakanDx(vid string, idx int, oleh audit.Pelaku) error {
	return s.UtamakanDxJaga(vid, idx, oleh, nil)
}

// UtamakanDxJaga seperti UtamakanDx dengan penjagaan diagnosis HIV di bawah kunci penulisan.
func (s *Store) UtamakanDxJaga(vid string, idx int, oleh audit.Pelaku, izin IzinHIV) error {
	return s.edit(vid, oleh, "UPDATE diagnosis utama", func(e *Encounter) error {
		if dxIdxTertutup(e, idx, izin) {
			return ErrHIVTertutup
		}
		if idx < 0 || idx >= len(e.Dx) {
			return errors.New("diagnosis tidak ditemukan")
		}
		d := e.Dx[idx]
		e.Dx = append(append([]Dx{d}, e.Dx[:idx]...), e.Dx[idx+1:]...)
		return nil
	})
}

// UbahKasusDx mengubah status kasus baru/lama satu diagnosis.
func (s *Store) UbahKasusDx(vid string, idx int, kasus string, oleh audit.Pelaku) error {
	return s.UbahKasusDxJaga(vid, idx, kasus, oleh, nil)
}

// UbahKasusDxJaga seperti UbahKasusDx dengan penjagaan diagnosis HIV di bawah kunci penulisan.
func (s *Store) UbahKasusDxJaga(vid string, idx int, kasus string, oleh audit.Pelaku, izin IzinHIV) error {
	if kasus != KasusBaru && kasus != KasusLama {
		return errors.New("status kasus harus baru atau lama")
	}
	return s.edit(vid, oleh, "UPDATE diagnosis kasus", func(e *Encounter) error {
		if dxIdxTertutup(e, idx, izin) {
			return ErrHIVTertutup
		}
		if idx < 0 || idx >= len(e.Dx) {
			return errors.New("diagnosis tidak ditemukan")
		}
		e.Dx[idx].Kasus = kasus
		return nil
	})
}

// TambahResep menambah obat dari daftar KFA.
func (s *Store) TambahResep(vid, kfa string, oleh audit.Pelaku) error {
	return s.TambahResepJaga(vid, kfa, oleh, nil)
}

// TambahResepJaga seperti TambahResep, tetapi pada kunjungan yang memuat data HIV (KunjunganHIV) ditolak dengan
// ErrHIVTertutup bila izin tidak nil dan menolak. Penilaian terjadi sebelum pemeriksaan duplikat dan di bawah kunci
// penulisan, jadi tidak ada petunjuk "obat sudah ada".
func (s *Store) TambahResepJaga(vid, kfa string, oleh audit.Pelaku, izin IzinHIV) error {
	o, ok := s.Cat.Obat(kfa)
	if !ok {
		return errors.New("kode KFA tidak dikenal")
	}
	return s.edit(vid, oleh, "CREATE resep", func(e *Encounter) error {
		if resepTertutup(*e, izin) {
			return ErrHIVTertutup
		}
		for _, r := range e.Resep {
			if r.Kfa == kfa {
				return errors.New("obat sudah ada di resep")
			}
		}
		e.Resep = append(e.Resep, Resep{Kfa: o.Kode, Nama: o.Nama, Bentuk: o.Bentuk})
		return nil
	})
}

// TambahRacikanJaga menambah satu baris resep racikan. Isian divalidasi dan dihitung penuh (BangunRacikan) sebelum
// disimpan, sehingga racikan yang kebutuhan bahannya tidak sah tidak pernah masuk resep. Penjagaan HIV sama dengan
// TambahResepJaga. Audit mencatat aksi dan kunjungan saja, tanpa kode atau nama obat.
func (s *Store) TambahRacikanJaga(vid string, m MasukanRacikan, oleh audit.Pelaku, izin IzinHIV) error {
	row, ok := s.Lk.KunjunganByID(vid)
	if !ok {
		return errors.New("kunjungan tidak ditemukan")
	}
	if row.K.TitikLayanan != "" {
		return errors.New("resep racikan tidak tersedia di Pustu")
	}
	return s.edit(vid, oleh, "CREATE resep racikan", func(e *Encounter) error {
		if resepTertutup(*e, izin) {
			return ErrHIVTertutup
		}
		r, err := s.Cat.BangunRacikan(m)
		if err != nil {
			return err
		}
		r.Kfa = kunciRacikan(e.Resep)
		e.Resep = append(e.Resep, r)
		return nil
	})
}

// PrefiksKunciRacikan mengawali Resep.Kfa pada baris racikan. Itu bukan kode KFA: hanya kunci unik dalam satu resep
// supaya peringatan dan peta per obat tidak bertabrakan. Kode KFA bahan ada di Racikan.Bahan.
const PrefiksKunciRacikan = "RACIK-"

// kunciRacikan memberi kunci unik berikutnya (RACIK-1, RACIK-2, ...) yang belum dipakai baris resep mana pun.
func kunciRacikan(resep []Resep) string {
	pakai := map[string]bool{}
	for _, r := range resep {
		pakai[r.Kfa] = true
	}
	for n := 1; ; n++ {
		k := PrefiksKunciRacikan + strconv.Itoa(n)
		if !pakai[k] {
			return k
		}
	}
}

// UbahResep mengubah dosis, jumlah, dan aturan pakai satu baris.
func (s *Store) UbahResep(vid string, idx int, dosis, aturan string, jumlah int, oleh audit.Pelaku) error {
	return s.UbahResepJaga(vid, idx, dosis, aturan, jumlah, oleh, nil)
}

// UbahResepJaga seperti UbahResep dengan penjagaan kunjungan HIV sebelum indeks dinilai (lihat TambahResepJaga).
func (s *Store) UbahResepJaga(vid string, idx int, dosis, aturan string, jumlah int, oleh audit.Pelaku, izin IzinHIV) error {
	if jumlah < 0 || jumlah > 999 {
		return errors.New("jumlah obat harus antara 0 dan 999")
	}
	return s.edit(vid, oleh, "UPDATE resep", func(e *Encounter) error {
		if resepTertutup(*e, izin) {
			return ErrHIVTertutup
		}
		if idx < 0 || idx >= len(e.Resep) {
			return errors.New("baris resep tidak ditemukan")
		}
		if e.Resep[idx].Racikan != nil { // jumlah satuan jadi memengaruhi kebutuhan bahan (d.t.d.): hitung ulang dulu
			probe := e.Resep[idx]
			probe.Jumlah = jumlah
			if _, err := probe.Hitung(); err != nil {
				return err
			}
		}
		e.Resep[idx].Dosis = strings.TrimSpace(dosis)
		e.Resep[idx].Aturan = strings.TrimSpace(aturan)
		e.Resep[idx].Jumlah = jumlah
		return nil
	})
}

// HapusResep membuang baris resep dari draf.
func (s *Store) HapusResep(vid string, idx int, oleh audit.Pelaku) error {
	return s.HapusResepJaga(vid, idx, oleh, nil)
}

// HapusResepJaga seperti HapusResep dengan penjagaan kunjungan HIV sebelum indeks dinilai (lihat TambahResepJaga).
func (s *Store) HapusResepJaga(vid string, idx int, oleh audit.Pelaku, izin IzinHIV) error {
	return s.edit(vid, oleh, "UPDATE resep", func(e *Encounter) error {
		if resepTertutup(*e, izin) {
			return ErrHIVTertutup
		}
		if idx < 0 || idx >= len(e.Resep) {
			return errors.New("baris resep tidak ditemukan")
		}
		e.Resep = append(e.Resep[:idx], e.Resep[idx+1:]...)
		return nil
	})
}

// TebusLuarJaga menandai atau membatalkan tanda "tebus di luar (stok kosong)" pada satu baris resep. Penjagaan HIV
// sama dengan UbahResepJaga. Audit mencatat aksi dan kunjungan saja, tanpa kode KFA.
func (s *Store) TebusLuarJaga(vid string, idx int, tebus bool, oleh audit.Pelaku, izin IzinHIV) error {
	return s.edit(vid, oleh, "UPDATE resep tebus luar", func(e *Encounter) error {
		if resepTertutup(*e, izin) {
			return ErrHIVTertutup
		}
		if idx < 0 || idx >= len(e.Resep) {
			return errors.New("baris resep tidak ditemukan")
		}
		e.Resep[idx].TebusLuar = tebus
		return nil
	})
}

// ResepDitagih mengembalikan baris resep yang berasal dari stok Puskesmas (bukan tebus luar).
func ResepDitagih(resep []Resep) []Resep {
	var out []Resep
	for _, r := range resep {
		if !r.TebusLuar {
			out = append(out, r)
		}
	}
	return out
}

// TerapkanTemplate mengisi SOAP (hanya bagian yang masih kosong), menambah diagnosis, edukasi, dan paket resep contoh.
func (s *Store) TerapkanTemplate(vid, kode string, oleh audit.Pelaku) error {
	t, ok := s.Cat.Template(kode)
	if !ok {
		return errors.New("template tidak ditemukan")
	}
	icd, ok := s.Cat.ICD(kode)
	if !ok {
		return errors.New("kode ICD-10 template tidak dikenal")
	}
	return s.edit(vid, oleh, "UPDATE template", func(e *Encounter) error {
		isi := func(k, v string) {
			if strings.TrimSpace(e.Fields[k]) == "" {
				e.Fields[k] = v
			}
		}
		if !contains(e.Templates, kode) {
			e.Templates = append(e.Templates, kode)
		}
		isi("soap_s", t.S)
		isi("soap_o", t.O)
		isi("soap_a", t.A+" — "+t.Nama)
		isi("soap_p", t.P)
		for _, ed := range t.Edukasi {
			if !contains(e.Multi["edukasi"], ed) {
				e.Multi["edukasi"] = append(e.Multi["edukasi"], ed)
			}
		}
		ada := false
		for _, d := range e.Dx {
			ada = ada || d.Kode == kode
		}
		if !ada {
			e.Dx = append(e.Dx, Dx{Kode: icd.Kode, Display: icd.Display, Alias: t.Nama})
		}
		for _, p := range s.Cat.Paket(kode) {
			dup := false
			for _, r := range e.Resep {
				dup = dup || r.Kfa == p.Kfa
			}
			if dup {
				continue
			}
			o, _ := s.Cat.Obat(p.Kfa)
			e.Resep = append(e.Resep, Resep{Kfa: p.Kfa, Nama: o.Nama, Bentuk: o.Bentuk, Dosis: p.Dosis, Aturan: p.Aturan, Catatan: p.Catatan, Jumlah: p.Jumlah, Paket: true})
		}
		return nil
	})
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// Selesai mengunci pemeriksaan tanpa tanda tangan (dipakai uji unit). Lihat SelesaiTTD.
func (s *Store) Selesai(vid string, abaikan []string, oleh audit.Pelaku) error {
	return s.SelesaiTTD(vid, abaikan, oleh, nil)
}

// SelesaiTTD mengunci pemeriksaan dan menandai kunjungan SELESAI. Peringatan yang diabaikan dicatat. Bila ttd tidak
// nil, waktu dan sidik isi diisi pada saat penguncian sehingga tanda tangan mengikat isi yang terkunci.
func (s *Store) SelesaiTTD(vid string, abaikan []string, oleh audit.Pelaku, ttd *TandaTangan) error {
	// Periksa status kunjungan lebih dulu agar pemeriksaan tidak terkunci sementara status kunjungan gagal diubah.
	if s.Get(vid).Selesai {
		return ErrTerkunci
	}
	if b, ok := s.Lk.KunjunganByID(vid); ok && b.K.Status != "DIPERIKSA" {
		return fmt.Errorf("kunjungan berstatus %s; pemeriksaan hanya dapat diselesaikan saat pasien sedang diperiksa", b.K.Status)
	}
	err := s.edit(vid, oleh, "SIGN pemeriksaan", func(e *Encounter) error {
		e.Selesai = true
		e.SelesaiAt = s.Nowf().Truncate(time.Microsecond)
		e.Diabaikan = abaikan
		if ttd != nil {
			t := *ttd
			t.Waktu = e.SelesaiAt
			t.Sidik = SidikIsi(*e, t.PasienID)
			e.TTD = &t
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := s.Lk.UbahStatus(vid, "SELESAI", oleh); err != nil {
		return fmt.Errorf("ubah status kunjungan: %w", err)
	}
	return nil
}

// ---------- Validasi dan kesiapan ----------

type rentang struct {
	min, max float64
	label    string
}

var batas = map[string]rentang{
	"td_sis": {40, 300, "Tekanan darah sistolik"}, "td_dia": {20, 200, "Tekanan darah diastolik"},
	"suhu": {30, 45, "Suhu"}, "nadi": {20, 250, "Nadi"}, "napas": {5, 80, "Frekuensi napas"},
	"spo2": {50, 100, "SpO2"}, "tb": {30, 250, "Tinggi badan"}, "bb": {1, 300, "Berat badan"},
	"lila": {5, 60, "Lingkar lengan atas"},
}

// Validasi memeriksa isian angka tanda vital dan antropometri. Mengembalikan pesan per isian.
func Validasi(f map[string]string) map[string]string {
	out := map[string]string{}
	for k, r := range batas {
		v := strings.TrimSpace(strings.ReplaceAll(f[k], ",", "."))
		if v == "" {
			continue
		}
		n, err := strconv.ParseFloat(v, 64)
		switch {
		case err != nil:
			out[k] = r.label + " harus berupa angka."
		case n < r.min || n > r.max:
			out[k] = fmt.Sprintf("%s di luar rentang wajar (%g–%g).", r.label, r.min, r.max)
		}
	}
	if s, d := f["td_sis"], f["td_dia"]; out["td_sis"] == "" && out["td_dia"] == "" && s != "" && d != "" {
		a, _ := strconv.ParseFloat(s, 64)
		b, _ := strconv.ParseFloat(d, 64)
		if b >= a {
			out["td_dia"] = "Diastolik harus lebih rendah dari sistolik."
		}
	}
	return out
}

// IMT menghitung indeks massa tubuh dari isian; kosong bila belum bisa dihitung.
func IMT(f map[string]string) string {
	tb, e1 := strconv.ParseFloat(strings.ReplaceAll(f["tb"], ",", "."), 64)
	bb, e2 := strconv.ParseFloat(strings.ReplaceAll(f["bb"], ",", "."), 64)
	if e1 != nil || e2 != nil || tb < 30 || bb <= 0 {
		return ""
	}
	m := tb / 100
	return fmt.Sprintf("%.1f", bb/(m*m))
}

// Peringatan adalah satu temuan pengecekan kesiapan (lunak, tidak memblokir).
type Peringatan struct {
	Kode, Pesan, Bagian string
}

var antibiotik = []string{"amoxicillin", "ampicillin", "azithromycin", "cefadroxil", "cefixime", "cefotaxime", "ceftriaxone", "ciprofloxacin",
	"clindamycin", "cotrimoxazole", "doxycycline", "erythromycin", "gentamicin", "levofloxacin", "metronidazole", "penicillin", "tetracycline", "cefuroxime"}

// Antibiotik menyatakan apakah nama obat termasuk antibiotik yang umum.
func Antibiotik(nama string) bool {
	n := strings.ToLower(nama)
	for _, a := range antibiotik {
		if strings.Contains(n, a) {
			return true
		}
	}
	return false
}

// KodeISPANonPneumonia adalah kategori ICD-10 ISPA non-pneumonia menurut Tabel 10 Lampiran Permenkes 31/2019
// (butir V.5): J00, J01, J04, J05, J06, J10, J11. Faringitis (J02) dan tonsilitis (J03) tidak termasuk.
var KodeISPANonPneumonia = map[string]bool{"J00": true, "J01": true, "J04": true, "J05": true, "J06": true, "J10": true, "J11": true}

// ISPANonPneumonia menyatakan apakah ada diagnosis ISPA non-pneumonia (KodeISPANonPneumonia) tanpa pneumonia (J12–J18).
func ISPANonPneumonia(dx []Dx) bool {
	ispa, pneu := false, false
	for _, d := range dx {
		k := head3(d.Kode)
		if KodeISPANonPneumonia[k] {
			ispa = true
		}
		if k >= "J12" && k <= "J18" {
			pneu = true
		}
	}
	return ispa && !pneu
}

// Kesiapan memeriksa kelengkapan secara lokal (tanpa panggilan jaringan) sebelum pemeriksaan diselesaikan.
func Kesiapan(e Encounter, p loket.Pasien, penjamin string) []Peringatan {
	var w []Peringatan
	add := func(k, pesan, bag string) { w = append(w, Peringatan{k, pesan, bag}) }
	f := e.Fields
	if f["keluhan_utama"] == "" {
		add("keluhan", "Keluhan utama belum diisi.", "anamnesis")
	}
	if f["td_sis"] == "" && f["suhu"] == "" && f["nadi"] == "" && f["napas"] == "" {
		add("ttv", "Tanda vital belum diisi.", "fisik")
	}
	if len(e.Dx) == 0 {
		if penjamin == "BPJS" {
			add("dx", "Belum ada diagnosis ICD-10. Pasien JKN memerlukan diagnosis untuk klaim.", "diagnosis")
		} else {
			add("dx", "Belum ada diagnosis ICD-10.", "diagnosis")
		}
	}
	if p.NIK == "" {
		add("nik", "Pasien belum punya NIK, sehingga belum bisa dipetakan ke ID SATUSEHAT (SS).", "")
	}
	if ISPANonPneumonia(e.Dx) {
		for _, r := range e.Resep {
			if Antibiotik(r.Nama) {
				add("por-"+r.Kfa, r.Nama+": antibiotik pada ISPA non-pneumonia perlu ditinjau (penggunaan obat rasional).", "resep")
			}
		}
	}
	for _, n := range TindakanTanpaKode(e) {
		add("tdk-"+n, n+": belum punya kode ICD-9-CM, sehingga tindakan belum dapat dikirim ke SATUSEHAT.", "tatalaksana")
	}
	if f["prognosis"] == "" || f["cara_keluar"] == "" {
		add("akhir", "Prognosis atau cara keluar belum dipilih.", "akhir")
	}
	return w
}

// ResepBelumLengkap mengembalikan obat yang belum berdosis atau berjumlah. Ini syarat wajib menyelesaikan pemeriksaan
// (bukan peringatan lunak): Apotek tidak boleh menebak dosis atau jumlah obat, demi keselamatan pasien.
func ResepBelumLengkap(e Encounter) []string {
	var out []string
	for _, r := range e.Resep {
		switch {
		case strings.TrimSpace(r.Dosis) == "" && r.Jumlah <= 0:
			out = append(out, r.Nama+": dosis dan jumlah belum diisi.")
		case strings.TrimSpace(r.Dosis) == "":
			out = append(out, r.Nama+": dosis belum diisi.")
		case r.Jumlah <= 0:
			out = append(out, r.Nama+": jumlah belum diisi.")
		}
	}
	return out
}
