package laporan

import (
	"context"
	"html/template"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
)

var nowUji = time.Date(2027, 3, 15, 10, 0, 0, 0, loket.WIB)

// penyimpanUji memasok tutup buku tetap ke StoreTutup.
type penyimpanUji map[string]Kunci

func (p penyimpanUji) SimpanTutup(context.Context, string, string, Kunci) (bool, error) {
	return true, nil
}

func (p penyimpanUji) MuatTutup(context.Context, string) (map[string]Kunci, error) { return p, nil }

func handlerDenganTutup(t *testing.T, m penyimpanUji) *Handler {
	t.Helper()
	st := NewStoreTutup()
	if err := st.PakaiPenyimpan(context.Background(), m, nowUji); err != nil {
		t.Fatalf("PakaiPenyimpan: %v", err)
	}
	return &Handler{Tutup: st}
}

func TestBawaanBulanPerFormulir(t *testing.T) {
	h := &Handler{}
	u := loket.Unit{ID: "pkm-uji"}
	for _, c := range []struct {
		nama    string
		bawaan  Bawaan
		want    string
		sumber  SumberBulan
		ditolak bool
	}{
		{"Formulir 11, 13, 14: bulan lalu", BawaanLalu, "2027-02", SumberMemori, false},
		{"Formulir 10: bulan berjalan", BawaanBerjalan, "2027-03", SumberMemori, false},
	} {
		p := h.pilihPeriode("", nowUji, c.bawaan, false, u, SatuUnit(u))
		if got := p.Awal.Format("2006-01"); got != c.want || p.Sumber != c.sumber || p.Ditolak != c.ditolak {
			t.Errorf("%s: %s %s ditolak=%v, want %s %s", c.nama, got, p.Sumber, p.Ditolak, c.want, c.sumber)
		}
	}
	// Bulan eksplisit dalam jendela dipakai apa adanya, termasuk bulan berjalan pada formulir berbawaan bulan lalu.
	if p := h.pilihPeriode("2027-03", nowUji, BawaanLalu, true, u, SatuUnit(u)); p.Awal.Format("2006-01") != "2027-03" || p.Sumber != SumberMemori || p.Ditolak {
		t.Errorf("bulan berjalan eksplisit = %+v", p)
	}
	if p := h.pilihPeriode("2027-01", nowUji, BawaanLalu, true, u, SatuUnit(u)); p.Sumber != SumberMemori {
		t.Errorf("batas jendela (2 bulan lalu) harus memori, dapat %s", p.Sumber)
	}
}

func TestBulanTidakValidAtauMasaDepanDitolakAman(t *testing.T) {
	h := &Handler{}
	u := loket.Unit{ID: "pkm-uji"}
	for _, q := range []string{"2027-04", "2028-01", "9999-12", "2027-13", "2027-00", "abc", "2027-3", "2027-03-01", " 2027-03", "2027-03 ", "<script>", "'; DROP TABLE x;--", "2027/03", "-2027-03", "٢٠٢٧-٠٣", strings.Repeat("9", 5000)} {
		p := h.pilihPeriode(q, nowUji, BawaanLalu, true, u, SatuUnit(u))
		if !p.Ditolak || p.Awal.Format("2006-01") != "2027-02" || p.Sumber != SumberMemori {
			t.Errorf("bulan %.20q: %+v, harus ditolak dan memakai bawaan bulan lalu", q, p)
		}
	}
	// Bulan sangat lama tetapi valid bukan galat: datanya hanya belum tersedia.
	if p := h.pilihPeriode("0001-01", nowUji, BawaanLalu, true, u, SatuUnit(u)); p.Ditolak || p.Sumber != SumberTiada {
		t.Errorf("bulan 0001-01: %+v", p)
	}
}

