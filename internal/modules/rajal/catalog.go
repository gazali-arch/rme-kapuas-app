// Package rajal berisi prototipe Rawat Jalan "Kunjungan Sakit" pada ruang kerja RME Puskesmas.
// Data berada di memori dan seluruhnya dummy. Template SOAP dan paket resep adalah CONTOH yang belum ditinjau dokter.
package rajal

import (
	"encoding/csv"
	"fmt"
	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
	"github.com/gazali-arch/rme-kapuas-app/internal/lansia"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// ICD adalah satu kode diagnosis ICD-10 (versi 2010).
type ICD struct {
	Kode, Display string
	lower         string
}

// HasilICD adalah satu baris hasil pencarian diagnosis.
type HasilICD struct {
	Kode, Display string
	Alias         string // nama Indonesia yang cocok dengan pencarian, bila ada
	Tuntas        bool   // termasuk 144 diagnosis yang harus tuntas di FKTP
	Konsil        bool   // alias berasal dari daftar penyakit Konsil
	Rujuk         bool   // penyakit Konsil kategori tata laksana awal lalu rujuk
}

// Obat adalah produk induk KFA (kode 92) yang tercantum dalam Fornas.
type Obat struct {
	Kode, Nama, Bentuk, Satuan string
	lower                      string
}

// Template adalah template SOAP contoh untuk satu diagnosis.
type Template struct {
	Kode, Nama, Poli              string
	S, O, A, P                    string
	Edukasi                       []string
	Komplikasi, RujukBila, Sumber string
	StatusDoc                     string
}

// PaketItem adalah satu obat dalam paket resep contoh.
type PaketItem struct {
	Paket, Kode, Umur, Kfa, Nama, Dosis string
	Jumlah                              int
	Aturan, Catatan                     string
}

// Frasa adalah satu pilihan isian cepat. Teks tetap dapat diubah petugas.
type Frasa struct{ Label, Teks string }

type alias struct {
	nama, kode    string
	konsil, rujuk bool
}

// Catalog menyimpan data rujukan klinis yang dimuat satu kali saat server mulai.
type Catalog struct {
	icd                  []ICD
	icdByCode            map[string]*ICD
	tuntas               map[string]bool // kode 3 karakter
	aliases              []alias
	obat                 []Obat
	obatByKfa            map[string]*Obat
	Templates            []Template
	paket                []PaketItem
	Frasa                map[string][]Frasa         // per isian
	Normal               map[string]string          // teks "normal" per isian temuan fisik
	Vaksin               []Vaksin                   // vaksin program imunisasi (Kunjungan Sehat)
	ButirANC             []ButirKIA                 // butir layanan ANC terpadu (data/kia/anc.csv)
	ButirNifas           []ButirKIA                 // butir layanan nifas (data/poned/nifas.csv, Buku KIA)
	ObatPustu            []ObatPustu                // daftar obat pelimpahan wewenang Pustu
	KR                   KatalogKR                  // pilihan isian kunjungan rumah Pustu (data/klinis/kunjungan-rumah.csv)
	PTM                  []SkriningPTM              // butir skrining PTM dewasa dan lansia (data/klinis/ptm-skrining.csv)
	PTMVisus             []Visus                    // pilihan tajam penglihatan (data/klinis/ptm-visus.csv)
	PTMMata              []FaktorRisikoPTM          // pemeriksaan mata dan telinga PTM (data/klinis/ptm-mata-telinga.csv)
	UBM                  KatalogUBM                 // layanan Upaya Berhenti Merokok (data/klinis/ubm-*.csv)
	PTMFaktor            []FaktorRisikoPTM          // riwayat dan faktor risiko PTM (data/klinis/ptm-faktor-risiko.csv)
	PTMInterpretasi      []InterpretasiSatusehat    // padanan interpretasi PTM ke SATUSEHAT (data/klinis/ptm-interpretasi-satusehat.csv)
	MTBS                 []DomainMTBS               // bagian pemeriksaan MTBS dan MTBM (data/klinis/mtbs-domain.csv)
	GiziInterpretasi     []InterpretasiSatusehat    // padanan interpretasi Gizi ke SATUSEHAT (data/klinis/gizi-interpretasi-satusehat.csv)
	NeonatusInterpretasi []InterpretasiSatusehat    // padanan berat lahir dan z-score ke SATUSEHAT (data/klinis/neonatus-interpretasi-satusehat.csv)
	PadananGiziAnak      []PadananGiziAnak          // kategori status gizi anak ke kode SATUSEHAT (data/klinis/status-gizi-anak-satusehat.csv)
	ImunisasiJenis       []JenisImunisasiSatusehat  // padanan jenis imunisasi ke CVX (data/klinis/imunisasi-jenis-satusehat.csv)
	KIPIGejala           []GejalaKIPISatusehat      // gejala KIPI SATUSEHAT (data/klinis/kipi-gejala-satusehat.csv)
	ANCKomplikasi        []KomplikasiANC            // komplikasi kehamilan menurut lampiran ANC SATUSEHAT (data/klinis/anc-komplikasi-icd10.csv)
	RujukanKode          []KodeRujukan              // kode rujukan pasien SATUSEHAT (data/klinis/rujukan-kode-satusehat.csv)
	ANCKode              []KodeANC                  // pemetaan kode ANC versi 1.0 ke 1.1 (data/klinis/anc-pemetaan-kode-v11.csv)
	GiziKode             []KodeGiziSatusehat        // kode pilihan asuhan gizi SATUSEHAT (data/klinis/gizi-kode-satusehat.csv)
	MTBSPadanan          map[string][]PadananMTBS   // padanan klasifikasi MTBS ke SATUSEHAT (data/klinis/mtbs-padanan-satusehat.csv)
	IsianKIA             []IsianKIA                 // isian terstruktur nifas dan neonatus (data/klinis/nifas-neonatus-isian.csv)
	TBTCM                []LangkahTCM               // padanan hasil TCM TB ke SATUSEHAT (data/klinis/tb-tcm-satusehat.csv)
	TBKode               []KodeTBSatusehat          // kode pilihan TB SATUSEHAT (data/klinis/tb-kode-satusehat.csv)
	Gigi                 []KondisiGigi              // daftar singkatan odontogram (data/klinis/gigi-kondisi.csv)
	ButirNeonatal        []ButirKIA                 // butir layanan kunjungan neonatal (data/kia/neonatal.csv)
	Konsil               []SistemKonsil             // penyakit Konsil menurut sistem tubuh (data/klinis/konsil-penyakit.csv)
	Gizi                 []BagianGizi               // isian asuhan gizi (data/klinis/gizi-asuhan.csv)
	KenaikanBB           []KenaikanBBHamil          // kenaikan berat badan hamil menurut IMT (data/klinis/kenaikan-bb-hamil.csv)
	Askep                []DiagnosisAskep           // contoh asuhan keperawatan (data/klinis/askep-contoh.csv)
	SMPK                 KatalogSMPK                // Sertifikat Medis Penyebab Kematian (data/klinis/smpk-*.csv)
	GHPR                 KatalogGHPR                // gigitan hewan penular rabies (data/klinis/ghpr-*.csv)
	Anthrax              KatalogAnthrax             // antraks (data/klinis/anthrax-*.csv)
	Indera               KatalogIndera              // registrasi mata dan telinga (data/klinis/indera-*.csv)
	GeriLanjut           KatalogGeri                // skrining geriatri lanjutan (data/klinis/geriatri-*.csv)
	HIV                  KatalogHIV                 // konseling dan tes HIV serta skrining IMS (data/klinis/hiv-*.csv)
	Ambang               map[string][]Ambang        // ambang klasifikasi CKG berversi
	Lansia               *lansia.Instrumen          // SKILAS dan AKS (CKG lansia)
	Antro                *antropometri.Standar      // Standar Antropometri Anak (CKG balita dan sekolah)
	GiziAnak             map[string][]KategoriGizi  // kategori status gizi anak per kelompok indeks
	Balita               []ItemBalita               // pemeriksaan pilihan CKG balita
	AmbangSekolah        map[string][]AmbangSekolah // ambang klasifikasi CKG Sekolah berversi
	Sekolah              []ItemSekolah              // pemeriksaan pilihan CKG Sekolah
	Lab                  []LabDef                   // pemeriksaan laboratorium yang dapat dipesan
	AturanPaket          []AturanPaketObat          // aturan usulan paket obat retribusi
	Tindakan             []TindakanDef              // tindakan medis terstruktur
}

func readCSV(fsys fs.FS, name string) ([]map[string]string, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", name, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("berkas kosong: %s", name)
	}
	out := make([]map[string]string, 0, len(rows)-1)
	for _, r := range rows[1:] {
		m := make(map[string]string, len(r))
		for i, h := range rows[0] {
			if i < len(r) {
				m[h] = r[i]
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// LoadCatalog membaca ICD-10, 144 diagnosis, obat Fornas, template SOAP, dan paket resep.
func LoadCatalog(fsys fs.FS) (*Catalog, error) {
	c := &Catalog{icdByCode: map[string]*ICD{}, tuntas: map[string]bool{}, obatByKfa: map[string]*Obat{}, Frasa: map[string][]Frasa{}, Normal: map[string]string{}}
	rows, err := readCSV(fsys, "data/terminologi/icd10.csv")
	if err != nil {
		return nil, err
	}
	c.icd = make([]ICD, 0, len(rows))
	for _, r := range rows {
		c.icd = append(c.icd, ICD{Kode: r["kode"], Display: r["display"], lower: strings.ToLower(r["display"])})
	}
	for i := range c.icd {
		c.icdByCode[c.icd[i].Kode] = &c.icd[i]
	}
	rows, err = readCSV(fsys, "data/terminologi/diagnosis-144.csv")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		c.tuntas[r["icd10_3karakter"]] = true
		c.aliases = append(c.aliases, alias{nama: r["diagnosis"], kode: r["icd10_3karakter"]})
	}
	if err = loadKonsil(fsys, c); err != nil {
		return nil, err
	}
	if c.Gizi, err = loadGizi(fsys); err != nil {
		return nil, err
	}
	if c.KenaikanBB, err = loadKenaikanBB(fsys); err != nil {
		return nil, err
	}
	if c.GiziInterpretasi, err = loadInterpretasi(fsys, "gizi-interpretasi-satusehat.csv"); err != nil {
		return nil, err
	}
	if c.GiziKode, err = loadKodeGizi(fsys, c.KenaikanBB); err != nil {
		return nil, err
	}
	if c.Askep, err = loadAskep(fsys); err != nil {
		return nil, err
	}
	rows, err = readCSV(fsys, "data/terminologi/obat-fornas.csv")
	if err != nil {
		return nil, err
	}
	c.obat = make([]Obat, 0, len(rows))
	for _, r := range rows {
		c.obat = append(c.obat, Obat{Kode: r["kfa_template"], Nama: r["nama"], Bentuk: r["bentuk"], Satuan: r["satuan"], lower: strings.ToLower(r["nama"])})
	}
	for i := range c.obat {
		c.obatByKfa[c.obat[i].Kode] = &c.obat[i]
	}
	if c.Vaksin, err = loadVaksin(fsys); err != nil {
		return nil, err
	}
	if c.ImunisasiJenis, err = loadImunisasiJenis(fsys, c.Vaksin); err != nil {
		return nil, err
	}
	if c.KIPIGejala, err = loadKIPI(fsys); err != nil {
		return nil, err
	}
	if c.ButirANC, err = loadButir(fsys, "data/kia/anc.csv"); err != nil {
		return nil, err
	}
	if c.ButirNifas, err = loadButir(fsys, "data/poned/nifas.csv"); err != nil {
		return nil, err
	}
	if c.ObatPustu, err = loadObatPustu(fsys); err != nil {
		return nil, err
	}
	if c.MTBS, err = loadMTBS(fsys); err != nil {
		return nil, err
	}
	if c.MTBSPadanan, err = loadPadananMTBS(fsys, c.MTBS); err != nil {
		return nil, err
	}
	if c.TBKode, err = loadKodeTB(fsys); err != nil {
		return nil, err
	}
	if c.IsianKIA, err = loadIsianKIA(fsys); err != nil {
		return nil, err
	}
	if c.TBTCM, err = loadTCM(fsys); err != nil {
		return nil, err
	}
	if c.Gigi, err = loadGigi(fsys); err != nil {
		return nil, err
	}
	if c.PTM, err = loadPTM(fsys); err != nil {
		return nil, err
	}
	if c.PTMInterpretasi, err = loadInterpretasiPTM(fsys); err != nil {
		return nil, err
	}
	if c.PTMFaktor, err = loadFaktorPTM(fsys); err != nil {
		return nil, err
	}
	if c.UBM, err = loadUBM(fsys); err != nil {
		return nil, err
	}
	if c.PTMVisus, err = loadVisus(fsys); err != nil {
		return nil, err
	}
	if c.PTMMata, err = loadMataTelinga(fsys, c.PTMVisus); err != nil {
		return nil, err
	}
	if c.ANCKomplikasi, err = loadKomplikasiANC(fsys, c.icdByCode); err != nil {
		return nil, err
	}
	if c.RujukanKode, err = loadKodeRujukan(fsys); err != nil {
		return nil, err
	}
	if c.ANCKode, err = loadKodeANC(fsys); err != nil {
		return nil, err
	}
	if c.KR, err = loadKR(fsys); err != nil {
		return nil, err
	}
	if c.ButirNeonatal, err = loadButir(fsys, "data/kia/neonatal.csv"); err != nil {
		return nil, err
	}
	if c.Ambang, err = loadAmbang(fsys); err != nil {
		return nil, err
	}
	if c.Lansia, err = lansia.Muat(fsys); err != nil {
		return nil, fmt.Errorf("instrumen lansia: %w", err)
	}
	if c.Antro, err = antropometri.Muat(fsys); err != nil {
		return nil, fmt.Errorf("standar antropometri: %w", err)
	}
	if c.GiziAnak, err = loadGiziAnak(fsys); err != nil {
		return nil, err
	}
	if c.NeonatusInterpretasi, err = loadInterpretasi(fsys, "neonatus-interpretasi-satusehat.csv"); err != nil {
		return nil, err
	}
	if c.PadananGiziAnak, err = loadPadananGiziAnak(fsys, c.NeonatusInterpretasi, c.GiziAnak); err != nil {
		return nil, err
	}
	if c.Balita, err = loadItemBalita(fsys); err != nil {
		return nil, err
	}
	if c.AmbangSekolah, err = loadAmbangSekolah(fsys); err != nil {
		return nil, err
	}
	if c.Sekolah, err = loadItemSekolah(fsys); err != nil {
		return nil, err
	}
	if c.Lab, err = loadLab(fsys); err != nil {
		return nil, err
	}
	if c.AturanPaket, err = loadPaketObat(fsys); err != nil {
		return nil, err
	}
	if c.Tindakan, err = loadTindakan(fsys); err != nil {
		return nil, err
	}
	rows, err = readCSV(fsys, "data/klinis/template-soap-contoh.csv")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		t := Template{Kode: r["kode_icd10"], Nama: r["nama_diagnosis"], Poli: r["poli"], S: r["subjektif_default"], O: r["objektif_default"],
			A: r["asesmen"], P: r["plan_default"], Komplikasi: r["komplikasi"], RujukBila: r["rujuk_bila"], Sumber: r["sumber"], StatusDoc: r["status"]}
		for _, e := range strings.Split(r["edukasi"], ";") {
			if e = strings.TrimSpace(e); e != "" {
				t.Edukasi = append(t.Edukasi, e)
			}
		}
		c.Templates = append(c.Templates, t)
		c.aliases = append(c.aliases, alias{nama: t.Nama, kode: t.Kode})
	}
	rows, err = readCSV(fsys, "data/klinis/frasa-cepat.csv")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r["jenis"] == "normal" {
			c.Normal[r["kolom"]] = r["teks"]
			continue
		}
		c.Frasa[r["kolom"]] = append(c.Frasa[r["kolom"]], Frasa{Label: r["label"], Teks: r["teks"]})
	}
	rows, err = readCSV(fsys, "data/klinis/paket-resep-contoh.csv")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		n, err := strconv.Atoi(r["jumlah"])
		if err != nil {
			return nil, fmt.Errorf("paket resep %s: jumlah tidak valid", r["nama_paket"])
		}
		it := PaketItem{Paket: r["nama_paket"], Kode: r["kode_icd10"], Umur: r["kelompok_umur"], Kfa: r["kfa_template"], Nama: r["nama_obat"],
			Dosis: r["dosis"], Jumlah: n, Aturan: r["aturan"], Catatan: r["catatan"]}
		if _, ok := c.obatByKfa[it.Kfa]; !ok {
			return nil, fmt.Errorf("paket resep %s: kode KFA %s tidak ada di daftar obat", it.Paket, it.Kfa)
		}
		c.paket = append(c.paket, it)
	}
	if c.SMPK, err = loadSMPK(fsys); err != nil {
		return nil, err
	}
	if c.HIV, err = loadHIV(fsys); err != nil {
		return nil, err
	}
	if c.GHPR, err = loadGHPR(fsys); err != nil {
		return nil, err
	}
	if c.Anthrax, err = loadAnthrax(fsys); err != nil {
		return nil, err
	}
	if c.Indera, err = loadIndera(fsys, c.PTMVisus); err != nil {
		return nil, err
	}
	if c.GeriLanjut, err = loadGeri(fsys); err != nil {
		return nil, err
	}
	return c, nil
}

