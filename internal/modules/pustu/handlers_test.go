package pustu

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/posyandu"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

const (
	unitA  = "pkm-mantangai"
	desaA1 = "62.03.09.2005" // Pulau Kaladan (3 titik)
	titA1  = "upk-6203092005-03"
	posA1  = "pos-6203092005-01"
	desaA2 = "62.03.09.2006" // Mantangai Hilir (1 titik)
	titA2  = "upk-6203092006-01"
	posA2  = "pos-6203092006-01"

	unitB  = "pkm-lamunti"
	desaB1 = "62.03.09.2001" // Manusup (1 titik)
	titB1  = "upk-6203092001-01"
	posB1  = "pos-6203092001-01"
)

type bengkel struct {
	h   *Handler
	mux *http.ServeMux
	lk  *loket.Store
	rj  *rajal.Store
	fm  *apotek.Store
	rn  *ranap.Store
	pos *posyandu.Store
	now time.Time
}

func siapkan(t *testing.T, pasangOpsional bool) bengkel {
	t.Helper()
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC) // 09:00 WIB
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
	}
	lk.Now = func() time.Time { return now }
	lk.SetAudit(audit.NewMemori())

	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("rajal.LoadCatalog: %v", err)
	}
	rj := rajal.NewStore(lk, cat)

	funcs := publicportal.Funcs(rmekapuas.Assets)
	for _, f := range []map[string]any{loket.Funcs(), rajal.Funcs(), ranap.Funcs()} {
		for k, v := range f {
			funcs[k] = v
		}
	}
	funcs["persen"] = laporan.TeksPersen
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		t.Fatalf("web.NewRenderer: %v", err)
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	cfg.Version = "uji"

	h := New(cfg, rend, lk)
	var fm *apotek.Store
	var rn *ranap.Store
	var pos *posyandu.Store
	if pasangOpsional {
		fm = apotek.NewStore(rj)
		fm.Now = func() time.Time { return now }
		rm, err := ranap.MuatMaster(rmekapuas.Assets)
		if err != nil {
			t.Fatalf("ranap.MuatMaster: %v", err)
		}
		rn = ranap.NewStore(rj, rm)
		pm, err := posyandu.MuatMaster(rmekapuas.Assets, cat)
		if err != nil {
			t.Fatalf("posyandu.MuatMaster: %v", err)
		}
		pos = posyandu.NewStore(pm, func() time.Time { return now })
		pos.Audit = lk.Catat
		h.Rj, h.Farmasi, h.Inap, h.Posyandu = rj, fm, rn, pos
		h.Aset = rmekapuas.Assets
	}
	mux := http.NewServeMux()
	h.Routes(mux)
	return bengkel{h: h, mux: mux, lk: lk, rj: rj, fm: fm, rn: rn, pos: pos, now: now}
}

func sesi(id, nama, peran, unit, desa string) auth.Session {
	p := auth.Penugasan{Peran: peran, FacilityID: unit, Desa: desa}
	return auth.Session{UserID: id, Username: id, Nama: nama, Penugasan: []auth.Penugasan{p}, Aktif: p}
}

func sesiPustu(id, unit, desa string) auth.Session {
	return sesi(id, "Nakes "+id, "nakes_pustu", unit, desa)
}

func (b bengkel) do(t *testing.T, method, path string, body io.Reader, ct string, s auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, body)
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	r = r.WithContext(auth.WithSession(r.Context(), s))
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, r)
	return w
}

func (b bengkel) get(t *testing.T, path string, s auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	return b.do(t, http.MethodGet, path, nil, "", s)
}

