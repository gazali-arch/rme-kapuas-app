package dokumen

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kop"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/typst"
)

// typstDaftar adalah program "typst" tiruan: PDF palsu berisi data.json, lalu daftar berkas di direktori kerja.
func typstDaftar(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "typst")
	skrip := "#!/bin/sh\nfor a in \"$@\"; do o=\"$a\"; done\n{ printf '%%PDF-palsu\\n'; cat data.json; printf '\\n'; ls; } > \"$o\"\n"
	if err := os.WriteFile(bin, []byte(skrip), 0o700); err != nil { // #nosec G306 -- skrip uji sementara
		t.Fatal(err)
	}
	return bin
}

// hasilCetak memisahkan keluaran program tiruan menjadi data JSON dan daftar berkas kerja.
func hasilCetak(t *testing.T, pdf string) (map[string]json.RawMessage, []string) {
	t.Helper()
	baris := strings.Split(pdf, "\n")
	if len(baris) < 3 {
		t.Fatalf("keluaran tak terduga: %q", pdf)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(baris[1]), &data); err != nil {
		t.Fatalf("data.json tak terbaca: %v: %q", err, baris[1])
	}
	return data, baris[2:]
}

func handlerKop(t *testing.T, ks *kop.Store) *Handler {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket: %v", err)
	}
	return &Handler{Mesin: typst.Baru(rmekapuas.Assets, typstDaftar(t), 1), Pem: &Pemeriksa{Lk: lk, Now: lk.Now}, Kop: ks}
}

func cetakUji(t *testing.T, h *Handler, unit, templat string, data any) (map[string]json.RawMessage, []string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/rme/uji", nil)
	r.AddCookie(&http.Cookie{Name: auth.CookieUnit, Value: unit})
	w := httptest.NewRecorder()
	h.kirimPDF(w, r, "/kembali", templat, "x.pdf", "https://contoh.id/public/verify-qr/AAAA", data, "PRINT_CERT uji", "V-1")
	if w.Code != http.StatusOK {
		t.Fatalf("%s: kode %d, Location %q", templat, w.Code, w.Header().Get("Location"))
	}
	return hasilCetak(t, w.Body.String())
}

// suratBerKop adalah data surat Puskesmas non-rujukan menurut nama template.
func suratBerKop() map[string]any {
	return map[string]any{
		"keterangan_sehat": &DataKeteranganSehat{}, "keterangan_lahir": &DataKeteranganLahir{}, "hasil_lab": &DataHasilLab{},
		"resume_medis": &DataResumeMedis{}, "surat_sakit": &DataSuratSakit{}, "kuitansi": &DataKuitansi{},
	}
}

// Data konteks setiap surat Puskesmas non-rujukan memuat kop yang dipilih unit sesi, termasuk logo sebagai lampiran;
// unit lain dan unit tanpa konfigurasi memakai kop bawaan.
func TestKopMasukDataSetiapSurat(t *testing.T) {
	ks := kop.NewStore(rmekapuas.Assets, nil)
	in := kop.Isian{Model: kop.ModelDuaLogo, Pemerintah: "PEMERINTAH KABUPATEN KAPUAS", Dinas: "DINAS KESEHATAN", Nama: "UPT Puskesmas Palingkau",
		Alamat: "Jl. Pemuda Km. 24", Telepon: "0513-123", Email: "pkm@kapuaskab.go.id", TampilKode: true,
		LogoKiri: kop.LogoKabupaten, LogoKanan: kop.LogoPuskesmas}
	if _, err := ks.Simpan(context.Background(), "pkm-palingkau", in, nil, false, "Admin"); err != nil {
		t.Fatalf("simpan kop: %v", err)
	}
	h := handlerKop(t, ks)
	for templat, data := range suratBerKop() {
		mentah, berkas := cetakUji(t, h, "pkm-palingkau", templat, data)
		var k kop.Data
		if err := json.Unmarshal(mentah["kop"], &k); err != nil {
			t.Fatalf("%s: kop tak terbaca: %v (%s)", templat, err, mentah["kop"])
		}
		if k.Model != kop.ModelDuaLogo || k.Nama != "UPT Puskesmas Palingkau" || k.Dinas != "DINAS KESEHATAN" || k.Telepon != "0513-123" ||
			k.Email != "pkm@kapuaskab.go.id" || k.Situs != "" || k.Kode != "1000105173" || k.LogoKiri != "kop-kiri.png" || k.LogoKanan != "kop-kanan.svg" {
			t.Errorf("%s: kop = %+v", templat, k)
		}
		ada := strings.Join(berkas, " ")
		for _, w := range []string{"kop-kiri.png", "kop-kanan.svg", "qr.svg", "kop.typ", "main.typ"} {
			if !strings.Contains(ada, w) {
				t.Errorf("%s: berkas kerja tanpa %s: %v", templat, w, berkas)
			}
		}
		// Teks kop dikirim sebagai data, tidak pernah tertanam di sumber template.
		if _, ada := mentah["unit"]; !ada {
			t.Errorf("%s: data.unit hilang", templat)
		}
	}
	// Unit tanpa konfigurasi: bawaan Model Sederhana dari profil unit, tanpa lampiran logo.
	for templat, data := range suratBerKop() {
		mentah, berkas := cetakUji(t, h, "pkm-dadahup", templat, data)
		var k kop.Data
		_ = json.Unmarshal(mentah["kop"], &k)
		u := h.Pem.Lk.UnitByID("pkm-dadahup")
		if k != kop.DataBawaan(u) || k.Model != kop.ModelSederhana || k.Nama != u.Nama || k.LogoKiri != "" {
			t.Errorf("%s: kop bawaan = %+v", templat, k)
		}
		if strings.Contains(strings.Join(berkas, " "), "kop-") {
			t.Errorf("%s: unit bawaan membawa logo: %v", templat, berkas)
		}
	}
	// Store nil (staging tanpa pengaturan): tetap bawaan.
	h.Kop = nil
	mentah, _ := cetakUji(t, h, "pkm-palingkau", "kuitansi", &DataKuitansi{})
	if !strings.Contains(string(mentah["kop"]), `"model":"sederhana"`) {
		t.Errorf("tanpa Store: %s", mentah["kop"])
	}
}

