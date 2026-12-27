package spm

import (
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
)

func kunciUji(b byte) []byte {
	k := make([]byte, 32)
	for i := range k {
		k[i] = b + byte(i)
	}
	return k
}

type pencatatUji struct {
	aksi, target []string
	err          error
}

func (p *pencatatUji) Catat(a, t string) error {
	if p.err != nil {
		return p.err
	}
	p.aksi, p.target = append(p.aksi, a), append(p.target, t)
	return nil
}

func sumberUji() []BarisSumber {
	return []BarisSumber{{PasienID: "P1", Nama: "Budi Santoso", NIK: "6203010101900004", Tanggal: time.Date(2026, 3, 5, 10, 0, 0, 0, time.UTC),
		Pemenuhan: Terpenuhi, Desa: "Kapuas Hilir", Kecamatan: "Selat", Jalan: "Jl. Rahasia 12 SOAP-RAHASIA", RT: "03", RW: "04", NoHP: "081234567890",
		Ekstra: map[string]string{"soap": "SOAP-RAHASIA", "resep": "RESEP-RAHASIA"}}}
}

func TestDaftarIndikatorSamaDenganTargetAwal(t *testing.T) {
	var dariKonfig []string
	for _, x := range konfigurasi.DaftarTargetAwal {
		if strings.HasPrefix(x.Kunci, "spm_") {
			dariKonfig = append(dariKonfig, x.Kunci)
		}
	}
	var lokal []string
	singkat := map[string]bool{}
	for _, i := range DaftarIndikator() {
		lokal = append(lokal, i.Kode)
		if singkat[i.Singkat] {
			t.Fatalf("singkatan ganda %s", i.Singkat)
		}
		singkat[i.Singkat] = true
	}
	if !reflect.DeepEqual(lokal, dariKonfig) || len(lokal) != 12 {
		t.Fatalf("daftar melenceng: %v vs %v", lokal, dariKonfig)
	}
	for _, k := range []string{"spm_odgj_berat", "spm_terduga_tb", "spm_risiko_hiv"} {
		i, _ := CariIndikator(k)
		if !i.Sensitif {
			t.Fatalf("%s harus sensitif", k)
		}
	}
	n := 0
	for _, i := range DaftarIndikator() {
		if i.Sensitif {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("sensitif = %d", n)
	}
}

func TestPseudonim(t *testing.T) {
	k := kunciUji(1)
	a, err := Pseudonim(k, "spm_risiko_hiv", "P1")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^SPM-HIV-v1-[0-9A-F]{12}$`).MatchString(a) {
		t.Fatalf("format: %s", a)
	}
	b, _ := Pseudonim(k, "spm_risiko_hiv", "P1")
	if a != b {
		t.Fatal("tidak deterministik")
	}
	if c, _ := Pseudonim(k, "spm_terduga_tb", "P1"); strings.SplitN(c, "-", 4)[3] == strings.SplitN(a, "-", 4)[3] {
		t.Fatal("indikator berbeda harus beda hasil")
	}
	if c, _ := Pseudonim(kunciUji(2), "spm_risiko_hiv", "P1"); c == a {
		t.Fatal("kunci berbeda harus beda hasil")
	}
	if c, _ := Pseudonim(k, "spm_risiko_hiv", "P2"); c == a {
		t.Fatal("pasien berbeda harus beda hasil")
	}
	for _, kd := range []string{"spm_odgj_berat", "spm_terduga_tb"} {
		p, _ := Pseudonim(k, kd, "P1")
		if !regexp.MustCompile(`^SPM-(ODGJ|TB)-v1-[0-9A-F]{12}$`).MatchString(p) {
			t.Fatal(p)
		}
	}
	for _, kk := range [][]byte{nil, {}, make([]byte, 31), bytes.Repeat([]byte{7}, 32)} {
		if _, err := Pseudonim(kk, "spm_risiko_hiv", "P1"); !errors.Is(err, ErrKunciLemah) {
			t.Fatalf("kunci lemah harus ditolak: %v", err)
		}
	}
	if _, err := Pseudonim(k, "spm_x", "P1"); err == nil {
		t.Fatal("indikator tak dikenal")
	}
	for _, id := range []string{"", " ", " P1", "P1 ", "P1\n"} {
		if _, err := Pseudonim(k, "spm_risiko_hiv", id); err == nil {
			t.Fatalf("id %q harus ditolak", id)
		}
	}
}

func TestSamarkan(t *testing.T) {
	cases := map[string]string{"Budi Santoso": "B*** S***", "": "", "   ": "", "Budi": "B***", "  budi   santoso  ": "b*** s***",
		"Ångström Łukasz": "Å*** Ł***", "李 小龙": "李*** 小***"}
	for in, want := range cases {
		if got := SamarkanNama(in); got != want {
			t.Errorf("SamarkanNama(%q)=%q want %q", in, got, want)
		}
	}
	nik := map[string]string{"6203010101900004": "620301********04", "": "", "123": strings.Repeat("*", 16),
		"62030101019000041": strings.Repeat("*", 16), "62030101019000A4": strings.Repeat("*", 16), "６２０３０１０１０１９００００４": strings.Repeat("*", 16)}
	for in, want := range nik {
		if got := SamarkanNIK(in); got != want {
			t.Errorf("SamarkanNIK(%q)=%q want %q", in, got, want)
		}
	}
	if a, err := AlamatTerbatas(" Desa A ", "Kec\u200bB\u2028"); err != nil || a.Desa != "Desa A" || a.Kecamatan != "KecB" {
		t.Fatalf("alamat: %+v %v", a, err)
	}
}

func TestBarisBuktiDaftarPutih(t *testing.T) {
	want := []string{"PseudonymID", "Indikator", "Tanggal", "Pemenuhan", "Desa", "Kecamatan", "Nama", "NIK"}
	rt := reflect.TypeOf(BarisBukti{})
	var got []string
	for i := 0; i < rt.NumField(); i++ {
		if rt.Field(i).Type.Kind() != reflect.String {
			t.Fatalf("field non-string %s", rt.Field(i).Name)
		}
		got = append(got, rt.Field(i).Name)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("field = %v", got)
	}
}

func TestSiapkanSensitif(t *testing.T) {
	for _, kd := range []string{"spm_odgj_berat", "spm_terduga_tb", "spm_risiko_hiv"} {
		if _, err := siapkan(kd, sumberUji(), kunciUji(1), ModeLengkap); err == nil {
			t.Fatalf("%s lengkap harus ditolak", kd)
		}
		b, err := siapkan(kd, sumberUji(), kunciUji(1), ModeTerbatas)
		if err != nil {
			t.Fatal(err)
		}
		if b[0].Nama != "B*** S***" || b[0].NIK != "620301********04" || b[0].Desa != "Kapuas Hilir" || b[0].Tanggal != "2026-03-05" {
			t.Fatalf("%+v", b[0])
		}
		p, _ := Pseudonim(kunciUji(1), kd, "P1")
		if b[0].PseudonymID != p {
			t.Fatal("pseudonim tidak konsisten")
		}
		j, _ := json.Marshal(b)
		var csvb bytes.Buffer
		if err := (&Hasil{baris: b}).TulisCSV(&csvb); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{string(j), csvb.String()} {
			for _, bad := range []string{"SOAP-RAHASIA", "RESEP-RAHASIA", "Rahasia", "081234567890", "Budi", "Santoso", "6203010101900004", "Jl."} {
				if strings.Contains(s, bad) {
					t.Fatalf("bocor %q di %s", bad, s)
				}
			}
		}
	}
}

func TestSiapkanNonSensitifDanValidasi(t *testing.T) {
	b, err := siapkan("spm_hipertensi", sumberUji(), kunciUji(1), ModeLengkap)
	if err != nil || b[0].Nama != "Budi Santoso" || b[0].NIK != "6203010101900004" {
		t.Fatalf("%v %+v", err, b)
	}
	b, _ = siapkan("spm_hipertensi", sumberUji(), kunciUji(1), ModeTerbatas)
	if b[0].Nama != "B*** S***" {
		t.Fatal("terbatas harus tersamar")
	}
	j, _ := json.Marshal(b)
	if strings.Contains(string(j), "RAHASIA") {
		t.Fatal("bocor")
	}
	if _, err := siapkan("spm_lain", sumberUji(), kunciUji(1), ModeTerbatas); err == nil {
		t.Fatal("indikator tak dikenal")
	}
	if _, err := siapkan("spm_hipertensi", sumberUji(), kunciUji(1), "x"); err == nil {
		t.Fatal("mode tak dikenal")
	}
	if _, err := siapkan("spm_hipertensi", sumberUji(), nil, ModeTerbatas); !errors.Is(err, ErrKunciLemah) {
		t.Fatal("kunci lemah")
	}
	s := sumberUji()
	s[0].Pemenuhan = "Ya"
	if _, err := siapkan("spm_hipertensi", s, kunciUji(1), ModeTerbatas); err == nil {
		t.Fatal("pemenuhan tidak valid")
	}
	s = sumberUji()
	s[0].Tanggal = time.Time{}
	if _, err := siapkan("spm_hipertensi", s, kunciUji(1), ModeTerbatas); err == nil {
		t.Fatal("tanggal kosong")
	}
	if b, err := siapkan("spm_hipertensi", nil, kunciUji(1), ModeTerbatas); err != nil || len(b) != 0 {
		t.Fatal("sumber kosong")
	}
}

func TestCSVAntiInjeksiRumus(t *testing.T) {
	for _, awal := range []string{"=", "+", "-", "@", "\t", "\r", "\n", " =", "\u00a0@"} {
		h := &Hasil{baris: []BarisBukti{{Desa: awal + "d", Nama: awal + "n", NIK: awal + "k"}}}
		var buf bytes.Buffer
		if err := h.TulisCSV(&buf); err != nil {
			t.Fatal(err)
		}
		recs, err := csv.NewReader(&buf).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		r := recs[1]
		for _, col := range []int{4, 6, 7} {
			if !strings.HasPrefix(r[col], "'"+awal) {
				t.Fatalf("awalan %q kolom %d tidak dinetralkan: %q", awal, col, r[col])
			}
		}
	}
}

type pencatatNilPtr struct{}

func (p *pencatatNilPtr) Catat(a, t string) error { return p.err() }
func (p *pencatatNilPtr) err() error              { _ = *p; return nil }

type pencatatPanik struct{}

func (pencatatPanik) Catat(a, t string) error { panic("boom") }

func TestEksporAudit(t *testing.T) {
	p := &pencatatUji{}
	h, err := Ekspor(p, "dinkes01", "pkm-01", "spm_risiko_hiv", sumberUji(), kunciUji(1), ModeTerbatas)
	if err != nil || h.Jumlah() != 1 || len(p.aksi) != 1 || p.aksi[0] != "EXPORT_SPM_EVIDENCE" {
		t.Fatalf("%v %v", err, p)
	}
	if p.target[0] != "indikator=spm_risiko_hiv;mode=terbatas;baris=1;fasilitas=pkm-01;pelaku=dinkes01" {
		t.Fatal(p.target[0])
	}
	for _, bad := range []string{h.baris[0].PseudonymID, h.baris[0].Nama, h.baris[0].NIK, "Budi"} {
		if strings.Contains(p.target[0], bad) {
			t.Fatal("target audit memuat data")
		}
	}
	var out bytes.Buffer
	if err := h.TulisCSV(&out); err != nil || !strings.Contains(out.String(), "B*** S***") {
		t.Fatalf("%v %s", err, out.String())
	}
	if j, err := json.Marshal(h); err != nil || strings.Contains(string(j), "Budi") || !strings.Contains(string(j), "pseudonym_id") {
		t.Fatalf("%v %s", err, j)
	}
	gagal := &pencatatUji{err: errors.New("db mati")}
	if h, err := Ekspor(gagal, "dinkes01", "pkm-01", "spm_risiko_hiv", sumberUji(), kunciUji(1), ModeTerbatas); err == nil || h != nil {
		t.Fatal("audit gagal harus tanpa data")
	}
	var nilPtr *pencatatNilPtr
	for name, pc := range map[string]Pencatat{"nil": nil, "typed-nil": nilPtr, "panik": pencatatPanik{}} {
		if h, err := Ekspor(pc, "x", "pkm-01", "spm_risiko_hiv", sumberUji(), kunciUji(1), ModeTerbatas); err == nil || h != nil {
			t.Fatalf("%s: harus galat tanpa panik", name)
		}
	}
	for _, c := range [][2]string{{"", "pkm"}, {"d;x", "pkm"}, {"d=x", "pkm"}, {"d\n", "pkm"}, {"d", ""}, {"d", "a;b"}, {"d", "a\rb"}} {
		if _, err := Ekspor(p, c[0], c[1], "spm_risiko_hiv", sumberUji(), kunciUji(1), ModeTerbatas); err == nil {
			t.Fatalf("pelaku/fasilitas %q harus ditolak", c)
		}
	}
	if err := Catat(p, "d", "pkm", "spm_risiko_hiv", "x", 1); err == nil {
		t.Fatal("mode tak valid")
	}
	if len(p.aksi) != 1 {
		t.Fatalf("hanya satu catatan sukses: %v", p.aksi)
	}
}

func TestEksporDitolakDicatat(t *testing.T) {
	cases := []struct {
		ind    string
		mode   Mode
		target string
	}{
		{"spm_risiko_hiv", ModeLengkap, "indikator=spm_risiko_hiv;mode=lengkap;baris=1;fasilitas=pkm-01;pelaku=d"},
		{"spm_tidak_ada;x", ModeTerbatas, "indikator=tak_dikenal;mode=terbatas;baris=1;fasilitas=pkm-01;pelaku=d"},
		{"spm_hipertensi", "x;y", "indikator=spm_hipertensi;mode=tidak_valid;baris=1;fasilitas=pkm-01;pelaku=d"},
	}
	for _, c := range cases {
		p := &pencatatUji{}
		h, err := Ekspor(p, "d", "pkm-01", c.ind, sumberUji(), kunciUji(1), c.mode)
		if err == nil || h != nil {
			t.Fatalf("%s harus ditolak", c.ind)
		}
		if len(p.aksi) != 1 || p.aksi[0] != "DENIED EXPORT_SPM_EVIDENCE" || p.target[0] != c.target {
			t.Fatalf("audit tolak: %v %v", p.aksi, p.target)
		}
	}
	// pencatatan penolakan gagal: galat penolakan tetap terlihat.
	gagal := &pencatatUji{err: errors.New("db mati")}
	_, err := Ekspor(gagal, "d", "pkm-01", "spm_risiko_hiv", sumberUji(), kunciUji(1), ModeLengkap)
	if err == nil || !strings.Contains(err.Error(), "sensitif") || !strings.Contains(err.Error(), "db mati") {
		t.Fatalf("galat penolakan tersembunyi: %v", err)
	}
	// data cacat bukan penolakan kebijakan: tidak ada catatan.
	p := &pencatatUji{}
	s := sumberUji()
	s[0].Desa = "Jl. Mawar"
	if _, err := Ekspor(p, "d", "pkm-01", "spm_hipertensi", s, kunciUji(1), ModeTerbatas); err == nil || len(p.aksi) != 0 {
		t.Fatalf("alamat rinci harus ditolak tanpa audit sukses: %v", err)
	}
	if strings.Contains(err0(Ekspor(p, "d", "pkm-01", "spm_hipertensi", s, kunciUji(1), ModeTerbatas)), "Mawar") {
		t.Fatal("galat memuat nilai mentah")
	}
}

func err0(_ *Hasil, err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestVektorPseudonimTetap(t *testing.T) {
	k, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	// Nilai dihitung sekali (HMAC-SHA256, python hmac) dan dikunci di sini.
	for ind, want := range map[string]string{"spm_risiko_hiv": "SPM-HIV-v1-8E2F2A506F8E", "spm_hipertensi": "SPM-HT-v1-E1FEB519D263"} {
		got, err := Pseudonim(k, ind, "PAS-0001")
		if err != nil || got != want {
			t.Fatalf("%s: %q want %q (%v)", ind, got, want, err)
		}
	}
}

func TestPesanPseudonimPemisah(t *testing.T) {
	if bytes.Equal(pesanPseudonim("AB", "C"), pesanPseudonim("A", "BC")) {
		t.Fatal("pemisah 0x00 hilang")
	}
	if !bytes.Equal(pesanPseudonim("AB", "C"), []byte{'A', 'B', 0, 'C'}) {
		t.Fatal("format pesan berubah")
	}
}

func TestTanggalWIB(t *testing.T) {
	s := sumberUji()
	s[0].Tanggal = time.Date(2026, 3, 5, 20, 0, 0, 0, time.UTC) // 03:00 WIB tanggal 6
	b, err := siapkan("spm_hipertensi", s, kunciUji(1), ModeTerbatas)
	if err != nil || b[0].Tanggal != "2026-03-06" {
		t.Fatalf("%v %+v", err, b)
	}
}

func TestAlamatTerbatasPola(t *testing.T) {
	for _, bad := range []string{"Jl. Mawar", "jalan Merdeka", "Desa RT 03", "RW04", "No. 5", "Gg Buntu", "081234567890", "0812-3456-7890", "123456", strings.Repeat("a", 101), "\xff"} {
		if a, err := AlamatTerbatas(bad, "Selat"); err == nil || a != (Alamat{}) {
			t.Errorf("desa %q harus ditolak", bad)
		}
		if _, err := AlamatTerbatas("Selat", bad); err == nil {
			t.Errorf("kecamatan %q harus ditolak", bad)
		}
	}
	for _, ok := range []string{"Kapuas Hilir", "Tumbang Nusa", "Pulau Petak", "12345", strings.Repeat("a", 100), ""} {
		if _, err := AlamatTerbatas(ok, ok); err != nil {
			t.Errorf("%q harus lolos: %v", ok, err)
		}
	}
	if _, err := AlamatTerbatas("Des\u202ea", "x"); err != nil {
		t.Fatal(err)
	}
}

func TestBarisSumberTidakTerserialisasi(t *testing.T) {
	j, _ := json.Marshal(sumberUji())
	for _, bad := range []string{"RAHASIA", "081234567890", "Budi", "6203010101900004", "P1", "Jl."} {
		if strings.Contains(string(j), bad) {
			t.Fatalf("bocor %q: %s", bad, j)
		}
	}
}

func TestMuatKunci(t *testing.T) {
	raw, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	hex64 := hex.EncodeToString(raw)
	env := func(v string) func(string) string { return func(string) string { return v } }
	k, err := MuatKunci(env(hex64), []string{"sesi-lain", ""})
	if err != nil || !bytes.Equal(k, raw) {
		t.Fatal(err)
	}
	if _, err := MuatKunci(env(""), []string{"x"}); !errors.Is(err, ErrKunciTakAda) {
		t.Fatal("kosong")
	}
	for _, lain := range [][]string{nil, {}, {""}, {" ", ""}} {
		if _, err := MuatKunci(env(hex64), lain); err == nil || !strings.Contains(err.Error(), "kunci aplikasi lain") {
			t.Fatalf("lain kosong harus galat: %v", err)
		}
	}
	for name, v := range map[string]string{"pendek": "abcd", "bukan hex": strings.Repeat("zz", 32), "seragam": strings.Repeat("00", 32)} {
		if _, err := MuatKunci(env(v), []string{"x"}); err == nil {
			t.Fatalf("%s harus ditolak", name)
		}
	}
	sama := map[string]string{
		"hex": hex64, "HEX": strings.ToUpper(hex64), "base64": base64.StdEncoding.EncodeToString(raw),
		"base64 tanpa padding": base64.RawStdEncoding.EncodeToString(raw), "base64url": base64.URLEncoding.EncodeToString(raw),
		"base64url tanpa padding": base64.RawURLEncoding.EncodeToString(raw), "teks mentah": string(raw),
	}
	for name, o := range sama {
		_, err := MuatKunci(env(hex64), []string{"lain", o})
		if err == nil {
			t.Fatalf("%s: sama dengan kunci lain harus ditolak", name)
		}
		if strings.Contains(err.Error(), hex64) {
			t.Fatal("galat memuat kunci")
		}
	}
	// kunci lain yang berbeda (base64 32 byte lain) lolos.
	if _, err := MuatKunci(env(hex64), []string{base64.StdEncoding.EncodeToString(kunciUji(9))}); err != nil {
		t.Fatal(err)
	}
}

// Hasil bernilai (bukan pointer) tetap diserialisasi sebagai larik, tidak diam-diam menjadi {}.
func TestHasilJSONNilai(t *testing.T) {
	b, err := json.Marshal(Hasil{})
	if err != nil || string(b) != "[]" {
		t.Fatalf("Hasil{} = %q, %v; want []", b, err)
	}
	b, err = json.Marshal(struct{ H Hasil }{Hasil{}})
	if err != nil || string(b) != `{"H":[]}` {
		t.Fatalf("Hasil di dalam struct = %q, %v", b, err)
	}
}