func (b bengkel) postForm(t *testing.T, path string, form url.Values, s auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	return b.do(t, http.MethodPost, path, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", s)
}

func (b bengkel) daftar(t *testing.T, unit, desa, pasien, titik, penjamin, layanan string) loket.Kunjungan {
	t.Helper()
	pel := audit.Pelaku{UserID: "uji-daftar", Peran: "nakes_pustu", FacilityID: unit}
	k, err := b.lk.DaftarLayananJejaring(b.lk.UnitByID(unit), desa, pasien, titik, "Bd. Uji", penjamin, layanan, pel)
	if err != nil {
		t.Fatalf("daftar(%s,%s,%s,%s): %v", unit, desa, pasien, layanan, err)
	}
	return k
}

func (b bengkel) tambahWarga(t *testing.T, nama, desa, nik, bpjs, tglLahir string) loket.Pasien {
	t.Helper()
	tgl, err := time.Parse("2006-01-02", tglLahir)
	if err != nil {
		t.Fatalf("time.Parse(%s): %v", tglLahir, err)
	}
	pel := audit.Pelaku{UserID: "uji-warga", Peran: "nakes_pustu", FacilityID: unitA}
	p, err := b.lk.TambahPasien(loket.Pasien{
		Nama: nama, JK: "P", NIK: nik, TglLahir: tgl, TempatLahir: "Mantangai",
		Alamat: "RT 01", Desa: desa, NamaIbu: "Ibu " + nama, StatusBPJS: bpjs,
	}, pel)
	if err != nil {
		t.Fatalf("TambahPasien(%s): %v", nama, err)
	}
	return p
}

func (b bengkel) semuaJejak(unit string) string {
	var out []string
	for _, a := range b.lk.Jejak(unit, 500) {
		out = append(out, a.Aksi+" | "+a.Target)
	}
	return strings.Join(out, "\n")
}

func TestHelperPustu(t *testing.T) {
	b := siapkan(t, false)
	now := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC) // 16 Des 2026 03:00 WIB

	awal, akhir, pil := bulan("", now)
	if awal.Format("2006-01") != "2026-12" || akhir.Format("2006-01") != "2027-01" {
		t.Fatalf("bulan default = %s..%s, want 2026-12..2027-01", awal.Format("2006-01"), akhir.Format("2006-01"))
	}
	if len(pil) != 12 || pil[0].Nilai != "2026-12" || pil[11].Nilai != "2026-01" {
		t.Fatalf("pilihan bulan = %d (%v)", len(pil), pil)
	}
	awal, akhir, _ = bulan("2026-03", now)
	if awal.Format("2006-01") != "2026-03" || akhir.Format("2006-01") != "2026-04" {
		t.Errorf("bulan valid = %s..%s, want 2026-03..2026-04", awal.Format("2006-01"), akhir.Format("2006-01"))
	}
	for _, bad := range []string{"bukan-bulan", "2025-12", "2027-01"} {
		awal, _, _ = bulan(bad, now)
		if awal.Format("2006-01") != "2026-12" {
			t.Errorf("bulan(%q) = %s, want fallback 2026-12", bad, awal.Format("2006-01"))
		}
	}
	if got := labelBulan(time.Date(2026, 1, 1, 0, 0, 0, 0, loket.WIB)); got != "Januari 2026" {
		t.Errorf("labelBulan = %q", got)
	}
	if got := jenisAtauSakit(""); got != "Sakit" {
		t.Errorf("jenisAtauSakit(\"\") = %q", got)
	}
	if got := jenisAtauSakit("Sehat"); got != "Sehat" {
		t.Errorf("jenisAtauSakit(\"Sehat\") = %q", got)
	}
	if got := b.h.namaTitik(titA1); !strings.Contains(got, "Pulau Kaladan") {
		t.Errorf("namaTitik dikenal = %q", got)
	}
	if got := b.h.namaTitik("titik-tidak-ada"); got != "Pustu" {
		t.Errorf("namaTitik tidak dikenal = %q, want Pustu", got)
	}
	uA := b.lk.UnitByID(unitA)
	for _, d := range b.h.desaUnit(uA) {
		if d.Puskesmas != uA.Nama {
			t.Errorf("desaUnit mengembalikan desa luar unit: %+v", d)
		}
	}
	if len(b.h.desaUnit(uA)) == 0 {
		t.Fatal("desaUnit Mantangai kosong")
	}
}