func TestSumberBulanLama(t *testing.T) {
	u := loket.Unit{ID: "pkm-uji"}
	h := handlerDenganTutup(t, penyimpanUji{
		"pkm-uji|2026-09":  {Status: StatusDisahkan, Oleh: "Kapus", Isi: Snapshot{Kunjungan: 12}},
		"pkm-lain|2026-08": {Status: StatusOtomatis, Isi: Snapshot{Kunjungan: 99}},
	})
	if p := h.pilihPeriode("2026-09", nowUji, BawaanLalu, true, u, SatuUnit(u)); p.Sumber != SumberSnapshot || p.Kunci.Isi.Kunjungan != 12 || p.Kunci.Status != StatusDisahkan {
		t.Errorf("bulan lama dengan snapshot: %+v", p)
	}
	// Tanpa snapshot unit ini (snapshot Puskesmas lain tidak boleh bocor), formulir tanpa snapshot, atau lingkup selain
	// satu Puskesmas: belum tersedia.
	for _, c := range []struct {
		nama, q string
		bisa    bool
		lk      Lingkup
	}{
		{"unit tanpa snapshot", "2026-08", true, SatuUnit(u)},
		{"bulan lain tanpa snapshot", "2026-10", true, SatuUnit(u)},
		{"formulir tanpa snapshot", "2026-09", false, SatuUnit(u)},
		{"lingkup kabupaten", "2026-09", true, Lingkup{Kode: "kab", Units: []loket.Unit{u}}},
		{"lingkup desa", "2026-09", true, Lingkup{Kode: "desa:X", Desa: "X", Units: []loket.Unit{u}}},
	} {
		if p := h.pilihPeriode(c.q, nowUji, BawaanLalu, c.bisa, u, c.lk); p.Sumber != SumberTiada || p.Ditolak {
			t.Errorf("%s: %+v, want tiada", c.nama, p)
		}
	}
	// Handler tanpa tutup buku sama sekali.
	if p := (&Handler{}).pilihPeriode("2026-09", nowUji, BawaanLalu, true, u, SatuUnit(u)); p.Sumber != SumberTiada {
		t.Errorf("tanpa StoreTutup: %+v", p)
	}
}

func TestPemilihBulan(t *testing.T) {
	u := loket.Unit{ID: "pkm-uji"}
	h := handlerDenganTutup(t, penyimpanUji{
		"pkm-uji|2026-09": {Status: StatusDisahkan},
		"pkm-uji|2024-12": {Status: StatusOtomatis}, // lebih dari 24 bulan: tidak ditawarkan
	})
	pilih := func(q string, bisa bool, lk Lingkup) []PilihanBulan {
		return h.pilihanBulanPeriode(nowUji, u, lk, h.pilihPeriode(q, nowUji, BawaanLalu, bisa, u, lk), bisa)
	}
	p := pilih("", false, SatuUnit(u))
	if len(p) != JendelaBulan {
		t.Fatalf("formulir tanpa snapshot: %d pilihan, want %d: %+v", len(p), JendelaBulan, p)
	}
	if p[0].Label != "Maret 2027 · bulan berjalan (sementara)" || p[1].Label != "Februari 2027 · bulan lalu" || p[2].Label != "Januari 2027" {
		t.Errorf("label pemilih: %+v", p)
	}
	p = pilih("", true, SatuUnit(u))
	if len(p) != JendelaBulan+1 || p[JendelaBulan].Nilai != "2026-09" || !strings.Contains(p[JendelaBulan].Label, "angka resmi tutup buku") {
		t.Errorf("Formulir 11 harus menambah bulan bersnapshot: %+v", p)
	}
	for _, x := range p {
		if x.Nilai == "2024-12" {
			t.Errorf("bulan lebih dari %d bulan tidak boleh ditawarkan: %+v", JendelaSnapshot, p)
		}
	}
	// Bulan terpilih yang belum tersedia tetap muncul agar pemilih menunjukkan bulan yang dilihat.
	p = pilih("2026-04", true, SatuUnit(u))
	if last := p[len(p)-1]; last.Nilai != "2026-04" || !strings.Contains(last.Label, "belum tersedia") {
		t.Errorf("bulan terpilih belum tersedia harus ada di pemilih: %+v", p)
	}
	// Lingkup kabupaten tidak membaca snapshot, jadi tidak menawarkan bulan lama.
	if p := pilih("", true, Lingkup{Kode: "kab", Units: []loket.Unit{u}}); len(p) != JendelaBulan {
		t.Errorf("lingkup kabupaten: %+v", p)
	}
}

