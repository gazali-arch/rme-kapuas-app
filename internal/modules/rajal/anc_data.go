package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"
)

// Data kehamilan dan pemeriksaan ANC tambahan menurut Playbook SATUSEHAT Antenatal Care (repo referensi
// satusehat/interoperabilitas/playbook-antenatal-care-anc.pdf, Tabel 2): gravida, partus, abortus, HPHT, hari perkiraan lahir,
// berat badan sebelum hamil, target kenaikan berat badan, golongan darah, rhesus, makanan tambahan, jumlah janin, taksiran berat
// janin, "4 terlalu", status tes dasar, dan pemeriksaan fisik ibu. Aplikasi hanya mencatat dan menghitung tanggal serta
// jumlah; hasil tes HIV, sifilis, dan hepatitis B tidak dicatat di sini (hanya status dilakukan), karena data sensitif menunggu
// keputusan Dinkes (daftar-keputusan nomor 6).

// KenaikanBBHamil adalah satu rentang kenaikan berat badan total selama kehamilan tunggal menurut IMT sebelum hamil.
type KenaikanBBHamil struct {
	Kategori       string
	IMTMin, IMTMax int // persepuluhan
	Min, Maks      string
}

// Pilihan isian ANC tambahan.
var (
	OpsiGolDarah    = []string{"A", "B", "AB", "O"}
	OpsiRhesusANC   = []string{"Positif", "Negatif"}
	OpsiYaTidakANC  = []string{"Ya", "Tidak"}
	OpsiMTANC       = []string{"Ya", "Tidak", "Tidak berlaku"}
	OpsiTesANC      = []string{"Dilakukan", "Belum dilakukan", "Menolak"}
	OpsiProteinUrin = []string{"Negatif", "Positif", "Tidak diperiksa"}
	OpsiFisikIbu    = []string{"Normal", "Tidak normal", "Tidak diperiksa"}
	// FisikIbuANC adalah pemeriksaan fisik ibu pada playbook ANC.
	FisikIbuANC = []struct{ Kode, Nama string }{
		{"konjungtiva", "Konjungtiva"}, {"sklera", "Sklera"}, {"leher", "Leher"}, {"gigi_mulut", "Gigi dan mulut"}, {"tht", "THT"},
		{"jantung", "Dada (jantung)"}, {"paru", "Dada (paru)"}, {"perut", "Perut"}, {"tungkai", "Tungkai"},
	}
)

// KodeANCTambahan mengembalikan isian ANC tambahan (ditambahkan pada daftar putih bagian Kunjungan Sehat).
func KodeANCTambahan() []string {
	out := []string{"anc_gravida", "anc_partus", "anc_abortus", "anc_hpht", "anc_bb_pra", "anc_goldar", "anc_rhesus", "anc_mt_diberi", "anc_mt_jenis",
		"anc_buku_kia", "anc_janin", "anc_tbj", "anc_t_muda", "anc_t_rapat", "anc_t_tua", "anc_t_sering", "anc_hb", "anc_ppia_hiv", "anc_ppia_sifilis",
		"anc_ppia_hepb", "anc_gds", "anc_protein_urin", "anc_disabilitas", "anc_kelas_ibu", "anc_usg", "anc_pap", "anc_letak_janin"}
	for _, f := range FisikIbuANC {
		out = append(out, "anc_f_"+f.Kode)
	}
	return out
}

func loadKenaikanBB(fsys fs.FS) ([]KenaikanBBHamil, error) {
	rows, err := readCSV(fsys, "data/klinis/kenaikan-bb-hamil.csv")
	if err != nil {
		return nil, err
	}
	var out []KenaikanBBHamil
	for _, r := range rows {
		a, e1 := strconv.Atoi(r["imt_min"])
		b, e2 := strconv.Atoi(r["imt_max"])
		if e1 != nil || e2 != nil || b < a || r["kategori"] == "" || r["kenaikan_min_kg"] == "" || r["kenaikan_maks_kg"] == "" ||
			(len(out) > 0 && a != out[len(out)-1].IMTMax+1) {
			return nil, fmt.Errorf("kenaikan-bb-hamil.csv: baris %q tidak valid atau rentang tidak bersambung", r["kategori"])
		}
		out = append(out, KenaikanBBHamil{Kategori: r["kategori"], IMTMin: a, IMTMax: b, Min: strings.ReplaceAll(r["kenaikan_min_kg"], ".", ","), Maks: strings.ReplaceAll(r["kenaikan_maks_kg"], ".", ",")})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("kenaikan-bb-hamil.csv kosong")
	}
	return out, nil
}

// InfoANC memuat angka turunan dari isian kehamilan.
type InfoANC struct {
	HPL         string // hari perkiraan lahir (DD/MM/YYYY), dari HPHT
	IMTPra      string // IMT sebelum hamil
	Kategori    string // kategori IMT sebelum hamil
	TargetKg    string // rentang kenaikan berat badan total, kg
	UsiaHPHTMgg string // usia kehamilan menurut HPHT (minggu), pembanding usia kehamilan yang dicatat
}