func TestBerandaStatusDesaDanTampilan(t *testing.T) {
	b := siapkan(t, true)
	// Tambahkan desa sementara tanpa titik layanan khusus di instance uji ini.
	b.lk.Desa = append(b.lk.Desa, loket.DesaOpsi{Kode: "62.03.09.2999", Nama: "Desa Kosong Uji", Puskesmas: b.lk.UnitByID(unitA).Nama})

	for _, c := range []struct {
		nama string
		s    auth.Session
		want string
	}{
		{"tanpa desa", sesiPustu("u0", unitA, ""), "belum ditugaskan ke desa"},
		{"desa luar unit", sesiPustu("u1", "pkm-palingkau", desaA1), "bukan wilayah kerja"},
		{"desa tanpa titik", sesiPustu("u2", unitA, "62.03.09.2999"), "belum punya titik layanan"},
	} {
		w := b.get(t, "/rme/pustu", c.s)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s: status=%d, harus memuat %q", c.nama, w.Code, c.want)
		}
	}

	sA := sesiPustu("puA", unitA, desaA1)
	for ok, want := range map[string]string{
		"daftar": "Pasien didaftarkan",
		"bayar":  "Retribusi diterima",
		"setor":  "Setoran dicatat",
		"terima": "Kiriman obat diterima",
		"obat":   "Obat diserahkan",
	} {
		w := b.get(t, "/rme/pustu?ok="+ok, sA)
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), want) {
			t.Errorf("ok=%s: status=%d cc=%q body tidak memuat %q", ok, w.Code, w.Header().Get("Cache-Control"), want)
		}
	}
	if w := b.get(t, "/rme/pustu?galat=Uji+galat+pendek", sA); !strings.Contains(w.Body.String(), "Uji galat pendek") {
		t.Error("galat pendek harus tampil")
	}
	panjang := strings.Repeat("x", 200)
	if w := b.get(t, "/rme/pustu?galat="+panjang, sA); strings.Contains(w.Body.String(), panjang) {
		t.Error("galat >= 200 karakter harus diabaikan")
	}
	if w := b.get(t, "/rme/pustu?q=RM-100002", sA); !strings.Contains(w.Body.String(), "Budi Santoso Dummy") {
		t.Error("pencarian ?q= gagal")
	}
	wargaCari := b.tambahWarga(t, "Sari Cari Dummy", "Pulau Kaladan", "9999000000000077", "AKTIF", "1992-03-04")
	if w := b.get(t, "/rme/pustu?nama=Sari+Cari+Dummy&tgl=1992-03-04", sA); !strings.Contains(w.Body.String(), wargaCari.Nama) {
		t.Error("pencarian ?nama= & ?tgl= gagal")
	}
	if w := b.get(t, "/rme/pustu?nama=Sari", sA); !strings.Contains(w.Body.String(), "wajib mengisi") {
		t.Error("pencarian ?nama= tanpa ?tgl= harus meminta tanggal lahir")
	}

	// Status ObatKun ("serahkan" -> "diserahkan") dan Bersalin di beranda.
	kObat := b.daftar(t, unitA, desaA1, "P-0002", titA1, "UMUM", loket.LayananPengobatan)
	kKia := b.daftar(t, unitA, desaA1, "P-0001", titA1, "BPJS", loket.LayananKIAKB)
	pelA := sA.Pelaku(unitA)
	if err := b.lk.UbahStatus(kObat.ID, "DIPERIKSA", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.TambahDx(kObat.ID, "J06.9", "", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.TambahResep(kObat.ID, "92001267", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.UbahResep(kObat.ID, 0, "3 x 1", "sesudah makan", 1, pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.Selesai(kObat.ID, []string{"tetap"}, pelA); err != nil {
		t.Fatal(err)
	}
	if _, err := b.rn.MasukPustu(context.Background(), b.lk.UnitByID(unitA), kKia.ID, sA.Nama, pelA); err != nil {
		t.Fatal(err)
	}
	if w := b.get(t, "/rme/pustu", sA); !strings.Contains(w.Body.String(), "/rme/pustu/obat/"+kObat.ID) || !strings.Contains(w.Body.String(), "/rme/ranap/R-") {
		t.Error("beranda harus menampilkan tautan serahkan obat dan catatan persalinan")
	}
	var batchID int64
	for _, x := range b.fm.Stok(unitA) {
		if x.KFA == "92001267" && x.Jumlah >= 5 && !x.Kedaluwarsa(b.now) {
			batchID = x.ID
			break
		}
	}
	if batchID == 0 {
		t.Fatal("batch contoh Paracetamol aktif tidak ditemukan")
	}
	dist, err := b.fm.Kirim(context.Background(), unitA, desaA1, map[int64]int{batchID: 5}, "Apt. Uji", pelA)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.fm.TerimaKiriman(context.Background(), unitA, desaA1, dist.ID, sA.Nama, pelA); err != nil {
		t.Fatal(err)
	}
	if _, err := b.fm.Serahkan(context.Background(), apotek.Permintaan{
		Lokasi: apotek.LokasiDesa(desaA1), Jejaring: true, Unit: unitA, VID: kObat.ID, VisitedAt: kObat.Daftar,
		Resep: b.rj.Get(kObat.ID).Resep, Penerima: "Pasien", Catatan: "Pustu", OlehID: sA.UserID, Nama: sA.Nama, Peran: sA.Aktif.Peran,
	}, pelA); err != nil {
		t.Fatal(err)
	}
	if w := b.get(t, "/rme/pustu", sA); !strings.Contains(w.Body.String(), "Obat diserahkan") {
		t.Error("status obat diserahkan harus tampil di beranda")
	}
}

func TestDaftarKunjunganDanValidasi(t *testing.T) {
	b := siapkan(t, true)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	sA2 := sesiPustu("puA2", unitA, desaA2) // 1 titik layanan: auto-pilih titik

	// Jalur tanpa desa -> redirect polos.
	w := b.postForm(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0002"}}, sesiPustu("u0", unitA, ""))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu" {
		t.Fatalf("daftar tanpa desa = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Body > 4 KiB -> redirect polos.
	w = b.do(t, http.MethodPost, "/rme/pustu/daftar", strings.NewReader("pasien="+strings.Repeat("a", 5000)), "application/x-www-form-urlencoded", sA1)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu" {
		t.Fatalf("body besar = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Auto-pilih titik tunggal di Desa A2.
	w = b.postForm(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0004"}, "penjamin": {"UMUM"}, "layanan": {"pengobatan"}}, sA2)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu?ok=daftar" {
		t.Fatalf("auto-pilih titik tunggal = %d %q", w.Code, w.Header().Get("Location"))
	}
	if got := b.lk.JejaringHariIni(b.lk.UnitByID(unitA), desaA2); len(got) != 1 || got[0].K.TitikLayanan != titA2 {
		t.Fatalf("titik tunggal tidak terpilih: %+v", got)
	}
	// Jalur lama dengan jenis kosong dianggap Sakit.
	w = b.postForm(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0002"}, "titik": {titA1}, "penjamin": {"UMUM"}}, sA1)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu?ok=daftar" {
		t.Fatalf("daftar jenis kosong = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Jalur lama jenis Sehat & CKG.
	for _, j := range []string{"Sehat", "CKG"} {
		w = b.postForm(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0001"}, "titik": {titA1}, "penjamin": {"BPJS"}, "jenis": {j}}, sA1)
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu?ok=daftar" {
			t.Errorf("daftar jenis %s = %d %q", j, w.Code, w.Header().Get("Location"))
		}
	}

	// Kasus galat validasi.
	for _, c := range []struct {
		nama string
		form url.Values
		want string
	}{
		{"pasien tidak ada", url.Values{"pasien": {"P-9999"}, "titik": {titA1}, "penjamin": {"UMUM"}, "layanan": {"pengobatan"}}, "tidak+ditemukan"},
		{"titik tidak dikenal", url.Values{"pasien": {"P-0001"}, "titik": {"upk-tidak-ada"}, "penjamin": {"UMUM"}, "layanan": {"pengobatan"}}, "tidak+dikenal"},
		{"titik desa lain", url.Values{"pasien": {"P-0001"}, "titik": {titA2}, "penjamin": {"UMUM"}, "layanan": {"pengobatan"}}, "bukan+di+desa"},
		{"penjamin tak sah", url.Values{"pasien": {"P-0001"}, "titik": {titA1}, "penjamin": {"ASURANSI"}, "layanan": {"pengobatan"}}, "Penjamin"},
		{"BPJS tidak aktif", url.Values{"pasien": {"P-0003"}, "titik": {titA1}, "penjamin": {"BPJS"}, "layanan": {"pengobatan"}}, "BPJS"},
		{"jenis tak sah", url.Values{"pasien": {"P-0001"}, "titik": {titA1}, "penjamin": {"UMUM"}, "jenis": {"IGD"}}, "jenis+kunjungan"},
		{"layanan tak dikenal", url.Values{"pasien": {"P-0001"}, "titik": {titA1}, "penjamin": {"UMUM"}, "layanan": {"tidak_ada"}}, "layanan"},
		{"umur tak cocok (lansia utk balita)", url.Values{"pasien": {"P-0011"}, "titik": {titA1}, "penjamin": {"BPJS"}, "layanan": {"lansia"}}, "60+tahun"},
		{"daftar ganda", url.Values{"pasien": {"P-0002"}, "titik": {titA1}, "penjamin": {"UMUM"}, "layanan": {"pengobatan"}}, "sudah+terdaftar"},
	} {
		w := b.postForm(t, "/rme/pustu/daftar", c.form, sA1)
		loc := w.Header().Get("Location")
		if w.Code != http.StatusSeeOther || !strings.Contains(loc, "galat=") || !strings.Contains(strings.ToLower(loc), strings.ToLower(c.want)) {
			t.Errorf("%s: code=%d loc=%q (harus memuat %q)", c.nama, w.Code, loc, c.want)
		}
	}

	// kembali() menyembunyikan error internal tak dikenal.
	wr := httptest.NewRecorder()
	kembali(wr, httptest.NewRequest(http.MethodPost, "/rme/pustu", nil), errors.New("rahasia-internal-db"), "uji")
	loc := wr.Header().Get("Location")
	if wr.Code != http.StatusSeeOther || strings.Contains(loc, "rahasia-internal-db") || !strings.Contains(loc, "gangguan") {
		t.Errorf("kembali error tak dikenal = %d %q", wr.Code, loc)
	}
}

func TestPasienBaruFormDanSimpan(t *testing.T) {
	b := siapkan(t, true)
	sA1 := sesiPustu("puA1", unitA, desaA1)

	// GET tanpa desa -> redirect.
	if w := b.get(t, "/rme/pustu/baru", sesiPustu("u0", unitA, "")); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu" {
		t.Errorf("baruForm tanpa desa = %d %q", w.Code, w.Header().Get("Location"))
	}
	// GET valid dengan prefill.
	w := b.get(t, "/rme/pustu/baru?nama=Siti+Dummy&nik=9999000000000123&tgl_lahir=2020-01-02", sA1)
	body := w.Body.String()
	for _, want := range []string{"Siti Dummy", "9999000000000123", "2020-01-02", "Pulau Kaladan"} {
		if w.Code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("baruForm status=%d tidak memuat %q", w.Code, want)
		}
	}

	// POST tanpa desa & body > 8 KiB -> redirect.
	if w := b.postForm(t, "/rme/pustu/baru", url.Values{"nama": {"Test"}}, sesiPustu("u0", unitA, "")); w.Code != http.StatusSeeOther {
		t.Errorf("baruSimpan tanpa desa = %d", w.Code)
	}
	w = b.do(t, http.MethodPost, "/rme/pustu/baru", strings.NewReader("nama="+strings.Repeat("a", 9000)), "application/x-www-form-urlencoded", sA1)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu" {
		t.Errorf("baruSimpan body besar = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Input tidak valid & desa luar wilayah -> 422.
	if w := b.postForm(t, "/rme/pustu/baru", url.Values{"nama": {"A"}}, sA1); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("baruSimpan invalid = %d, want 422", w.Code)
	}
	w = b.postForm(t, "/rme/pustu/baru", url.Values{
		"nama": {"Warga Luar Dummy"}, "jk": {"P"}, "tempat_lahir": {"Kapuas"}, "tgl_lahir": {"1995-03-04"},
		"alamat": {"RT 01"}, "desa": {"Manusup"}, "nama_ibu": {"Ibu Luar"},
	}, sA1)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("desa luar unit = %d, want 422", w.Code)
	}
	// Valid -> 303 ke pencarian RM.
	valid := url.Values{
		"nama": {"Warga Sah Dummy"}, "jk": {"P"}, "nik": {"9999000000000888"}, "tempat_lahir": {"Mantangai"},
		"tgl_lahir": {"1995-03-04"}, "alamat": {"RT 01"}, "desa": {"Pulau Kaladan"}, "nama_ibu": {"Ibu Sah Dummy"},
	}
	w = b.postForm(t, "/rme/pustu/baru", valid, sA1)
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/rme/pustu?q=RM-") {
		t.Fatalf("baruSimpan valid = %d %q", w.Code, w.Header().Get("Location"))
	}
	// NIK ganda -> 409.
	if w := b.postForm(t, "/rme/pustu/baru", valid, sA1); w.Code != http.StatusConflict {
		t.Errorf("NIK ganda = %d, want 409", w.Code)
	}
}

func TestRetribusiKuitansiSetorDanIsolasi(t *testing.T) {
	b := siapkan(t, true)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	sA2 := sesiPustu("puA2", unitA, desaA2)
	sB1 := sesiPustu("puB1", unitB, desaB1)
	sNoDesa := sesiPustu("u0", unitA, "")

	// Tanpa desa -> redirect polos.
	if w := b.postForm(t, "/rme/pustu/bayar/V-0001", nil, sNoDesa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu" {
		t.Errorf("bayar tanpa desa = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.postForm(t, "/rme/pustu/setor", nil, sNoDesa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu" {
		t.Errorf("setor tanpa desa = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.get(t, "/rme/pustu/kuitansi/V-0001", sNoDesa); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("kuitansi tanpa desa = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Setor sebelum ada retribusi -> galat.
	if w := b.postForm(t, "/rme/pustu/setor", nil, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("setor kosong = %d %q", w.Code, w.Header().Get("Location"))
	}

	k := b.daftar(t, unitA, desaA1, "P-0002", titA1, "UMUM", loket.LayananPengobatan)
	// Kuitansi sebelum bayar -> galat.
	if w := b.get(t, "/rme/pustu/kuitansi/"+k.ID, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("kuitansi belum bayar = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Isolasi lintas desa & lintas unit sebelum bayar.
	for nama, s := range map[string]auth.Session{"Desa A2": sA2, "Unit B": sB1} {
		if w := b.postForm(t, "/rme/pustu/bayar/"+k.ID, nil, s); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("%s bayar kunjungan Desa A1 = %d %q", nama, w.Code, w.Header().Get("Location"))
		}
	}
	if got, _ := b.lk.KunjunganByID(k.ID); got.K.Bayar.Status != "BELUM" {
		t.Fatalf("status bayar berubah oleh akses lintas: %+v", got.K.Bayar)
	}

	// Bayar sah -> kuitansi -> isolasi kuitansi & setor -> setor sah.
	if w := b.postForm(t, "/rme/pustu/bayar/"+k.ID, nil, sA1); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu?ok=bayar" {
		t.Fatalf("bayar sah = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.get(t, "/rme/pustu/kuitansi/"+k.ID, sA1); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "KW/") {
		t.Errorf("kuitansi sah = %d", w.Code)
	}
	for nama, s := range map[string]auth.Session{"Desa A2": sA2, "Unit B": sB1} {
		if w := b.get(t, "/rme/pustu/kuitansi/"+k.ID, s); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("%s membuka kuitansi Desa A1 = %d %q", nama, w.Code, w.Header().Get("Location"))
		}
		if w := b.postForm(t, "/rme/pustu/setor", nil, s); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("%s menyetor retribusi Desa A1 = %d %q", nama, w.Code, w.Header().Get("Location"))
		}
	}
	if w := b.postForm(t, "/rme/pustu/setor", nil, sA1); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu?ok=setor" {
		t.Fatalf("setor sah = %d %q", w.Code, w.Header().Get("Location"))
	}
}

func TestObatKirimanDanIsolasi(t *testing.T) {
	// Tanpa Farmasi/Rj (nil).
	bNil := siapkan(t, false)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	if w := bNil.get(t, "/rme/pustu/obat/V-0001", sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("obat dengan Farmasi nil = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := bNil.postForm(t, "/rme/pustu/obat/V-0001", url.Values{"penerima": {"Pasien"}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("serahkan dengan Farmasi nil = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := bNil.postForm(t, "/rme/pustu/kiriman/DO-1/terima", nil, sA1); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu" {
		t.Errorf("terimaKiriman dengan Farmasi nil = %d %q", w.Code, w.Header().Get("Location"))
	}

	b := siapkan(t, true)
	sA2 := sesiPustu("puA2", unitA, desaA2)
	sB1 := sesiPustu("puB1", unitB, desaB1)
	pelA := sA1.Pelaku(unitA)

	// Terima kiriman tanpa desa -> redirect.
	if w := b.postForm(t, "/rme/pustu/kiriman/DO-1/terima", nil, sesiPustu("u0", unitA, "")); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu" {
		t.Errorf("terimaKiriman tanpa desa = %d %q", w.Code, w.Header().Get("Location"))
	}

	// Buat kiriman Apotek -> Desa A1.
	var batchID int64
	for _, x := range b.fm.Stok(unitA) {
		if x.KFA == "92001267" && x.Jumlah >= 5 && !x.Kedaluwarsa(b.now) {
			batchID = x.ID
			break
		}
	}
	if batchID == 0 {
		t.Fatal("batch contoh Paracetamol aktif tidak ditemukan")
	}
	dist, err := b.fm.Kirim(context.Background(), unitA, desaA1, map[int64]int{batchID: 5}, "Apt. Uji", pelA)
	if err != nil {
		t.Fatal(err)
	}
	// Isolasi terima kiriman lintas desa & lintas unit.
	for nama, s := range map[string]auth.Session{"Desa A2": sA2, "Unit B": sB1} {
		if w := b.postForm(t, "/rme/pustu/kiriman/"+dist.ID+"/terima", nil, s); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("%s menerima kiriman Desa A1 = %d %q", nama, w.Code, w.Header().Get("Location"))
		}
	}
	// Terima kiriman sah, lalu ulangi -> galat.
	if w := b.postForm(t, "/rme/pustu/kiriman/"+dist.ID+"/terima", nil, sA1); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu?ok=terima" {
		t.Fatalf("terima kiriman sah = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.postForm(t, "/rme/pustu/kiriman/"+dist.ID+"/terima", nil, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("terima kiriman ulang = %d %q", w.Code, w.Header().Get("Location"))
	}

	// Kunjungan tanpa resep -> serahkan sebelum selesai (422), sesudah selesai tanpa resep (422).
	kNoResep := b.daftar(t, unitA, desaA1, "P-0001", titA1, "BPJS", loket.LayananPengobatan)
	if w := b.postForm(t, "/rme/pustu/obat/"+kNoResep.ID, url.Values{"penerima": {"Pasien"}}, sA1); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("serahkan belum selesai = %d, want 422", w.Code)
	}
	if err := b.lk.UbahStatus(kNoResep.ID, "DIPERIKSA", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.TambahDx(kNoResep.ID, "J06.9", "", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.Selesai(kNoResep.ID, []string{"tetap"}, pelA); err != nil {
		t.Fatal(err)
	}
	if w := b.postForm(t, "/rme/pustu/obat/"+kNoResep.ID, url.Values{"penerima": {"Pasien"}}, sA1); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("serahkan tanpa resep = %d, want 422", w.Code)
	}

	// Kunjungan dengan resep.
	k := b.daftar(t, unitA, desaA1, "P-0002", titA1, "UMUM", loket.LayananPengobatan)
	if err := b.lk.UbahStatus(k.ID, "DIPERIKSA", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.TambahDx(k.ID, "J06.9", "", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.TambahResep(k.ID, "92001267", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.UbahResep(k.ID, 0, "3 x 1", "sesudah makan", 1, pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.rj.Selesai(k.ID, []string{"tetap"}, pelA); err != nil {
		t.Fatal(err)
	}

	// Isolasi GET/POST obat lintas desa & lintas unit.
	for nama, s := range map[string]auth.Session{"Desa A2": sA2, "Unit B": sB1} {
		if w := b.get(t, "/rme/pustu/obat/"+k.ID, s); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("%s GET obat Desa A1 = %d %q", nama, w.Code, w.Header().Get("Location"))
		}
		if w := b.postForm(t, "/rme/pustu/obat/"+k.ID, url.Values{"penerima": {"Orang"}}, s); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("%s POST obat Desa A1 = %d %q", nama, w.Code, w.Header().Get("Location"))
		}
	}
	// Body > 4 KiB -> redirect galat.
	if w := b.do(t, http.MethodPost, "/rme/pustu/obat/"+k.ID, strings.NewReader("penerima="+strings.Repeat("x", 5000)), "application/x-www-form-urlencoded", sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("serahkan body besar = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Penerima kosong -> 422.
	if w := b.postForm(t, "/rme/pustu/obat/"+k.ID, url.Values{"penerima": {""}}, sA1); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("penerima kosong = %d, want 422", w.Code)
	}
	// Layar obat GET -> 200.
	if w := b.get(t, "/rme/pustu/obat/"+k.ID, sA1); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "sub-stok desa") {
		t.Errorf("GET obat sah = %d", w.Code)
	}
	// Serahkan sah -> 303 ?ok=obat, ulang -> 422.
	if w := b.postForm(t, "/rme/pustu/obat/"+k.ID, url.Values{"penerima": {"Pasien sendiri"}}, sA1); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/pustu?ok=obat" {
		t.Fatalf("serahkan sah = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.postForm(t, "/rme/pustu/obat/"+k.ID, url.Values{"penerima": {"Pasien sendiri"}}, sA1); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("serahkan ulang = %d, want 422", w.Code)
	}
}

func TestPersalinanDanIsolasi(t *testing.T) {
	bNil := siapkan(t, false)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	if w := bNil.postForm(t, "/rme/pustu/persalinan/V-0001", nil, sA1); w.Code != http.StatusNotFound {
		t.Errorf("persalinan dengan Inap nil = %d, want 404", w.Code)
	}

	b := siapkan(t, true)
	sA2 := sesiPustu("puA2", unitA, desaA2)
	sB1 := sesiPustu("puB1", unitB, desaB1)
	if w := b.postForm(t, "/rme/pustu/persalinan/V-0001", nil, sesiPustu("u0", unitA, "")); w.Code != http.StatusNotFound {
		t.Errorf("persalinan tanpa desa = %d, want 404", w.Code)
	}
	if w := b.postForm(t, "/rme/pustu/persalinan/V-99999", nil, sA1); w.Code != http.StatusNotFound {
		t.Errorf("persalinan vid tidak ada = %d, want 404", w.Code)
	}

	kNon := b.daftar(t, unitA, desaA1, "P-0002", titA1, "UMUM", loket.LayananPengobatan)
	if w := b.postForm(t, "/rme/pustu/persalinan/"+kNon.ID, nil, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("persalinan non KIA/KB = %d %q", w.Code, w.Header().Get("Location"))
	}

	k := b.daftar(t, unitA, desaA1, "P-0001", titA1, "BPJS", loket.LayananKIAKB)
	// Isolasi lintas desa & lintas unit -> 404.
	for nama, s := range map[string]auth.Session{"Desa A2": sA2, "Unit B": sB1} {
		if w := b.postForm(t, "/rme/pustu/persalinan/"+k.ID, nil, s); w.Code != http.StatusNotFound {
			t.Errorf("%s membuka persalinan Desa A1 = %d, want 404", nama, w.Code)
		}
	}
	w1 := b.postForm(t, "/rme/pustu/persalinan/"+k.ID, nil, sA1)
	loc1 := w1.Header().Get("Location")
	if w1.Code != http.StatusSeeOther || !strings.HasPrefix(loc1, "/rme/ranap/R-") || !strings.HasSuffix(loc1, "?tab=persalinan") {
		t.Fatalf("persalinan sah = %d %q", w1.Code, loc1)
	}
	// Idempoten saat dibuka kedua kali.
	if w2 := b.postForm(t, "/rme/pustu/persalinan/"+k.ID, nil, sA1); w2.Code != http.StatusSeeOther || w2.Header().Get("Location") != loc1 {
		t.Errorf("persalinan kedua = %d %q, want %q", w2.Code, w2.Header().Get("Location"), loc1)
	}
}

func TestMingguanPWSDanRekapKaderSertaRekapUnit(t *testing.T) {
	// Tanpa Rj/Posyandu & tanpa desa: 200 tanpa panic dan tanpa jejak audit VIEW.
	bNil := siapkan(t, false)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	sNoDesa := sesiPustu("u0", unitA, "")
	for _, path := range []string{"/rme/pustu/mingguan", "/rme/pustu/pws", "/rme/pustu/rekap-kader"} {
		if w := bNil.get(t, path, sA1); w.Code != http.StatusOK {
			t.Errorf("%s (deps nil) = %d", path, w.Code)
		}
		if w := bNil.get(t, path, sNoDesa); w.Code != http.StatusOK {
			t.Errorf("%s (tanpa desa) = %d", path, w.Code)
		}
	}
	if jejak := bNil.semuaJejak(unitA); jejak != "" {
		t.Errorf("tidak boleh ada audit VIEW saat deps nil/tanpa desa: %s", jejak)
	}

	b := siapkan(t, true)
	sasaranDipanggil := false
	b.h.Sasaran = func(_ int, kodeDesa, kelompok string) (int, bool) {
		if kodeDesa == desaA1 && kelompok != "" {
			sasaranDipanggil = true
			return 42, true
		}
		return 0, false
	}
	sA2 := sesiPustu("puA2", unitA, desaA2)
	sB1 := sesiPustu("puB1", unitB, desaB1)

	// Kunjungan rumah di Desa A1 dan Desa A2 serta Unit B.
	kA1 := b.daftar(t, unitA, desaA1, "P-0004", titA1, "BPJS", loket.LayananKunjunganRumah)
	kA2 := b.daftar(t, unitA, desaA2, "P-0001", titA2, "BPJS", loket.LayananKunjunganRumah)
	kB1 := b.daftar(t, unitB, desaB1, "P-0002", titB1, "UMUM", loket.LayananKunjunganRumah)
	for _, item := range []struct {
		k   loket.Kunjungan
		pel audit.Pelaku
	}{
		{kA1, sA1.Pelaku(unitA)},
		{kA2, sA2.Pelaku(unitA)},
		{kB1, sB1.Pelaku(unitB)},
	} {
		if err := b.lk.UbahStatus(item.k.ID, "DIPERIKSA", item.pel); err != nil {
			t.Fatal(err)
		}
		if err := b.rj.Simpan(item.k.ID, "rumah", map[string]string{
			"kr_alasan": "PANTAU_OBAT", "kr_hasil": "TIDAK_PATUH", "kr_tindak": "RUJUK",
		}, map[string][]string{"kr_kelompok": {"LANSIA"}, "kr_kegiatan": {"EDUKASI"}}, item.pel); err != nil {
			t.Fatal(err)
		}
		if err := b.rj.Selesai(item.k.ID, nil, item.pel); err != nil {
			t.Fatal(err)
		}
	}

	// Rekap mingguan hanya menghitung desa sendiri (1, bukan 2 atau 3).
	wMgg := b.get(t, "/rme/pustu/mingguan", sA1)
	if wMgg.Code != http.StatusOK || !strings.Contains(wMgg.Body.String(), `dikunjungi Pustu</td><td class="r mono">1<`) {
		t.Errorf("mingguan Desa A1 harus menghitung 1 kunjungan (status=%d)", wMgg.Code)
	}

	// PWS desa: bulan lebih dari 2 bulan lalu dikembalikan ke bulan berjalan, Sasaran dipanggil.
	wPWS := b.get(t, "/rme/pustu/pws?bulan=2026-01", sA1)
	if wPWS.Code != http.StatusOK || !strings.Contains(wPWS.Body.String(), "Desember 2026") || !sasaranDipanggil {
		t.Errorf("PWS desa status=%d sasaranDipanggil=%v", wPWS.Code, sasaranDipanggil)
	}

	// Rekap kader: hanya Posyandu di Desa A1 unit A.
	awalMgg := posyandu.AwalMingguRekap(b.now)
	for _, rm := range []posyandu.RekapMingguan{
		{MutasiID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", Unit: unitA, Posyandu: posA1, Minggu: awalMgg, TidakAkses: 2, TidakPatuh: 1, TandaBahaya: 3, GejalaTBMalaria: 4, Oleh: "Kader A1"},
		{MutasiID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2", Unit: unitA, Posyandu: posA2, Minggu: awalMgg, TidakAkses: 9, TidakPatuh: 9, TandaBahaya: 9, GejalaTBMalaria: 9, Oleh: "Kader A2"},
		{MutasiID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa3", Unit: unitB, Posyandu: posB1, Minggu: awalMgg, TidakAkses: 7, TidakPatuh: 7, TandaBahaya: 7, GejalaTBMalaria: 7, Oleh: "Kader B1"},
	} {
		if _, err := b.pos.SimpanRekapMingguan(context.Background(), rm, audit.Pelaku{UserID: "kader", Peran: "kader_posyandu", FacilityID: rm.Unit}); err != nil {
			t.Fatal(err)
		}
	}
	wKader := b.get(t, "/rme/pustu/rekap-kader", sA1)
	bodyKader := wKader.Body.String()
	if wKader.Code != http.StatusOK || !strings.Contains(bodyKader, "Kader A1") || strings.Contains(bodyKader, "Kader A2") || strings.Contains(bodyKader, "Kader B1") {
		t.Errorf("rekap-kader status=%d bocor lintas desa/unit", wKader.Code)
	}

	// Pastikan audit VIEW tercatat.
	jejak := b.semuaJejak(unitA)
	for _, want := range []string{"VIEW rekap mingguan kunjungan rumah Pustu", "VIEW PWS desa Pustu", "VIEW rekap mingguan kader Pustu"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak audit tidak memuat %q", want)
		}
	}

	// Rekap unit (/rme/laporan/jejaring): Unit B tidak melihat titik milik Unit A.
	kapA := sesi("kapA", "Kapus A", "kapus", unitA, "")
	kapB := sesi("kapB", "Kapus B", "kapus", unitB, "")
	if w := b.get(t, "/rme/laporan/jejaring?bulan=2026-12", kapA); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Pustu Pulau Kaladan") || strings.Contains(w.Body.String(), "Poskesdes Manusup") {
		t.Errorf("rekapUnit A status=%d isolasi gagal", w.Code)
	}
	if w := b.get(t, "/rme/laporan/jejaring?bulan=2026-12", kapB); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Poskesdes Manusup") || strings.Contains(w.Body.String(), "Pustu Pulau Kaladan") {
		t.Errorf("rekapUnit B status=%d isolasi gagal", w.Code)
	}
}