func TestNavBulan(t *testing.T) {
	n := navBulan(PeriodeDipilih{Awal: time.Date(2027, 3, 1, 0, 0, 0, 0, loket.WIB), Sumber: SumberMemori}, nowUji)
	if !n.Berjalan || n.BulanBerjalan != "2027-03" || n.BulanLalu != "2027-02" {
		t.Errorf("nav bulan berjalan: %+v", n)
	}
	n = navBulan(PeriodeDipilih{Awal: time.Date(2027, 2, 1, 0, 0, 0, 0, loket.WIB), Sumber: SumberMemori, Ditolak: true}, nowUji)
	if n.Berjalan || !n.Ditolak || n.BulanBerjalan != "2027-03" {
		t.Errorf("nav bulan lalu: %+v", n)
	}
}

// TestKeteranganDataDiBulanBerjalan: bulan terpilih kosong tetapi bulan berjalan berisi kunjungan.
func TestKeteranganDataDiBulanBerjalan(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	now := lk.Now().In(loket.WIB)
	u := lk.UnitByID("pkm-mantangai")
	ini := awalBulanIni(now)
	kosong := ini.AddDate(0, -2, 0)
	if h.adaKunjungan(SatuUnit(u), kosong) {
		t.Skip("data dummy memuat kunjungan dua bulan lalu")
	}
	pid := pasienRiwayat(t, lk, rj, u.ID, "6201010101010099", "Uji Bulan", "UMUM", "dr. Contoh A", "J06.9")
	if pid == "" {
		t.Fatal("pasien tidak terbentuk")
	}
	if !h.adaKunjungan(SatuUnit(u), ini) {
		t.Fatal("kunjungan baru harus terhitung di bulan berjalan")
	}
	if !h.dataDiBulanBerjalan(SatuUnit(u), kosong, now) {
		t.Error("bulan kosong dan bulan berjalan berisi: keterangan harus tampil")
	}
	if h.dataDiBulanBerjalan(SatuUnit(u), ini, now) {
		t.Error("bulan berjalan sendiri tidak boleh menampilkan keterangan")
	}
	lalu := ini.AddDate(0, -1, 0)
	if got, want := h.dataDiBulanBerjalan(SatuUnit(u), lalu, now), !h.adaKunjungan(SatuUnit(u), lalu); got != want {
		t.Errorf("bulan lalu: keterangan = %v, want %v (tampil hanya bila bulan lalu kosong)", got, want)
	}
}