// Setiap model mengirim hanya yang dipakainya: logo, baris pemerintah/dinas, dan kode menurut pilihan.
func TestKopModelDanOpsi(t *testing.T) {
	ks := kop.NewStore(rmekapuas.Assets, nil)
	h := handlerKop(t, ks)
	dasar := kop.Isian{Pemerintah: "PEMERINTAH KABUPATEN KAPUAS", Dinas: "DINAS KESEHATAN", Nama: "UPT Puskesmas Palingkau", Alamat: "Jl. A",
		TampilKode: false, LogoKiri: kop.LogoKabupaten, LogoKanan: kop.LogoPuskesmas}
	kasus := []struct {
		model              string
		pemerintah         bool
		kiri, kanan, lampi string
	}{
		{kop.ModelPemerintah, true, "kop-kiri.png", "kop-kanan.svg", "kop-kanan.svg kop-kiri.png"},
		{kop.ModelPuskesmas, false, "kop-kiri.png", "", "kop-kiri.png"},
		{kop.ModelSederhana, false, "", "", ""},
		{kop.ModelDuaLogo, true, "kop-kiri.png", "kop-kanan.svg", "kop-kanan.svg kop-kiri.png"},
	}
	for _, c := range kasus {
		in := dasar
		in.Model = c.model
		if _, err := ks.Simpan(context.Background(), "pkm-palingkau", in, nil, false, "Admin"); err != nil {
			t.Fatal(err)
		}
		mentah, berkas := cetakUji(t, h, "pkm-palingkau", "surat_sakit", &DataSuratSakit{})
		var k kop.Data
		_ = json.Unmarshal(mentah["kop"], &k)
		if k.Model != c.model || (k.Pemerintah != "") != c.pemerintah || k.LogoKiri != c.kiri || k.LogoKanan != c.kanan || k.Kode != "" {
			t.Errorf("model %s: %+v", c.model, k)
		}
		var logo []string
		for _, b := range berkas {
			if strings.HasPrefix(b, "kop-") && !strings.HasSuffix(b, ".typ") {
				logo = append(logo, b)
			}
		}
		if got := strings.Join(logo, " "); got != c.lampi {
			t.Errorf("model %s: lampiran logo %q, want %q", c.model, got, c.lampi)
		}
	}
}

// Surat Rujukan tidak berubah: tanpa kunci "kop" di data, tanpa logo kop, templatnya tidak mengimpor kop. SBBK sama.
func TestSuratRujukanDanSBBKTanpaKop(t *testing.T) {
	ks := kop.NewStore(rmekapuas.Assets, nil)
	in := kop.Isian{Model: kop.ModelPemerintah, Nama: "UPT Puskesmas Palingkau", LogoKiri: kop.LogoKabupaten, LogoKanan: kop.LogoPuskesmas}
	_, _ = ks.Simpan(context.Background(), "pkm-palingkau", in, nil, false, "Admin")
	h := handlerKop(t, ks)
	b, e, now := kunjunganSelesai()
	e.Fields["rtl"] = "Rujuk ke FKRTL"
	d := DataRujukan(unitUji, b, e, now)
	mentah, berkas := cetakUji(t, h, "pkm-palingkau", "surat_rujukan", &d)
	if _, ada := mentah["kop"]; ada {
		t.Errorf("data surat rujukan memuat kop: %s", mentah["kop"])
	}
	if strings.Contains(strings.Join(berkas, " "), "kop-") {
		t.Errorf("surat rujukan membawa logo kop: %v", berkas)
	}
	for _, f := range []string{"surat_rujukan", "sbbk"} {
		src, err := fs.ReadFile(rmekapuas.Assets, "templates/typst/"+f+".typ")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "kop") {
			t.Errorf("template %s tidak boleh memakai kop surat yang dapat diatur", f)
		}
	}
	for _, f := range []string{"keterangan_sehat", "keterangan_lahir", "hasil_lab", "resume_medis", "surat_sakit", "kuitansi"} {
		src, err := fs.ReadFile(rmekapuas.Assets, "templates/typst/"+f+".typ")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), `#import "kop.typ": kop`) || !strings.Contains(string(src), "#kop(d.kop") || strings.Contains(string(src), "#upper(d.unit.nama)") {
			t.Errorf("template %s belum memakai kop bersama", f)
		}
	}
}