// HitungHPL menghitung hari perkiraan lahir: HPHT ditambah 280 hari (rumus Naegele: 40 minggu). Format masukan YYYY-MM-DD.
func HitungHPL(hpht string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(hpht))
	if err != nil {
		return time.Time{}, false
	}
	return t.AddDate(0, 0, 280), true
}

// InfoANCDari menghitung HPL, IMT sebelum hamil, dan target kenaikan berat badan. hari dipakai untuk usia menurut HPHT.
func (c *Catalog) InfoANCDari(f map[string]string, hari time.Time) InfoANC {
	var x InfoANC
	if t, ok := HitungHPL(f["anc_hpht"]); ok {
		x.HPL = t.Format("02/01/2006")
		h := time.Date(hari.Year(), hari.Month(), hari.Day(), 0, 0, 0, 0, time.UTC)
		if mulai, _ := time.Parse("2006-01-02", f["anc_hpht"]); !mulai.After(h) {
			x.UsiaHPHTMgg = strconv.Itoa(int(h.Sub(mulai).Hours() / 24 / 7))
		}
	}
	bb, ok1 := Persepuluhan(f["anc_bb_pra"])
	tb, ok2 := Persepuluhan(f["tb"])
	if ok1 && ok2 && tb > 300 {
		imt := imtPersepuluhan(bb, tb)
		x.IMTPra = teksPersepuluhan(imt)
		for _, k := range c.KenaikanBB {
			if imt >= k.IMTMin && imt <= k.IMTMax {
				x.Kategori, x.TargetKg = k.Kategori, k.Min+" - "+k.Maks
				break
			}
		}
	}
	return x
}

// validasiANCTambahan memeriksa penulisan isian ANC tambahan (galat per isian).
func validasiANCTambahan(f map[string]string, hari time.Time) map[string]string {
	out := map[string]string{}
	for _, x := range []struct {
		k      string
		lo, hi int
		pesan  string
	}{{"anc_gravida", 1, 20, "Gravida 1–20."}, {"anc_partus", 0, 20, "Partus 0–20."}, {"anc_abortus", 0, 20, "Abortus 0–20."},
		{"anc_janin", 1, 5, "Jumlah janin 1–5."}, {"anc_tbj", 100, 6000, "Taksiran berat janin 100–6000 gram."}} {
		if v := strings.TrimSpace(f[x.k]); v != "" && !angkaAntara(v, x.lo, x.hi) {
			out[x.k] = x.pesan
		}
	}
	if v := strings.TrimSpace(f["anc_hpht"]); v != "" {
		t, err := time.Parse("2006-01-02", v)
		switch {
		case err != nil:
			out["anc_hpht"] = "Tanggal HPHT tidak valid."
		case t.After(time.Date(hari.Year(), hari.Month(), hari.Day(), 0, 0, 0, 0, time.UTC)):
			out["anc_hpht"] = "HPHT tidak boleh di masa depan."
		case hari.Sub(t) > 320*24*time.Hour:
			out["anc_hpht"] = "HPHT lebih dari 45 minggu yang lalu; periksa tanggalnya."
		}
	}
	if v := strings.TrimSpace(f["anc_bb_pra"]); v != "" {
		if n, ok := Persepuluhan(v); !ok || n < 200 || n > 2500 {
			out["anc_bb_pra"] = "Berat badan sebelum hamil 20–250 kg (satu angka di belakang koma)."
		}
	}
	if v := strings.TrimSpace(f["anc_hb"]); v != "" {
		if n, ok := Persepuluhan(v); !ok || n < 20 || n > 250 {
			out["anc_hb"] = "Hemoglobin 2–25 g/dL (satu angka di belakang koma)."
		}
	}
	if v := strings.TrimSpace(f["anc_gds"]); v != "" && !angkaAntara(v, 20, 800) {
		out["anc_gds"] = "Gula darah sewaktu 20–800 mg/dL."
	}
	g, e1 := strconv.Atoi(strings.TrimSpace(f["anc_gravida"]))
	p, e2 := strconv.Atoi(strings.TrimSpace(f["anc_partus"]))
	a, e3 := strconv.Atoi(strings.TrimSpace(f["anc_abortus"]))
	if e1 == nil && e2 == nil && e3 == nil && p+a >= g {
		out["anc_partus"] = "Partus ditambah abortus harus lebih kecil dari gravida (kehamilan sekarang dihitung)."
	}
	return out
}

// ancOpsi memuat daftar pilihan isian ANC tambahan untuk templat.
type ancOpsi struct {
	GolDarah, Rhesus, YaTidak, MT, Tes, ProteinUrin, FisikIbu []string
	PAP, LetakJanin                                           []string // dari pemetaan kode ANC (Lampiran ANC Tabel 3)
	Fisik                                                     []struct{ Kode, Nama string }
}

func (c *Catalog) opsiANC() ancOpsi {
	return ancOpsi{PAP: c.OpsiANCKode("anc_pap"), LetakJanin: c.OpsiANCKode("anc_letak_janin"), GolDarah: OpsiGolDarah, Rhesus: OpsiRhesusANC, YaTidak: OpsiYaTidakANC, MT: OpsiMTANC, Tes: OpsiTesANC,
		ProteinUrin: OpsiProteinUrin, FisikIbu: OpsiFisikIbu, Fisik: FisikIbuANC}
}