// Template mengembalikan template menurut kode ICD-10 persis.
func (c *Catalog) Template(kode string) (Template, bool) {
	for _, t := range c.Templates {
		if t.Kode == kode {
			return t, true
		}
	}
	return Template{}, false
}

// Paket mengembalikan obat pada paket resep contoh untuk kode diagnosis.
func (c *Catalog) Paket(kode string) []PaketItem {
	var out []PaketItem
	for _, p := range c.paket {
		if p.Kode == kode {
			out = append(out, p)
		}
	}
	return out
}

// ICD mengembalikan satu kode ICD-10.
func (c *Catalog) ICD(kode string) (ICD, bool) {
	p, ok := c.icdByCode[kode]
	if !ok {
		return ICD{}, false
	}
	return *p, true
}

// Obat mengembalikan satu obat menurut kode KFA.
func (c *Catalog) Obat(kfa string) (Obat, bool) {
	p, ok := c.obatByKfa[kfa]
	if !ok {
		return Obat{}, false
	}
	return *p, true
}

var reKode = regexp.MustCompile(`^[A-Z]\d{0,2}(\.\d*)?$`)

// CariICD mencari diagnosis menurut kode (awalan) atau nama. Nama Indonesia dari daftar 144 diagnosis
// dan template ikut dicari, karena nama pada ICD-10 berbahasa Inggris.
func (c *Catalog) CariICD(q string, limit int) []HasilICD {
	ql := strings.ToLower(strings.TrimSpace(q))
	if len([]rune(ql)) < 2 {
		return nil
	}
	kodeQ := strings.ToUpper(strings.ReplaceAll(ql, " ", ""))
	terms := strings.Fields(ql)
	type hit struct {
		h     HasilICD
		score int
	}
	var hits []hit
	seen := map[string]bool{}
	add := func(i *ICD, al string, score int, k alias) {
		key := i.Kode
		if k.konsil {
			// Beberapa penyakit Konsil dapat memakai satu kode ICD-10 (mis. kejang demam sederhana dan komplikata):
			// tiap nama tetap muncul sebagai pilihan sendiri.
			key = i.Kode + "|" + al
		}
		if seen[key] || (!k.konsil && seen[i.Kode]) {
			return
		}
		seen[key] = true
		seen[i.Kode] = true
		t := c.tuntas[head3(i.Kode)]
		if t {
			score -= 50
		}
		hits = append(hits, hit{HasilICD{Kode: i.Kode, Display: i.Display, Alias: al, Tuntas: t, Konsil: k.konsil, Rujuk: k.rujuk}, score})
	}
	for _, a := range c.aliases {
		if i, ok := c.icdByCode[a.kode]; ok && containsAll(strings.ToLower(a.nama), terms) {
			skor := -100
			if a.konsil {
				skor = -90 // setelah 144 diagnosis FKTP
			}
			add(i, a.nama, skor, a)
		}
	}
	isKode := reKode.MatchString(kodeQ)
	for k := range c.icd {
		i := &c.icd[k]
		switch {
		case isKode && strings.HasPrefix(i.Kode, kodeQ):
			add(i, "", len(i.Kode), alias{})
		case wordPrefixAll(i.lower, terms):
			add(i, "", 100+len(i.Kode), alias{})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool {
		if hits[a].score != hits[b].score {
			return hits[a].score < hits[b].score
		}
		return hits[a].h.Kode < hits[b].h.Kode
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]HasilICD, len(hits))
	for i, h := range hits {
		out[i] = h.h
	}
	return out
}

func containsAll(s string, terms []string) bool {
	for _, t := range terms {
		if !strings.Contains(s, t) {
			return false
		}
	}
	return len(terms) > 0
}

// CariObat mencari obat Fornas menurut nama.
func (c *Catalog) CariObat(q string, limit int) []Obat {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(q)))
	if len(terms) == 0 || len([]rune(strings.Join(terms, ""))) < 2 {
		return nil
	}
	var out []Obat
	for _, o := range c.obat {
		if containsAll(o.lower, terms) {
			out = append(out, o)
			if len(out) >= limit*4 {
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := strings.HasPrefix(out[i].lower, terms[0]), strings.HasPrefix(out[j].lower, terms[0])
		if si != sj {
			return si
		}
		return len(out[i].Nama) < len(out[j].Nama)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// head3 mengembalikan tiga karakter pertama kode (kategori ICD-10).
func head3(kode string) string {
	if len(kode) < 3 {
		return kode
	}
	return kode[:3]
}

// wordPrefixAll benar bila setiap kata pencarian adalah awalan dari salah satu kata pada s.
// Dengan begitu "ispa" tidak cocok dengan "epispadias".
func wordPrefixAll(s string, terms []string) bool {
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, t := range terms {
		ok := false
		for _, w := range words {
			if strings.HasPrefix(w, t) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return len(terms) > 0
}

// JumlahICD mengembalikan jumlah kode ICD-10 pada katalog.
func (c *Catalog) JumlahICD() int { return len(c.icd) }

// JumlahObat mengembalikan jumlah obat Fornas pada katalog.
func (c *Catalog) JumlahObat() int { return len(c.obat) }

// KFAPaket mengembalikan kode KFA obat pada paket resep contoh, tanpa duplikat (dipakai stok contoh Apotek).
func (c *Catalog) KFAPaket() []string {
	var out []string
	ada := map[string]bool{}
	for _, p := range c.paket {
		if !ada[p.Kfa] {
			ada[p.Kfa] = true
			out = append(out, p.Kfa)
		}
	}
	return out
}

// AcuanLB1 mengembalikan kategori ICD-10 (3 karakter) dari 144 diagnosis tuntas FKTP, urut kode. Dipakai sebagai
// baris acuan LB-1 yang tetap tercetak walau nol (Zero Reporting).
func (c *Catalog) AcuanLB1() []string {
	out := make([]string, 0, len(c.tuntas))
	for k := range c.tuntas {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// NamaKategori mengembalikan judul kategori ICD-10 3 karakter (judul WHO dari icd10.csv), atau nama diagnosis FKTP
// bila judul tidak ada.
func (c *Catalog) NamaKategori(kat string) string {
	if p, ok := c.icdByCode[kat]; ok {
		return p.Display
	}
	for _, a := range c.aliases {
		if a.kode == kat {
			return a.nama
		}
	}
	return kat
}