func TestResmiDariSnapshotZeroReporting(t *testing.T) {
	daftar, err := reporting.MuatFormulir11(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	var kodeAda string
	var berkode int
	for _, d := range daftar {
		if len(d.Pola) > 0 {
			berkode++
			if kodeAda == "" {
				kodeAda = strings.Join(d.Pola, "; ")
			}
		}
	}
	r := ResmiDariSnapshot(Snapshot{Kunjungan: 40, KasusBaru: 9, KasusLama: 2, Formulir11: map[string]int{kodeAda: 7, "ZZ99": 3, "AA01": 1}}, daftar)
	if len(r.Baris) != len(daftar) {
		t.Fatalf("seluruh baris daftar harus tampil: %d dari %d", len(r.Baris), len(daftar))
	}
	var nol, tujuh, hitung int
	for _, b := range r.Baris {
		if b.Kode == "" {
			continue
		}
		hitung++
		switch b.Total {
		case 0:
			nol++
		case 7:
			tujuh++
		}
	}
	if hitung != berkode || tujuh != 1 || nol != berkode-1 {
		t.Errorf("baris berkode %d (want %d), bernilai 7: %d, bernilai 0: %d", hitung, berkode, tujuh, nol)
	}
	if r.Lainnya != 4 || r.Kunjungan != 40 || r.KasusBaru != 9 || r.KasusLama != 2 {
		t.Errorf("ringkasan snapshot: %+v", r)
	}
	// Bulan sah tanpa kasus: semua baris 0, bukan kosong.
	k := ResmiDariSnapshot(Snapshot{}, daftar)
	if len(k.Baris) != len(daftar) || k.Lainnya != 0 {
		t.Errorf("snapshot kosong: %d baris, lainnya %d", len(k.Baris), k.Lainnya)
	}
}

// Render template halaman dengan partial pengganti agar cabang tampilan diuji tanpa menyiapkan seluruh server.
func renderHalaman(t *testing.T, berkas string, data any) string {
	t.Helper()
	fm := template.FuncMap{
		"icon":   func(string) template.HTML { return "<i></i>" },
		"tgl":    func(any) string { return "1 Jan 2027" },
		"jam":    func(any) string { return "10.00" },
		"add":    func(a, b int) int { return a + b },
		"persen": func(p int) string { return TeksPersen(p) },
	}
	root := template.Must(template.New("stub").Funcs(fm).Parse(
		`{{define "laporan_head"}}{{end}}{{define "lingkup_pilih"}}{{end}}{{define "status_tutup"}}[{{.Status}}]{{end}}{{define "isian_def"}}{{end}}`))
	tpl, err := root.ParseFS(rmekapuas.Assets, "templates/pages/"+berkas)
	if err != nil {
		t.Fatalf("parse %s: %v", berkas, err)
	}
	var sb strings.Builder
	if err := tpl.ExecuteTemplate(&sb, "content", data); err != nil {
		t.Fatalf("render %s: %v", berkas, err)
	}
	return sb.String()
}

func halamanLB1(t *testing.T, mut func(*lb1Page)) string {
	t.Helper()
	f11, f13 := FormulirKesakitan(nil, nil)
	_ = f13
	d := lb1Page{F: f11, Bulan: "2026-09", Periode: "September 2026", Lingkup: Lingkup{Label: "Puskesmas Uji"}, Nav: NavBulan{Sumber: SumberMemori, BulanBerjalan: "2027-03", BulanLalu: "2027-02"}}
	mut(&d)
	return renderHalaman(t, "laporan_lb1.html", d)
}

func TestTampilanFormulir11BulanLama(t *testing.T) {
	daftar, err := reporting.MuatFormulir11(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	var kode string
	for _, d := range daftar {
		if len(d.Pola) > 0 {
			kode = strings.Join(d.Pola, "; ")
			break
		}
	}
	// Dengan snapshot: angka resmi tampil dengan label, baris nol tetap ada, tanpa tombol unduh.
	rs := ResmiDariSnapshot(Snapshot{Kunjungan: 40, KasusBaru: 9, KasusLama: 2, Formulir11: map[string]int{kode: 7}}, daftar)
	out := halamanLB1(t, func(d *lb1Page) {
		d.Nav.Sumber = SumberSnapshot
		d.Resmi = &rs
		d.Kunci = Kunci{Status: StatusDisahkan}
	})
	for _, want := range []string{"Angka resmi saat tutup buku", "<strong>7</strong>", "<strong>0</strong>", "[VERIFIED_ON_TIME]", "Lihat bulan berjalan", `href="/rme/laporan/formulir-11?bulan=2027-03"`} {
		if !strings.Contains(out, want) {
			t.Errorf("snapshot: tidak memuat %q", want)
		}
	}
	if strings.Contains(out, "Unduh Excel (.xlsx)") || strings.Contains(out, "belum tersedia") {
		t.Error("snapshot: tombol unduh dan pesan belum tersedia tidak boleh tampil")
	}
	for _, want := range []string{"disahkan Kepala Puskesmas", "semua kunjungan yang terdaftar", "belum selesai", "blok Z00–Z99", "tanpa jenis kelamin", "tanpa tanggal lahir", "dihitung pada baris pertama"} {
		if !strings.Contains(out, want) {
			t.Errorf("snapshot disahkan: keterangan %q tidak ada", want)
		}
	}
	otomatis := halamanLB1(t, func(d *lb1Page) {
		d.Nav.Sumber = SumberSnapshot
		d.Resmi = &rs
		d.Kunci = Kunci{Status: StatusOtomatis}
	})
	if !strings.Contains(otomatis, "dikunci otomatis oleh sistem") || strings.Contains(otomatis, "disahkan Kepala Puskesmas") {
		t.Error("snapshot kunci otomatis: status harus menyebut dikunci otomatis oleh sistem, bukan disahkan")
	}
	// Tanpa snapshot: empty state, tidak ada angka 0 palsu.
	out = halamanLB1(t, func(d *lb1Page) { d.Nav.Sumber = SumberTiada })
	for _, want := range []string{`class="empty"`, "Data Formulir 11 untuk September 2026 belum tersedia.", "Lihat bulan berjalan"} {
		if !strings.Contains(out, want) {
			t.Errorf("tanpa snapshot: tidak memuat %q", want)
		}
	}
	for _, dilarang := range []string{"<table", "<strong>0</strong>", `class="num">0<`, "Unduh Excel (.xlsx)", "Angka resmi saat tutup buku"} {
		if strings.Contains(out, dilarang) {
			t.Errorf("tanpa snapshot: tidak boleh memuat %q", dilarang)
		}
	}
	if n := strings.Count(out, `class="empty"`); n != 1 {
		t.Errorf("empty state harus satu, dapat %d", n)
	}
	// Bulan berjalan: chip sementara dan tautan bulan lalu; bulan lalu kosong: keterangan data di bulan berjalan.
	out = halamanLB1(t, func(d *lb1Page) { d.Nav.Berjalan = true })
	if !strings.Contains(out, "Bulan berjalan (sementara)") || !strings.Contains(out, "Lihat bulan lalu") || strings.Contains(out, "Lihat bulan berjalan") {
		t.Error("bulan berjalan: chip dan tautan bulan lalu harus tampil")
	}
	out = halamanLB1(t, func(d *lb1Page) { d.Nav.DataDiBerjalan = true })
	if !strings.Contains(out, "Data bulan ini ada di bulan berjalan") || !strings.Contains(out, `href="/rme/laporan/formulir-11?bulan=2027-03"`) {
		t.Error("keterangan data di bulan berjalan harus tampil dengan tautan")
	}
	if out = halamanLB1(t, func(*lb1Page) {}); strings.Contains(out, "Data bulan ini ada di bulan berjalan") {
		t.Error("keterangan tidak boleh tampil bila tidak dipicu")
	}
	// Tautan membawa bulan dan lingkup sebagai parameter terpisah (bukan satu nilai yang di-escape utuh).
	out = halamanLB1(t, func(d *lb1Page) {
		d.Lingkup = Lingkup{Kode: "desa:Tumbang Ba", Label: "Desa Tumbang Ba"}
		d.Kueri = "bulan=x"
	})
	if !strings.Contains(out, `.xlsx?bulan=2026-09&amp;lingkup=desa%3aTumbang%20Ba"`) || !strings.Contains(out, `formulir-11?bulan=2027-03&amp;lingkup=desa%3aTumbang%20Ba"`) {
		t.Errorf("tautan harus memuat bulan dan lingkup terpisah: %s", out)
	}
	out = halamanLB1(t, func(d *lb1Page) { d.Nav.Ditolak = true })
	if !strings.Contains(out, "tidak dikenal atau belum tiba") {
		t.Error("parameter ditolak harus diberi tahu")
	}
}

func TestTampilanFormulir10Dan14BulanLama(t *testing.T) {
	out := renderHalaman(t, "laporan_sepuluh.html", sepuluhPage{Bulan: "2026-04", Periode: "April 2026", Nav: NavBulan{Sumber: SumberTiada, BulanBerjalan: "2027-03"}})
	if !strings.Contains(out, "Data Formulir 14 untuk April 2026 belum tersedia.") || strings.Contains(out, "<table") || strings.Contains(out, "Belum ada kasus") || strings.Contains(out, "Unduh Excel") {
		t.Errorf("Formulir 14 tanpa data: %s", out)
	}
	out = renderHalaman(t, "laporan_f10.html", f10Page{Bulan: "2026-04", Periode: "April 2026", Nav: NavBulan{Sumber: SumberTiada, BulanBerjalan: "2027-03"}})
	if !strings.Contains(out, "Data Formulir 10 untuk April 2026 belum tersedia.") || strings.Contains(out, "<table") || strings.Contains(out, "Unduh Excel") || strings.Contains(out, "<strong>0</strong>") {
		t.Errorf("Formulir 10 tanpa data: %s", out)
	}
	// Bulan dalam jendela tetap menampilkan tombol unduh dan, bila kosong, baris 0 dari Zero Reporting.
	out = renderHalaman(t, "laporan_sepuluh.html", sepuluhPage{Bulan: "2027-02", Periode: "Februari 2027", Nav: NavBulan{Sumber: SumberMemori, BulanBerjalan: "2027-03"}})
	if !strings.Contains(out, "Unduh Excel") || !strings.Contains(out, "Belum ada kasus penyakit pada bulan ini.") {
		t.Errorf("Formulir 14 bulan dalam jendela: %s", out)
	}
}

// snapshotDari meniru Handler.snapshot: hitungan per kode (kunci = pola digabung) dari hasil HitungFormulir.
func snapshotDari(l reporting.LB1) Snapshot {
	s := Snapshot{Formulir11: map[string]int{}}
	for _, b := range l.Baris {
		if b.Total == 0 {
			continue
		}
		jb := b.JumlahBaru()
		s.KasusBaru += jb[0] + jb[1]
		s.KasusLama += b.Lama[0] + b.Lama[1]
		s.Formulir11[b.Kode] += b.Total
	}
	return s
}

// TestResmiDariSnapshotKodeKembar: kode ICD yang dipakai dua baris daftar (H40.2, M53.3, S52.9, L27.0, dan lainnya
// bila ada) tidak boleh dihitung dua kali. Setiap baris pada angka resmi harus sama dengan hasil HitungFormulir, dan
// jumlah baris ditambah LAINNYA harus sama dengan jumlah Formulir11 di snapshot.
func TestResmiDariSnapshotKodeKembar(t *testing.T) {
	daftar, err := reporting.MuatFormulir11(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	pertama := map[string]int{}
	kembar := map[string][]int{}
	for i, d := range daftar {
		if len(d.Pola) == 0 {
			continue
		}
		k := strings.Join(d.Pola, "; ")
		if _, ada := pertama[k]; ada {
			kembar[k] = append(kembar[k], i)
		} else {
			pertama[k] = i
		}
	}
	for _, k := range []string{"H40.2", "M53.3", "S52.9", "L27.0"} {
		if len(kembar[k]) == 0 {
			t.Fatalf("data uji berubah: kode %s tidak lagi kembar", k)
		}
	}
	lahir := time.Date(1990, 1, 1, 0, 0, 0, 0, loket.WIB)
	kunj := time.Date(2026, 5, 10, 0, 0, 0, 0, loket.WIB)
	var kasus []reporting.Kasus
	// Satu kasus baru dan satu kasus lama untuk setiap kode berpola di daftar (pola pertama, kode nyata).
	for _, d := range daftar {
		if len(d.Pola) == 0 || strings.HasSuffix(d.Pola[0], "#") {
			continue
		}
		kasus = append(kasus,
			reporting.Kasus{Pasien: "p1", Kode: d.Pola[0], Lahir: lahir, JK: "L", Kunjungan: kunj},
			reporting.Kasus{Pasien: "p2", Kode: d.Pola[0], Lahir: lahir, JK: "P", Kunjungan: kunj, Lama: true})
	}
	hasil := reporting.HitungFormulir(kasus, daftar, func(string) string { return "x" }, reporting.Opsi{Umur: reporting.IndeksUmur})
	s := snapshotDari(hasil)
	r := ResmiDariSnapshot(s, daftar)
	if len(r.Baris) != len(daftar) {
		t.Fatalf("baris = %d, want %d", len(r.Baris), len(daftar))
	}
	for i, b := range r.Baris {
		if want := hasil.Baris[i].Total; b.Total != want {
			t.Errorf("baris %s %q (%s): total %d, HitungFormulir %d", b.No, b.Nama, b.Kode, b.Total, want)
		}
	}
	jumlah := r.Lainnya
	for _, b := range r.Baris {
		jumlah += b.Total
	}
	var snap int
	for _, v := range s.Formulir11 {
		snap += v
	}
	if jumlah != snap || r.Lainnya != 0 {
		t.Errorf("jumlah angka resmi %d (lainnya %d), jumlah snapshot %d", jumlah, r.Lainnya, snap)
	}
	for k, idx := range kembar {
		first := r.Baris[pertama[k]]
		if first.Total == 0 || first.Catatan != "" {
			t.Errorf("kode kembar %s: baris pertama %s harus memuat nilai tanpa catatan: %+v", k, first.No, first)
		}
		for _, i := range idx {
			b := r.Baris[i]
			if b.Total != 0 || b.Catatan != "dihitung pada baris "+first.No {
				t.Errorf("kode kembar %s: baris %s total %d catatan %q, want 0 dan %q", k, b.No, b.Total, b.Catatan, "dihitung pada baris "+first.No)
			}
		}
	}
}