// Teks kop dikirim sebagai string JSON biasa (bukan markup): karakter markup Typst tidak mengubah apa pun di data.
func TestKopTeksBukanMarkup(t *testing.T) {
	ks := kop.NewStore(rmekapuas.Assets, nil)
	nama := `UPT #panic("x") $ *tebal* _[uji]_ "kutip" \`
	in := kop.Isian{Model: kop.ModelSederhana, Nama: nama, Alamat: "Jl. #image(\"/etc/passwd\")", TampilKode: true, LogoKiri: kop.LogoTanpa, LogoKanan: kop.LogoTanpa}
	if _, g := kop.Periksa(in, false); len(g) != 0 {
		t.Fatalf("isian uji ditolak: %v", g)
	}
	_, _ = ks.Simpan(context.Background(), "pkm-palingkau", in, nil, false, "Admin")
	mentah, _ := cetakUji(t, handlerKop(t, ks), "pkm-palingkau", "kuitansi", &DataKuitansi{})
	var k kop.Data
	_ = json.Unmarshal(mentah["kop"], &k)
	if k.Nama != nama || k.Alamat != in.Alamat {
		t.Errorf("teks berubah di jalan: %+v", k)
	}
}

// Kompilasi nyata (bila Typst ada): tiap model pada tiap template yang dapat dibangun dari data uji. KOP_PDF_DIR
// menyimpan hasilnya untuk diperiksa mata.
func TestKopKompilasiTypst(t *testing.T) {
	m := typst.Baru(rmekapuas.Assets, "", 2)
	if !m.Tersedia() {
		t.Skip("Typst belum terpasang; templat kop belum dirender")
	}
	b, e, now := kunjunganSelesai()
	b.K.Bayar = loket.Pembayaran{Status: "LUNAS", NoKuitansi: "KW/P6203/2026/0007", Total: 17500, Metode: "Tunai", Dibayar: now,
		Items: []loket.Item{{Uraian: "Karcis", Qty: 1, Jumlah: 5000}, {Uraian: "Injeksi", Qty: 2, Jumlah: 12500}}}
	ks := kop.NewStore(rmekapuas.Assets, nil)
	unit := loket.Unit{ID: "pkm-palingkau", Nama: "Puskesmas Palingkau", Kode: "1000105173", Alamat: "Jl. Pemuda Km. 24 Rt. 12, Kel. Palingkau Baru, Kec. Kapuas Murung, Kabupaten Kapuas, Kalimantan Tengah"}
	sk := SuratSakit{Nomor: "SKI/1000105173/0001/2026", Unit: unit.ID, Tahun: 2026, Urut: 1, VID: "V-0010", Kunjungan: now, PasienID: b.P.ID,
		LamaHari: 3, Mulai: now, DokterNama: "dr. Contoh A", DokterPeran: "dokter", Terbit: now, Sidik: "abc"}
	for _, model := range []string{kop.ModelPemerintah, kop.ModelPuskesmas, kop.ModelSederhana, kop.ModelDuaLogo} {
		in := kop.Isian{Model: model, Pemerintah: kop.BawaanPemerintah, Dinas: kop.BawaanDinas, Nama: "UPT Puskesmas Palingkau", Alamat: unit.Alamat,
			Telepon: "(0513) 123-456", Email: "pkm.palingkau@kapuaskab.go.id", Situs: "puskesmas.kapuaskab.go.id", TampilKode: true,
			LogoKiri: kop.LogoKabupaten, LogoKanan: kop.LogoPuskesmas}
		if _, err := ks.Simpan(context.Background(), unit.ID, in, nil, false, "Admin"); err != nil {
			t.Fatal(err)
		}
		k, logo := ks.Susun(unit)
		lamp := map[string][]byte{"qr.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`)}
		maps.Copy(lamp, logo)
		r, sakit, kw, sks := DataResume(unit, b, e, nil, now), DataSakit(unit, b, e, sk, now), DataKuitansiDari(unit, b, now), DataSKS(unit, b, e, now)
		r.Kop, sakit.Kop, kw.Kop, sks.Kop = k, k, k, k
		for templat, data := range map[string]any{"resume_medis": r, "surat_sakit": sakit, "kuitansi": kw, "keterangan_sehat": sks} {
			pdf, err := m.Cetak(context.Background(), templat, data, lamp)
			if err != nil {
				t.Fatalf("%s model %s: %v", templat, model, err)
			}
			if dir := os.Getenv("KOP_PDF_DIR"); dir != "" {
				_ = os.MkdirAll(dir, 0o750)
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-%s.pdf", templat, model)), pdf, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
