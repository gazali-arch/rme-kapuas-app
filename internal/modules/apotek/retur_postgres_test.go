package apotek_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// rawatUji adalah sumber rawat inap tiruan untuk uji retur (memenuhi apotek.SumberRawat).
type rawatUji struct {
	mu sync.Mutex
	m  map[string]ranap.Rawat
}

func (r *rawatUji) Get(id string) (ranap.Rawat, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.m[id]
	return v, ok
}

func (r *rawatUji) set(v ranap.Rawat) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m == nil {
		r.m = map[string]ranap.Rawat{}
	}
	r.m[v.ID] = v
}

// lingkRetur menyiapkan database bersih, Store berpenyimpan PostgreSQL, dan akun uji untuk tiap peran.
type lingkRetur struct {
	t                                           *testing.T
	ctx                                         context.Context
	pool                                        *pgxpool.Pool
	s                                           *apotek.Store
	pg                                          *apotek.Postgres
	rawat                                       *rawatUji
	unit, lain                                  string
	perawat, perawat2, bidan, apt, apt2, dokter audit.Pelaku
	seq                                         int
}

func siapRetur(t *testing.T) *lingkRetur {
	t.Helper()
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	pool, err := db.Buka(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	// Migrasi 00027 turun memasang ulang CHECK jenis mutasi lama dengan validasi penuh, jadi mutasi MASUK_RETUR hasil uji harus
	// dibuang lebih dulu (mutasi_stok append-only; pola sama dengan uji distribusi). Cleanup berjalan terbalik: ini sebelum turun.
	t.Cleanup(func() {
		for _, sql := range []string{
			`ALTER TABLE mutasi_stok DISABLE TRIGGER mutasi_stok_tetap`,
			`DELETE FROM mutasi_stok WHERE jenis = 'MASUK_RETUR'`,
			`ALTER TABLE mutasi_stok ENABLE TRIGGER mutasi_stok_tetap`,
		} {
			if _, err := pool.Exec(context.Background(), sql); err != nil {
				t.Errorf("bersihkan mutasi retur uji (%s): %v", sql, err)
			}
		}
	})
	l := &lingkRetur{t: t, ctx: ctx, pool: pool, pg: &apotek.Postgres{Pool: pool}, rawat: &rawatUji{}, unit: "pkm-mantangai"}
	rows, err := pool.Query(ctx, `SELECT id FROM facilities WHERE jenis = 'PUSKESMAS' AND id <> $1 ORDER BY id LIMIT 1`, l.unit)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		if err := rows.Scan(&l.lain); err != nil {
			t.Fatal(err)
		}
	}
	rows.Close()
	if l.lain == "" {
		t.Fatal("butuh Puskesmas kedua pada data awal")
	}
	l.s = store(t)
	if err := l.s.PakaiPenyimpan(ctx, l.pg, false); err != nil {
		t.Fatal(err)
	}
	l.s.SetRawat(l.rawat)
	akun := func(id, peran string) audit.Pelaku {
		return audit.Pelaku{UserID: id, Username: id, Peran: peran, FacilityID: l.unit}
	}
	l.perawat, l.perawat2, l.bidan = akun("u-prw-1", "perawat"), akun("u-prw-2", "perawat"), akun("u-bd-1", "bidan")
	l.apt, l.apt2, l.dokter = akun("u-apt-1", apotek.PeranApotek), akun("u-apt-2", apotek.PeranApotek), akun("u-dok-1", "dokter")
	return l
}

func (l *lingkRetur) fatal(format string, a ...any) {
	l.t.Helper()
	l.t.Fatalf(format, a...)
}

// batch menerima stok Apotek dan mengembalikan ID batch.
func (l *lingkRetur) batch(kfa, nama, kode string, ed time.Time, jumlah int) int64 {
	l.t.Helper()
	b, err := l.s.Terima(l.ctx, apotek.PenerimaanStok{Unit: l.unit, KFA: kfa, Nama: nama, Batch: kode, ED: ed, Jumlah: jumlah,
		Sumber: "Lainnya", OlehNama: "Apt Uji"}, l.apt)
	if err != nil {
		l.fatal("terima batch %s: %v", kode, err)
	}
	return b.ID
}

// rawatSerah mendaftarkan rawatan dengan satu permintaan O1 berstatus DISERAHKAN dan menyerahkan obatnya lewat Store.
func (l *lingkRetur) rawatSerah(resep ...rajal.Resep) string {
	l.t.Helper()
	l.seq++
	rid := fmt.Sprintf("R-UJI%d", l.seq)
	l.rawat.set(ranap.Rawat{ID: rid, Unit: l.unit, Masuk: time.Now().Add(-48 * time.Hour),
		PermintaanObat: []ranap.PermintaanObat{{ID: "O1", Status: ranap.ObatDiserahkan}}})
	_, err := l.s.Serahkan(l.ctx, apotek.Permintaan{Unit: l.unit, VID: ranap.KunciSerah(rid, "O1"), VisitedAt: time.Now(), Resep: resep,
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Ns. Uji", OlehID: l.apt.UserID, Nama: "Apt Uji", Peran: apotek.PeranApotek}, l.apt)
	if err != nil {
		l.fatal("serahkan %s: %v", rid, err)
	}
	return rid
}

func resepUji(kfa, nama string, n int) rajal.Resep {
	return rajal.Resep{Kfa: kfa, Nama: nama, Bentuk: "tablet", Dosis: "1 tab", Aturan: "3x sehari", Jumlah: n}
}

func (l *lingkRetur) ajukan(rid, kfa string, n int) (apotek.ReturObat, error) {
	r, err := l.s.AjukanRetur(l.ctx, apotek.IsianRetur{RawatID: rid, PermintaanID: "O1", AlasanKode: "DOSIS_BERUBAH", Alasan: "Dosis diganti dokter",
		Baris: []apotek.IsianBarisRetur{{KFA: kfa, Jumlah: n}}}, "Ns. Pengaju", l.perawat)
	if err != nil {
		return apotek.ReturObat{}, fmt.Errorf("ajukan uji: %w", err)
	}
	return r, nil
}

func (l *lingkRetur) mustAjukan(rid, kfa string, n int) apotek.ReturObat {
	l.t.Helper()
	r, err := l.ajukan(rid, kfa, n)
	if err != nil {
		l.fatal("ajukan retur %s %s x%d: %v", rid, kfa, n, err)
	}
	return r
}

func (l *lingkRetur) stokDB(id int64) int {
	l.t.Helper()
	var n int
	if err := l.pool.QueryRow(l.ctx, `SELECT jumlah FROM stok_obat WHERE id = $1`, id).Scan(&n); err != nil {
		l.fatal("baca stok %d: %v", id, err)
	}
	return n
}

func (l *lingkRetur) stokCache(id int64) int {
	l.t.Helper()
	for _, b := range l.s.Stok(l.unit) {
		if b.ID == id {
			return b.Jumlah
		}
	}
	l.fatal("batch %d tidak ada di cache", id)
	return 0
}

func (l *lingkRetur) jumlahMutasi(jenis string) int {
	l.t.Helper()
	var n int
	if err := l.pool.QueryRow(l.ctx, `SELECT count(*) FROM mutasi_stok WHERE jenis = $1`, jenis).Scan(&n); err != nil {
		l.fatal("hitung mutasi: %v", err)
	}
	return n
}

func hariIni() time.Time {
	w := time.Now().In(loket.WIB)
	return time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, time.UTC)
}

func galatPG(err error) *pgconn.PgError {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe
	}
	return nil
}

// TestPostgresReturAlurLengkap: ajukan oleh perawat, terima oleh apoteker dengan kondisi campuran. Hanya yang LAYAK menambah
// stok batch asal (database dan memori), mutasi MASUK_RETUR tercatat, yang tidak layak masuk daftar pemusnahan, dan jejak
// siapa/kapan/alasan tersimpan.
func TestPostgresReturAlurLengkap(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "RA1", time.Now().AddDate(0, 1, 0), 6)
	b := l.batch(kfa, "Paracetamol 500 mg", "RB1", time.Now().AddDate(1, 0, 0), 50)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10)) // 6 dari RA1, 4 dari RB1
	if l.stokDB(a) != 0 || l.stokDB(b) != 46 {
		t.Fatalf("stok setelah serah: A=%d B=%d, want 0 dan 46", l.stokDB(a), l.stokDB(b))
	}
	jatah, err := l.s.JatahRetur(l.ctx, l.unit, rid, "O1")
	if err != nil || len(jatah) != 1 || jatah[0].Diserahkan != 10 || jatah[0].Sisa() != 10 || len(jatah[0].Batch) != 2 {
		t.Fatalf("JatahRetur = %+v, %v", jatah, err)
	}

	r := l.mustAjukan(rid, kfa, 7)
	if r.Status != apotek.ReturDiajukan || r.ID == 0 || r.DiajukanOlehID != l.perawat.UserID || r.DiajukanPeran != "perawat" || r.DiajukanAt.IsZero() {
		t.Fatalf("retur diajukan = %+v", r)
	}
	if l.stokDB(a) != 0 || l.stokDB(b) != 46 {
		t.Error("pengajuan tidak boleh mengubah stok")
	}
	if j, _ := l.s.JatahRetur(l.ctx, l.unit, rid, "O1"); j[0].Diajukan != 7 || j[0].Sisa() != 3 {
		t.Errorf("jatah setelah ajukan = %+v, want diajukan 7 sisa 3", j)
	}
	if antre, err := l.s.ReturMenunggu(l.ctx, l.unit); err != nil || len(antre) != 1 || antre[0].ID != r.ID || len(antre[0].Baris) != 1 || antre[0].Baris[0].Jumlah != 7 {
		t.Errorf("ReturMenunggu = %+v, %v", antre, err)
	}
	if antre, _ := l.s.ReturMenunggu(l.ctx, l.lain); len(antre) != 0 {
		t.Errorf("antrean Puskesmas lain harus kosong: %+v", antre)
	}

	// Terima 7: 3 layak dari A, 2 layak dari B, 1 rusak dari B, 1 terbuka dari A.
	diterima, err := l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{
		{StokID: a, Jumlah: 3, Kondisi: apotek.KondisiLayak}, {StokID: a, Jumlah: 1, Kondisi: apotek.KondisiTerbuka},
		{StokID: b, Jumlah: 2, Kondisi: apotek.KondisiLayak}, {StokID: b, Jumlah: 1, Kondisi: apotek.KondisiRusak},
	}, "Kemasan B rusak", "Apt Penerima", l.apt)
	if err != nil {
		t.Fatalf("TerimaRetur: %v", err)
	}
	if diterima.Status != apotek.ReturDiterima || diterima.DiputusOlehID != l.apt.UserID || diterima.DiputusPeran != apotek.PeranApotek ||
		diterima.DiputusAt.IsZero() || diterima.CatatanPutus != "Kemasan B rusak" || len(diterima.Terima) != 4 {
		t.Fatalf("retur diterima = %+v", diterima)
	}
	if l.stokDB(a) != 3 || l.stokDB(b) != 48 {
		t.Errorf("stok DB: A=%d B=%d, want 3 dan 48 (hanya layak yang kembali)", l.stokDB(a), l.stokDB(b))
	}
	if l.stokCache(a) != 3 || l.stokCache(b) != 48 {
		t.Errorf("stok memori: A=%d B=%d, want 3 dan 48", l.stokCache(a), l.stokCache(b))
	}
	if n := l.jumlahMutasi(apotek.JenisMasukRetur); n != 2 {
		t.Errorf("mutasi MASUK_RETUR = %d, want 2 (satu per batch layak)", n)
	}
	layak, err := l.s.ReturLayakRawat(l.ctx, l.unit, rid)
	if err != nil || len(layak) != 1 || layak[0].PermintaanID != "O1" || layak[0].KFA != kfa || layak[0].Jumlah != 5 {
		t.Errorf("ReturLayakRawat = %+v, %v; want 5 layak", layak, err)
	}
	tl, err := l.s.ReturTidakLayak(l.ctx, l.unit, 0, 50)
	if err != nil || len(tl) != 2 {
		t.Fatalf("ReturTidakLayak = %+v, %v; want 2 baris", tl, err)
	}
	for _, x := range tl {
		if x.Kondisi == apotek.KondisiLayak || x.ReturID != r.ID || x.Jumlah != 1 {
			t.Errorf("baris tidak layak tak terduga: %+v", x)
		}
	}
	if antre, _ := l.s.ReturMenunggu(l.ctx, l.unit); len(antre) != 0 {
		t.Errorf("antrean harus kosong setelah diterima: %+v", antre)
	}
	if j, _ := l.s.JatahRetur(l.ctx, l.unit, rid, "O1"); j[0].Diterima != 7 || j[0].Diajukan != 0 || j[0].Sisa() != 3 {
		t.Errorf("jatah setelah terima = %+v, want diterima 7 sisa 3", j)
	}
	// Mutasi bertanda positif menunjuk penyerahan asal.
	var jenis, enc string
	var jml int
	if err := l.pool.QueryRow(l.ctx, `SELECT jenis, encounter_id, jumlah FROM mutasi_stok WHERE jenis = 'MASUK_RETUR' ORDER BY id LIMIT 1`).Scan(&jenis, &enc, &jml); err != nil ||
		enc != ranap.KunciSerah(rid, "O1") || jml <= 0 {
		t.Errorf("mutasi retur = %s %s %d %v", jenis, enc, jml, err)
	}
	// Status akhir terkunci: terima ulang, tolak, dan batal ditolak.
	if _, err := l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt2); !errors.Is(err, apotek.ErrReturSelesai) {
		t.Errorf("terima ulang = %v, want ErrReturSelesai", err)
	}
	if _, err := l.s.BatalkanRetur(l.ctx, r.ID, "Prw", l.perawat); !errors.Is(err, apotek.ErrReturSelesai) {
		t.Errorf("batal setelah diterima = %v, want ErrReturSelesai", err)
	}
}

// TestPostgresReturTolakDanBatal: penolakan wajib beralasan dan tidak menyentuh stok; pembatalan hanya oleh pengaju.
func TestPostgresReturTolakDanBatal(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "TA1", time.Now().AddDate(1, 0, 0), 20)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10))

	r1 := l.mustAjukan(rid, kfa, 4)
	if _, err := l.s.TolakRetur(l.ctx, r1.ID, "  ", "Apt", l.apt); !errors.Is(err, apotek.ErrReturCatatan) {
		t.Errorf("tolak tanpa alasan = %v, want ErrReturCatatan", err)
	}
	if _, err := l.s.TolakRetur(l.ctx, r1.ID, "obat tidak dibawa", "Apt", l.perawat); !errors.Is(err, apotek.ErrReturPeran) {
		t.Errorf("perawat menolak = %v, want ErrReturPeran", err)
	}
	ditolak, err := l.s.TolakRetur(l.ctx, r1.ID, "obat tidak dibawa kembali", "Apt Penolak", l.apt)
	if err != nil || ditolak.Status != apotek.ReturDitolak || ditolak.CatatanPutus != "obat tidak dibawa kembali" || ditolak.DiputusOlehID != l.apt.UserID {
		t.Fatalf("TolakRetur = %+v, %v", ditolak, err)
	}
	if j, _ := l.s.JatahRetur(l.ctx, l.unit, rid, "O1"); j[0].Diajukan != 0 || j[0].Sisa() != 10 {
		t.Errorf("penolakan harus melepas jatah: %+v", j)
	}
	if l.stokDB(a) != 10 {
		t.Errorf("stok berubah karena penolakan: %d", l.stokDB(a))
	}

	r2 := l.mustAjukan(rid, kfa, 4)
	if _, err := l.s.BatalkanRetur(l.ctx, r2.ID, "Ns. Lain", l.perawat2); !errors.Is(err, apotek.ErrReturBatalPengaju) {
		t.Errorf("batal oleh perawat lain = %v, want ErrReturBatalPengaju", err)
	}
	if _, err := l.s.BatalkanRetur(l.ctx, r2.ID, "Apt", l.apt); !errors.Is(err, apotek.ErrReturPeran) {
		t.Errorf("apoteker membatalkan = %v, want ErrReturPeran", err)
	}
	lain := l.perawat
	lain.FacilityID = l.lain
	if _, err := l.s.BatalkanRetur(l.ctx, r2.ID, "Ns. Pengaju", lain); !errors.Is(err, apotek.ErrReturTidakAda) {
		t.Errorf("batal lintas Puskesmas oleh akun yang sama = %v, want ErrReturTidakAda", err)
	}
	batal, err := l.s.BatalkanRetur(l.ctx, r2.ID, "Ns. Pengaju", l.perawat)
	if err != nil || batal.Status != apotek.ReturBatal || batal.DiputusOlehID != l.perawat.UserID || batal.DiputusPeran != "perawat" {
		t.Fatalf("BatalkanRetur = %+v, %v", batal, err)
	}
	if _, err := l.s.BatalkanRetur(l.ctx, r2.ID, "Ns. Pengaju", l.perawat); !errors.Is(err, apotek.ErrReturSelesai) {
		t.Errorf("batal dua kali = %v, want ErrReturSelesai", err)
	}
	if _, err := l.s.TerimaRetur(l.ctx, r2.ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt); !errors.Is(err, apotek.ErrReturSelesai) {
		t.Errorf("terima setelah batal = %v, want ErrReturSelesai", err)
	}
	if l.stokDB(a) != 10 {
		t.Errorf("stok berubah: %d", l.stokDB(a))
	}
}

// TestPostgresReturPeranUnitDanJendela: jalur gagal. Peran salah, akun tanpa identitas, lintas Puskesmas, permintaan belum
// diserahkan, jendela 7 hari pasca-pulang, racikan, dan jumlah berlebih.
func TestPostgresReturPeranUnitDanJendela(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "PA1", time.Now().AddDate(1, 0, 0), 30)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10))
	isian := apotek.IsianRetur{RawatID: rid, PermintaanID: "O1", AlasanKode: "PASIEN_PULANG", Alasan: "Sisa obat saat pulang",
		Baris: []apotek.IsianBarisRetur{{KFA: kfa, Jumlah: 2}}}

	for nama, c := range map[string]struct {
		oleh audit.Pelaku
		want error
	}{
		"dokter":       {l.dokter, apotek.ErrReturPeran},
		"apoteker":     {l.apt, apotek.ErrReturPeran},
		"tanpa akun":   {audit.Pelaku{Peran: "perawat", FacilityID: l.unit}, apotek.ErrReturPelaku},
		"tanpa unit":   {audit.Pelaku{UserID: "u", Peran: "perawat"}, apotek.ErrReturPelaku},
		"unit lain":    {audit.Pelaku{UserID: "u-x", Peran: "perawat", FacilityID: l.lain}, apotek.ErrReturRawatTidak},
		"bidan diizin": {l.bidan, nil},
	} {
		if _, err := l.s.AjukanRetur(l.ctx, isian, "Ns. Uji", c.oleh); (c.want == nil && err != nil) || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: AjukanRetur = %v, want %v", nama, err, c.want)
		}
	}
	if _, err := l.s.AjukanRetur(l.ctx, isian, "  ", l.perawat); !errors.Is(err, apotek.ErrReturPelaku) {
		t.Errorf("tanpa nama = %v, want ErrReturPelaku", err)
	}
	// Permintaan belum diserahkan dan rawat yang tidak ada.
	l.rawat.set(ranap.Rawat{ID: "R-MENUNGGU", Unit: l.unit, PermintaanObat: []ranap.PermintaanObat{{ID: "O1", Status: ranap.ObatMenunggu}}})
	x := isian
	x.RawatID = "R-MENUNGGU"
	if _, err := l.s.AjukanRetur(l.ctx, x, "Ns", l.perawat); !errors.Is(err, apotek.ErrReturBelumDiserahkan) {
		t.Errorf("permintaan menunggu = %v, want ErrReturBelumDiserahkan", err)
	}
	x.RawatID = "R-GAIB"
	if _, err := l.s.AjukanRetur(l.ctx, x, "Ns", l.perawat); !errors.Is(err, apotek.ErrReturRawatTidak) {
		t.Errorf("rawat tidak ada = %v, want ErrReturRawatTidak", err)
	}
	x = isian
	x.PermintaanID = "O9"
	if _, err := l.s.AjukanRetur(l.ctx, x, "Ns", l.perawat); !errors.Is(err, apotek.ErrReturBelumDiserahkan) {
		t.Errorf("permintaan tidak ada = %v, want ErrReturBelumDiserahkan", err)
	}
	// Isian tidak sah.
	for nama, m := range map[string]func(*apotek.IsianRetur){
		"alasan kode asing": func(i *apotek.IsianRetur) { i.AlasanKode = "SEMBARANG" },
		"alasan pendek":     func(i *apotek.IsianRetur) { i.Alasan = "ab" },
		"tanpa baris":       func(i *apotek.IsianRetur) { i.Baris = nil },
		"jumlah nol":        func(i *apotek.IsianRetur) { i.Baris = []apotek.IsianBarisRetur{{KFA: kfa, Jumlah: 0}} },
		"kfa kembar": func(i *apotek.IsianRetur) {
			i.Baris = []apotek.IsianBarisRetur{{KFA: kfa, Jumlah: 1}, {KFA: kfa, Jumlah: 1}}
		},
		"kfa tak diserahkan": func(i *apotek.IsianRetur) { i.Baris = []apotek.IsianBarisRetur{{KFA: "00000000", Jumlah: 1}} },
		"melebihi serah":     func(i *apotek.IsianRetur) { i.Baris = []apotek.IsianBarisRetur{{KFA: kfa, Jumlah: 11}} },
	} {
		y := isian
		y.Baris = append([]apotek.IsianBarisRetur(nil), isian.Baris...)
		m(&y)
		if _, err := l.s.AjukanRetur(l.ctx, y, "Ns", l.perawat); err == nil {
			t.Errorf("%s: pengajuan tidak sah diterima", nama)
		}
	}

	// Jendela 7 hari setelah pulang (WIB): pulang 9 Mar 23.30 WIB, terbuka sampai 16 Mar 23.59.59 WIB.
	pulang := time.Date(2026, 3, 9, 23, 30, 0, 0, loket.WIB)
	r, _ := l.rawat.Get(rid)
	r.Pulang = &ranap.Pulang{Waktu: pulang}
	l.rawat.set(r)
	saat := l.s.Now
	t.Cleanup(func() { l.s.Now = saat })
	l.s.Now = func() time.Time { return time.Date(2026, 3, 16, 23, 59, 59, 0, loket.WIB) }
	if _, err := l.s.AjukanRetur(l.ctx, isian, "Ns", l.perawat); err != nil {
		t.Errorf("hari ke-7 pukul 23.59 WIB masih boleh: %v", err)
	}
	l.s.Now = func() time.Time { return time.Date(2026, 3, 17, 0, 0, 0, 0, loket.WIB) }
	if _, err := l.s.AjukanRetur(l.ctx, isian, "Ns", l.perawat); !errors.Is(err, apotek.ErrReturJendela) {
		t.Errorf("hari ke-8 = %v, want ErrReturJendela", err)
	}
	// Penerimaan atas pengajuan yang sudah masuk tetap boleh setelah jendela tertutup.
	antre, _ := l.s.ReturMenunggu(l.ctx, l.unit)
	if len(antre) == 0 {
		t.Fatal("seharusnya ada pengajuan menunggu")
	}
	if _, err := l.s.TerimaRetur(l.ctx, antre[0].ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt); err != nil {
		t.Errorf("terima setelah jendela tertutup: %v", err)
	}
}

// TestPostgresReturRacikanTebusLuarDikecualikan: racikan, bahan racikan, dan obat tebus luar tidak dapat diretur.
func TestPostgresReturRacikanTebusLuarDikecualikan(t *testing.T) {
	l := siapRetur(t)
	a := l.batch("A1", "Obat A", "XA1", time.Now().AddDate(1, 0, 0), 20)
	b := l.batch("B1", "Bahan B", "XB1", time.Now().AddDate(1, 0, 0), 20)
	l.seq++
	rid := fmt.Sprintf("R-UJI%d", l.seq)
	l.rawat.set(ranap.Rawat{ID: rid, Unit: l.unit, PermintaanObat: []ranap.PermintaanObat{{ID: "O1", Status: ranap.ObatDiserahkan}}})
	p := apotek.Penyerahan{VID: ranap.KunciSerah(rid, "O1"), Unit: l.unit, Waktu: time.Now(), OlehID: "u", OlehNama: "Apt", OlehPeran: apotek.PeranApotek, Penerima: "X",
		Baris: []apotek.BarisSerah{
			{KFA: "A1", Nama: "Obat A", Diminta: 5, Diberi: 5, Alokasi: []apotek.Alokasi{{BatchID: a, Batch: "XA1", Jumlah: 5}}},
			{Nama: "Racikan", Diminta: 1, Diberi: 1, Racikan: true},
			{KFA: "B1", Nama: "Bahan B", Diminta: 3, Diberi: 3, BahanRacik: true, Alokasi: []apotek.Alokasi{{BatchID: b, Batch: "XB1", Jumlah: 3}}},
			{KFA: "C1", Nama: "Tebus Luar", Diminta: 2, TebusLuar: true},
		}}
	if err := l.pg.Serahkan(l.ctx, p, time.Now()); err != nil {
		t.Fatal(err)
	}
	jatah, err := l.s.JatahRetur(l.ctx, l.unit, rid, "O1")
	if err != nil || len(jatah) != 1 || jatah[0].KFA != "A1" || jatah[0].Diserahkan != 5 {
		t.Fatalf("JatahRetur = %+v, %v; want hanya A1 x5", jatah, err)
	}
	for _, kfa := range []string{"B1", "C1", ""} {
		if _, err := l.ajukan(rid, kfa, 1); err == nil {
			t.Errorf("retur %q (racikan/bahan/tebus luar) diterima", kfa)
		}
	}
	if _, err := l.ajukan(rid, "A1", 5); err != nil {
		t.Errorf("retur obat biasa: %v", err)
	}
}

// TestPostgresReturBatasJumlahBersamaan: klik serentak tidak pernah melebihi jumlah yang diserahkan, dan penerimaan sebagian
// melepas sisa jatah.
func TestPostgresReturBatasJumlahBersamaan(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "CA1", time.Now().AddDate(1, 0, 0), 30)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10))

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, lebih := 0, 0
	start := make(chan struct{})
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := l.ajukan(rid, kfa, 3)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, apotek.ErrReturMelebihi), errors.Is(err, apotek.ErrStokBerubah):
				lebih++
			default:
				t.Errorf("galat tak terduga: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	j, _ := l.s.JatahRetur(l.ctx, l.unit, rid, "O1")
	if ok != 3 || j[0].Diajukan != 9 || j[0].Sisa() != 1 {
		t.Errorf("12 klik serentak x3 dari 10: berhasil %d (want 3), diajukan %d (want 9), ditolak %d", ok, j[0].Diajukan, lebih)
	}
	if _, err := l.ajukan(rid, kfa, 2); !errors.Is(err, apotek.ErrReturMelebihi) {
		t.Errorf("melebihi sisa 1 = %v, want ErrReturMelebihi", err)
	}

	// Penerimaan sebagian: 3 diajukan, hanya 1 diterima fisik; sisa jatah = 10 - 6 (diajukan lain) - 1 = 3.
	antre, _ := l.s.ReturMenunggu(l.ctx, l.unit)
	if _, err := l.s.TerimaRetur(l.ctx, antre[0].ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt); err != nil {
		t.Fatal(err)
	}
	j, _ = l.s.JatahRetur(l.ctx, l.unit, rid, "O1")
	if j[0].Diterima != 1 || j[0].Diajukan != 6 || j[0].Sisa() != 3 {
		t.Errorf("jatah setelah terima sebagian = %+v, want diterima 1, diajukan 6, sisa 3", j[0])
	}
	// Terima melebihi yang diajukan ditolak utuh.
	if _, err := l.s.TerimaRetur(l.ctx, antre[1].ID, []apotek.IsianTerima{{StokID: a, Jumlah: 4, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt); !errors.Is(err, apotek.ErrReturLebihAjuan) {
		t.Errorf("terima 4 dari ajuan 3 = %v, want ErrReturLebihAjuan", err)
	}
	if l.stokDB(a) != 21 {
		t.Errorf("stok DB = %d, want 21 (20 + 1 kembali; penolakan tidak mengubah)", l.stokDB(a))
	}
}

// TestPostgresReturBatasPerBatch: jumlah diterima per batch tidak melebihi alokasi batch itu pada penyerahan, dan batch di luar
// penyerahan atau milik Puskesmas lain ditolak.
func TestPostgresReturBatasPerBatch(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "BA1", time.Now().AddDate(0, 1, 0), 6)
	b := l.batch(kfa, "Paracetamol 500 mg", "BB1", time.Now().AddDate(1, 0, 0), 50)
	c := l.batch(kfa, "Paracetamol 500 mg", "BC1", time.Now().AddDate(2, 0, 0), 50) // tidak dipakai penyerahan
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10))                    // A 6, B 4
	r := l.mustAjukan(rid, kfa, 10)
	cases := map[string]struct {
		terima []apotek.IsianTerima
		want   error
	}{
		"7 dari batch A (alokasi 6)":    {[]apotek.IsianTerima{{StokID: a, Jumlah: 7, Kondisi: apotek.KondisiLayak}}, apotek.ErrReturBatchMelebihi},
		"A 4 layak + A 3 rusak":         {[]apotek.IsianTerima{{StokID: a, Jumlah: 4, Kondisi: apotek.KondisiLayak}, {StokID: a, Jumlah: 3, Kondisi: apotek.KondisiRusak}}, apotek.ErrReturBatchMelebihi},
		"batch di luar penyerahan":      {[]apotek.IsianTerima{{StokID: c, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, apotek.ErrReturBatchMelebihi},
		"batch tidak ada":               {[]apotek.IsianTerima{{StokID: 999999, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, apotek.ErrReturBatchTidak},
		"kondisi kedaluwarsa dari user": {[]apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiKedaluwarsa}}, apotek.ErrReturKondisi},
		"jumlah nol":                    {[]apotek.IsianTerima{{StokID: a, Jumlah: 0, Kondisi: apotek.KondisiLayak}}, apotek.ErrReturIsian},
		"tanpa baris":                   {nil, apotek.ErrReturKosong},
		"baris ganda":                   {[]apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}, {StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, apotek.ErrReturIsian},
	}
	for nama, c := range cases {
		if _, err := l.s.TerimaRetur(l.ctx, r.ID, c.terima, "", "Apt", l.apt); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", nama, err, c.want)
		}
	}
	// Retur Puskesmas lain tidak terlihat dan stok Puskesmas lain tidak dapat dipakai.
	lain := l.apt
	lain.FacilityID = l.lain
	if _, err := l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt", lain); !errors.Is(err, apotek.ErrReturTidakAda) {
		t.Errorf("terima lintas Puskesmas = %v, want ErrReturTidakAda", err)
	}
	if l.stokDB(a) != 0 || l.stokDB(b) != 46 || l.stokDB(c) != 50 {
		t.Errorf("penolakan mengubah stok: A=%d B=%d C=%d", l.stokDB(a), l.stokDB(b), l.stokDB(c))
	}
	if n := l.jumlahMutasi(apotek.JenisMasukRetur); n != 0 {
		t.Errorf("mutasi retur tersisa dari transaksi gagal: %d", n)
	}
	// Tepat sesuai alokasi berhasil.
	if _, err := l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: a, Jumlah: 6, Kondisi: apotek.KondisiLayak}, {StokID: b, Jumlah: 4, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt); err != nil {
		t.Fatalf("terima sesuai alokasi: %v", err)
	}
	if l.stokDB(a) != 6 || l.stokDB(b) != 50 {
		t.Errorf("stok = A %d B %d, want 6 dan 50", l.stokDB(a), l.stokDB(b))
	}
}

// TestPostgresReturPemisahanTugas: akun yang mengajukan tidak dapat menerima atau menolak sendiri, walau memegang peran apoteker
// di sesi lain. Database menolak juga bila aplikasi lalai.
func TestPostgresReturPemisahanTugas(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "SD1", time.Now().AddDate(1, 0, 0), 20)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10))
	// Satu akun multi-peran: mengajukan sebagai perawat lalu mencoba memutuskan sebagai apoteker.
	ganda := audit.Pelaku{UserID: l.perawat.UserID, Username: "ganda", Peran: apotek.PeranApotek, FacilityID: l.unit}
	r := l.mustAjukan(rid, kfa, 3)
	if _, err := l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Ganda", ganda); !errors.Is(err, apotek.ErrReturSendiri) {
		t.Errorf("terima sendiri = %v, want ErrReturSendiri", err)
	}
	if _, err := l.s.TolakRetur(l.ctx, r.ID, "tidak dibawa kembali", "Ganda", ganda); !errors.Is(err, apotek.ErrReturSendiri) {
		t.Errorf("tolak sendiri = %v, want ErrReturSendiri", err)
	}
	// Lapisan database: perpindahan langsung oleh pengaju ditolak CHECK.
	_, err := l.pool.Exec(l.ctx, `UPDATE retur_obat_ranap SET status = 'DITOLAK', diputus_oleh_id = diajukan_oleh_id, diputus_oleh = 'X',
		diputus_peran = 'apoteker_unit', catatan_putus = 'tolak sendiri' WHERE id = $1`, r.ID)
	if pe := galatPG(err); pe == nil || pe.ConstraintName != "retur_obat_ranap_pisah_tugas" {
		t.Errorf("DB tolak sendiri = %v, want retur_obat_ranap_pisah_tugas", err)
	}
	_, err = l.pool.Exec(l.ctx, `UPDATE retur_obat_ranap SET status = 'BATAL', diputus_oleh_id = 'orang-lain', diputus_oleh = 'X',
		diputus_peran = 'perawat' WHERE id = $1`, r.ID)
	if pe := galatPG(err); pe == nil || pe.ConstraintName != "retur_obat_ranap_batal_pengaju" {
		t.Errorf("DB batal oleh bukan pengaju = %v, want retur_obat_ranap_batal_pengaju", err)
	}
}

// TestPostgresReturBatalVsTerimaSerentak: pembatalan dan penerimaan serentak pada retur yang sama berjalan di bawah kunci
// penyerahan yang sama, jadi tepat satu yang menang dan stok mengikuti pemenangnya.
func TestPostgresReturBatalVsTerimaSerentak(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "BT1", time.Now().AddDate(1, 0, 0), 200)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 100))
	stok := l.stokDB(a)
	menangTerima, menangBatal := 0, 0
	for i := range 30 {
		r := l.mustAjukan(rid, kfa, 1)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var errT, errB, errT2 error
		wg.Add(3)
		go func() {
			defer wg.Done()
			<-start
			_, errT = l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt 1", l.apt)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, errT2 = l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt 2", l.apt2)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, errB = l.s.BatalkanRetur(l.ctx, r.ID, "Ns. Pengaju", l.perawat)
		}()
		close(start)
		wg.Wait()
		menang := 0
		for _, e := range []error{errT, errT2, errB} {
			switch {
			case e == nil:
				menang++
			case errors.Is(e, apotek.ErrReturSelesai):
			default:
				t.Fatalf("putaran %d: galat tak terduga %v", i, e)
			}
		}
		if menang != 1 {
			t.Fatalf("putaran %d: %d pemenang (terima %v, terima2 %v, batal %v), want tepat 1", i, menang, errT, errT2, errB)
		}
		akhir, err := l.s.BacaRetur(l.ctx, l.unit, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		switch akhir.Status {
		case apotek.ReturDiterima:
			menangTerima++
			stok++
			if len(akhir.Terima) != 1 {
				t.Fatalf("putaran %d: penerimaan ganda %d baris", i, len(akhir.Terima))
			}
			if (errT == nil && akhir.DiputusOlehID != l.apt.UserID) || (errT2 == nil && akhir.DiputusOlehID != l.apt2.UserID) {
				t.Errorf("putaran %d: pemutus %s tidak cocok dengan pemenang", i, akhir.DiputusOlehID)
			}
		case apotek.ReturBatal:
			menangBatal++
			if len(akhir.Terima) != 0 {
				t.Fatalf("putaran %d: retur BATAL punya baris penerimaan", i)
			}
		default:
			t.Fatalf("putaran %d: status akhir %s", i, akhir.Status)
		}
		if got := l.stokDB(a); got != stok {
			t.Fatalf("putaran %d: stok DB %d, want %d (status %s)", i, got, stok, akhir.Status)
		}
		if got := l.stokCache(a); got != stok {
			t.Fatalf("putaran %d: stok memori %d, want %d", i, got, stok)
		}
	}
	if n := l.jumlahMutasi(apotek.JenisMasukRetur); n != menangTerima {
		t.Errorf("mutasi MASUK_RETUR = %d, want %d", n, menangTerima)
	}
	t.Logf("30 putaran: terima menang %d, batal menang %d", menangTerima, menangBatal)
}

// TestPostgresReturKedaluwarsaWIB: batch yang sudah lewat ED menurut tanggal WIB database tidak pernah menambah stok; batch
// yang ED-nya hari ini (WIB) masih layak. Batas hari diuji pada fungsi database dengan jam yang ditentukan.
func TestPostgresReturKedaluwarsaWIB(t *testing.T) {
	l := siapRetur(t)
	for _, c := range []struct {
		ed    string
		saat  string
		wantK bool
	}{
		{"2026-03-09", "2026-03-09 16:59:59+00", false}, // 23.59.59 WIB 9 Mar: hari ED, belum kedaluwarsa
		{"2026-03-09", "2026-03-09 17:00:00+00", true},  // 00.00 WIB 10 Mar
		{"2026-03-09", "2026-03-09 00:00:00+00", false},
		{"2026-03-10", "2026-03-09 17:00:00+00", false},
	} {
		var got bool
		if err := l.pool.QueryRow(l.ctx, `SELECT retur_obat_ranap_kedaluwarsa($1::date, $2::timestamptz)`, c.ed, c.saat).Scan(&got); err != nil || got != c.wantK {
			t.Errorf("kedaluwarsa(%s, %s) = %v %v, want %v", c.ed, c.saat, got, err, c.wantK)
		}
	}

	const kfa = "92001267"
	hari := l.batch(kfa, "Paracetamol 500 mg", "ED0", hariIni(), 10) // ED hari ini WIB: belum kedaluwarsa
	lewat := l.batch(kfa, "Paracetamol 500 mg", "ED1", hariIni().AddDate(0, 0, 40), 10)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 20)) // FEFO: hari 10, lewat 10
	if l.stokDB(hari) != 0 || l.stokDB(lewat) != 0 {
		t.Fatalf("stok setelah serah = %d dan %d, want 0 dan 0", l.stokDB(hari), l.stokDB(lewat))
	}
	// Batch kedua dibuat kedaluwarsa kemarin (WIB) setelah diserahkan.
	kemarin := hariIni().AddDate(0, 0, -1)
	if _, err := l.pool.Exec(l.ctx, `UPDATE stok_obat SET ed = $1 WHERE id = $2`, kemarin, lewat); err != nil {
		t.Fatal(err)
	}
	r := l.mustAjukan(rid, kfa, 8)
	hasil, err := l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: hari, Jumlah: 5, Kondisi: apotek.KondisiLayak},
		{StokID: lewat, Jumlah: 3, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt)
	if err != nil {
		t.Fatal(err)
	}
	kond := map[int64]string{}
	for _, x := range hasil.Terima {
		kond[x.StokID] = x.Kondisi
		if x.KondisiInput != apotek.KondisiLayak {
			t.Errorf("penilaian apoteker harus tersimpan apa adanya: %+v", x)
		}
	}
	if kond[hari] != apotek.KondisiLayak || kond[lewat] != apotek.KondisiKedaluwarsa {
		t.Errorf("kondisi akhir = %v, want hari ini LAYAK dan kemarin KEDALUWARSA", kond)
	}
	if l.stokDB(hari) != 5 || l.stokDB(lewat) != 0 || l.stokCache(hari) != 5 || l.stokCache(lewat) != 0 {
		t.Errorf("stok: hari DB %d/memori %d, lewat DB %d/memori %d; want 5/5 dan 0/0", l.stokDB(hari), l.stokCache(hari), l.stokDB(lewat), l.stokCache(lewat))
	}
	if layak, _ := l.s.ReturLayakRawat(l.ctx, l.unit, rid); len(layak) != 1 || layak[0].Jumlah != 5 {
		t.Errorf("yang kedaluwarsa tidak boleh terhitung layak: %+v", layak)
	}
	if tl, _ := l.s.ReturTidakLayak(l.ctx, l.unit, 0, 50); len(tl) != 1 || tl[0].Kondisi != apotek.KondisiKedaluwarsa || tl[0].Jumlah != 3 {
		t.Errorf("daftar tidak layak = %+v, want 3 KEDALUWARSA", tl)
	}
}

// TestPostgresReturBatchHabisKembaliKeFEFO: batch yang sempat habis (jumlah 0) kembali ke urutan FEFO, di memori maupun setelah
// muat ulang dari database, begitu stoknya bertambah lewat retur layak.
func TestPostgresReturBatchHabisKembaliKeFEFO(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	dekat := l.batch(kfa, "Paracetamol 500 mg", "F1", time.Now().AddDate(0, 0, 20), 5)
	jauh := l.batch(kfa, "Paracetamol 500 mg", "F2", time.Now().AddDate(1, 0, 0), 50)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 5)) // menghabiskan batch dekat
	if l.stokDB(dekat) != 0 {
		t.Fatalf("batch dekat seharusnya habis: %d", l.stokDB(dekat))
	}
	tanpa := l.s.Rencana(l.unit, []rajal.Resep{resepUji(kfa, "Paracetamol 500 mg", 3)})
	if len(tanpa) != 1 || len(tanpa[0].Alokasi) != 1 || tanpa[0].Alokasi[0].BatchID != jauh {
		t.Fatalf("sebelum retur FEFO harus memakai batch jauh: %+v", tanpa)
	}
	r := l.mustAjukan(rid, kfa, 2)
	if _, err := l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: dekat, Jumlah: 2, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt); err != nil {
		t.Fatal(err)
	}
	cek := func(s *apotek.Store, nama string) {
		t.Helper()
		rencana := s.Rencana(l.unit, []rajal.Resep{resepUji(kfa, "Paracetamol 500 mg", 3)})
		al := rencana[0].Alokasi
		if len(al) != 2 || al[0].BatchID != dekat || al[0].Jumlah != 2 || al[1].BatchID != jauh || al[1].Jumlah != 1 {
			t.Errorf("%s: FEFO setelah retur = %+v, want batch dekat 2 lalu batch jauh 1", nama, al)
		}
	}
	cek(l.s, "memori")
	baru := store(t)
	if err := baru.PakaiPenyimpan(l.ctx, l.pg, false); err != nil {
		t.Fatal(err)
	}
	cek(baru, "muat ulang")
	// Penyerahan berikutnya benar-benar memotong batch dekat lagi.
	l.seq++
	rid2 := fmt.Sprintf("R-UJI%d", l.seq)
	l.rawat.set(ranap.Rawat{ID: rid2, Unit: l.unit, PermintaanObat: []ranap.PermintaanObat{{ID: "O1", Status: ranap.ObatDiserahkan}}})
	if _, err := l.s.Serahkan(l.ctx, apotek.Permintaan{Unit: l.unit, VID: ranap.KunciSerah(rid2, "O1"), VisitedAt: time.Now(), Resep: []rajal.Resep{resepUji(kfa, "Paracetamol 500 mg", 3)},
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Ns", Nama: "Apt", Peran: apotek.PeranApotek}, l.apt); err != nil {
		t.Fatal(err)
	}
	if l.stokDB(dekat) != 0 || l.stokDB(jauh) != 49 {
		t.Errorf("setelah serah ulang: dekat %d jauh %d, want 0 dan 49", l.stokDB(dekat), l.stokDB(jauh))
	}
}

// TestPostgresReturLPLPOLintasBulan: penyerahan 31 Jan dan retur layak 2 Feb. Rekap mutasi dan pemakaian dari database tetap
// seimbang di kedua bulan dan jumlah pemakaian dua bulan sama dengan pemakaian rentang gabungan.
func TestPostgresReturLPLPOLintasBulan(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	wib := func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, loket.WIB) }
	id, err := l.pg.TambahStok(l.ctx, apotek.Batch{Unit: l.unit, KFA: kfa, Nama: "Paracetamol 500 mg", Batch: "LP1", ED: time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC), Jumlah: 114})
	if err != nil {
		t.Fatal(err)
	}
	// 100 masuk 10 Jan, -10 serah 31 Jan 23.00 WIB, +4 retur 2 Feb, +20 masuk 5 Feb; stok sekarang 114.
	for _, m := range []struct {
		jenis string
		jml   int
		waktu time.Time
	}{
		{apotek.JenisMasuk, 100, wib(time.January, 10, 9)},
		{apotek.JenisKeluarResep, -10, wib(time.January, 31, 23)},
		{apotek.JenisMasukRetur, 4, wib(time.February, 2, 8)},
		{apotek.JenisMasuk, 20, wib(time.February, 5, 9)},
	} {
		if _, err := l.pool.Exec(l.ctx, `INSERT INTO mutasi_stok (stok_id, facility_id, encounter_id, jumlah, jenis, oleh, waktu) VALUES ($1, $2, 'R-X/O1', $3, $4, 'uji', $5)`,
			id, l.unit, m.jml, m.jenis, m.waktu); err != nil {
			t.Fatalf("mutasi %s: %v", m.jenis, err)
		}
	}
	baru := store(t)
	if err := baru.PakaiPenyimpan(l.ctx, l.pg, false); err != nil {
		t.Fatal(err)
	}
	jan, err := baru.LPLPO(l.ctx, l.unit, wib(time.January, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	feb, err := baru.LPLPO(l.ctx, l.unit, wib(time.February, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(jan.Baris) != 1 || len(feb.Baris) != 1 {
		t.Fatalf("baris LPLPO = %d dan %d", len(jan.Baris), len(feb.Baris))
	}
	j, f := jan.Baris[0], feb.Baris[0]
	if j.Awal != 0 || j.Terima != 100 || j.Pakai != 10 || j.Sisa != 90 {
		t.Errorf("Januari = %+v, want awal 0, terima 100, pakai 10, sisa 90", j)
	}
	if f.Awal != 90 || f.Terima != 20 || f.Pakai != -4 || f.Sisa != 114 {
		t.Errorf("Februari = %+v, want awal 90, terima 20, pakai -4, sisa 114", f)
	}
	for nama, b := range map[string]apotek.BarisLPLPO{"Januari": j, "Februari": f} {
		if got := b.Awal + b.Terima - b.Pakai - b.Rusak + b.Koreksi; got != b.Sisa {
			t.Errorf("%s: rumus tidak seimbang, %d != sisa %d", nama, got, b.Sisa)
		}
	}
	// RekapPemakaian: Jan 10 + Feb -4 = rentang gabungan 6.
	pakai := func(dari, sampai time.Time) int {
		p, err := l.pg.RekapPemakaian(l.ctx, l.unit, dari, sampai)
		if err != nil {
			t.Fatal(err)
		}
		if len(p) == 0 {
			return 0
		}
		return p[0].Jumlah
	}
	pj := pakai(wib(time.January, 1, 0), wib(time.February, 1, 0).Add(-time.Second))
	pf := pakai(wib(time.February, 1, 0), wib(time.March, 1, 0).Add(-time.Second))
	pg := pakai(wib(time.January, 1, 0), wib(time.March, 1, 0).Add(-time.Second))
	if pj != 10 || pf != -4 || pj+pf != pg || pg != 6 {
		t.Errorf("pemakaian Jan %d, Feb %d, gabungan %d; want 10, -4, 6 (jumlah dua bulan = gabungan)", pj, pf, pg)
	}
}

// TestPostgresReturPenjagaDatabase: lapisan database menolak penulis yang melewati aplikasi.
func TestPostgresReturPenjagaDatabase(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "DB1", time.Now().AddDate(1, 0, 0), 20)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10))
	kunci := ranap.KunciSerah(rid, "O1")
	tambahHeader := `INSERT INTO retur_obat_ranap (facility_id, rawat_id, permintaan_id, kunci_serah, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh, diajukan_peran)
		VALUES ($1, $2, 'O1', $3, 'LAINNYA', 'uji penjaga', 'u-prw-9', 'Prw', 'perawat') RETURNING id`

	// 1. Melebihi jumlah diserahkan: ditolak saat COMMIT (constraint trigger deferred).
	tx, err := l.pool.Begin(l.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var rid1 int64
	if err := tx.QueryRow(l.ctx, tambahHeader, l.unit, rid, kunci).Scan(&rid1); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(l.ctx, `INSERT INTO retur_obat_ranap_baris (retur_id, kfa_kode, nama, jumlah) VALUES ($1, $2, 'Paracetamol', 11)`, rid1, kfa); err != nil {
		t.Fatal(err)
	}
	if pe := galatPG(tx.Commit(l.ctx)); pe == nil || pe.ConstraintName != "retur_obat_ranap_melebihi_serah" {
		t.Errorf("11 dari 10 lewat SQL mentah: %v, want retur_obat_ranap_melebihi_serah saat commit", pe)
	}

	// 2. Retur sah untuk pengujian berikutnya.
	var rid2 int64
	if err := l.pool.QueryRow(l.ctx, tambahHeader, l.unit, rid, kunci).Scan(&rid2); err != nil {
		t.Fatal(err)
	}
	if _, err := l.pool.Exec(l.ctx, `INSERT INTO retur_obat_ranap_baris (retur_id, kfa_kode, nama, jumlah) VALUES ($1, $2, 'Paracetamol', 5)`, rid2, kfa); err != nil {
		t.Fatal(err)
	}
	gagal := func(nama, sql string, args ...any) {
		t.Helper()
		if _, err := l.pool.Exec(l.ctx, sql, args...); err == nil {
			t.Errorf("%s: seharusnya ditolak database", nama)
		}
	}
	gagal("hapus retur", `DELETE FROM retur_obat_ranap WHERE id = $1`, rid2)
	gagal("kosongkan retur", `TRUNCATE retur_obat_ranap CASCADE`)
	gagal("ubah baris", `UPDATE retur_obat_ranap_baris SET jumlah = 1 WHERE retur_id = $1`, rid2)
	gagal("hapus baris", `DELETE FROM retur_obat_ranap_baris WHERE retur_id = $1`, rid2)
	gagal("buka langsung DITERIMA", `INSERT INTO retur_obat_ranap (facility_id, rawat_id, permintaan_id, kunci_serah, status, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh, diajukan_peran)
		VALUES ($1, $2, 'O1', $3, 'DITERIMA', 'LAINNYA', 'uji penjaga', 'u', 'P', 'perawat')`, l.unit, rid, kunci)
	gagal("kunci_serah tidak cocok", `INSERT INTO retur_obat_ranap (facility_id, rawat_id, permintaan_id, kunci_serah, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh, diajukan_peran)
		VALUES ($1, $2, 'O1', 'lain/O1', 'LAINNYA', 'uji penjaga', 'u', 'P', 'perawat')`, l.unit, rid)
	gagal("peran pengaju dokter", `INSERT INTO retur_obat_ranap (facility_id, rawat_id, permintaan_id, kunci_serah, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh, diajukan_peran)
		VALUES ($1, $2, 'O1', $3, 'LAINNYA', 'uji penjaga', 'u', 'P', 'dokter')`, l.unit, rid, kunci)
	gagal("diterima tanpa baris penerimaan", `UPDATE retur_obat_ranap SET status = 'DITERIMA', diputus_oleh_id = 'u-apt-9', diputus_oleh = 'A', diputus_peran = 'apoteker_unit' WHERE id = $1`, rid2)
	gagal("ubah alasan pengajuan", `UPDATE retur_obat_ranap SET alasan = 'diganti diam-diam' WHERE id = $1`, rid2)
	gagal("mutasi retur negatif", `INSERT INTO mutasi_stok (stok_id, facility_id, encounter_id, jumlah, jenis, oleh) VALUES ($1, $2, 'R/O1', -1, 'MASUK_RETUR', 'x')`, a, l.unit)
	gagal("mutasi retur tanpa penyerahan asal", `INSERT INTO mutasi_stok (stok_id, facility_id, jumlah, jenis, oleh) VALUES ($1, $2, 1, 'MASUK_RETUR', 'x')`, a, l.unit)

	// 3. Penerimaan mentah: batch bukan stok Apotek Puskesmas ini ditolak; yatim (kepala tidak DITERIMA) ditolak saat commit.
	var asing int64
	if err := l.pool.QueryRow(l.ctx, `INSERT INTO stok_obat (facility_id, kfa_kode, nama, batch, ed, jumlah) VALUES ($1, $2, 'P', 'ASING', '2030-01-01', 5) RETURNING id`, l.lain, kfa).Scan(&asing); err != nil {
		t.Fatal(err)
	}
	gagal("batch Puskesmas lain", `INSERT INTO retur_obat_ranap_terima (retur_id, stok_id, jumlah, kondisi_input) VALUES ($1, $2, 1, 'LAYAK')`, rid2, asing)
	tx, err = l.pool.Begin(l.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(l.ctx, `INSERT INTO retur_obat_ranap_terima (retur_id, stok_id, jumlah, kondisi_input) VALUES ($1, $2, 1, 'LAYAK')`, rid2, a); err != nil {
		t.Fatal(err)
	}
	if pe := galatPG(tx.Commit(l.ctx)); pe == nil || pe.Code != "23000" {
		t.Errorf("baris penerimaan yatim: %v, want integrity_constraint_violation (23000) saat commit", pe)
	}
	// Setelah dibatalkan, penerimaan tidak boleh ditambah.
	if _, err := l.pool.Exec(l.ctx, `UPDATE retur_obat_ranap SET status = 'BATAL', diputus_oleh_id = 'u-prw-9', diputus_oleh = 'Prw', diputus_peran = 'perawat' WHERE id = $1`, rid2); err != nil {
		t.Fatalf("batal oleh pengaju lewat SQL: %v", err)
	}
	gagal("penerimaan pada retur BATAL", `INSERT INTO retur_obat_ranap_terima (retur_id, stok_id, jumlah, kondisi_input) VALUES ($1, $2, 1, 'LAYAK')`, rid2, a)
	gagal("ubah status akhir", `UPDATE retur_obat_ranap SET status = 'DIAJUKAN' WHERE id = $1`, rid2)
}

// TestPostgresReturTanpaSumberRawat memastikan Store tanpa SumberRawat menolak pengajuan (bukan panik).
func TestPostgresReturTanpaSumberRawat(t *testing.T) {
	l := siapRetur(t)
	l.s.SetRawat(nil)
	if _, err := l.ajukan("R-1", "92001267", 1); !errors.Is(err, apotek.ErrReturRawatTidak) {
		t.Errorf("tanpa sumber rawat = %v, want ErrReturRawatTidak", err)
	}
}

// TestPostgresReturTidakLayakBerhalaman: daftar pemusnahan berhalaman menurut retur (terbaru dulu), satu retur tidak pernah
// terpotong, dan tidak ada entri yang hilang diam-diam.
func TestPostgresReturTidakLayakBerhalaman(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	a := l.batch(kfa, "Paracetamol 500 mg", "PG1", time.Now().AddDate(1, 0, 0), 30)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10))
	var ids []int64
	for range 5 {
		r := l.mustAjukan(rid, kfa, 2)
		if _, err := l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: a, Jumlah: 1, Kondisi: apotek.KondisiRusak}, {StokID: a, Jumlah: 1, Kondisi: apotek.KondisiTerbuka}}, "", "Apt", l.apt); err != nil {
			t.Fatal(err)
		}
		ids = append([]int64{r.ID}, ids...) // terbaru dulu
	}
	var semua []int64
	sebelum := int64(0)
	for halaman := 0; halaman < 10; halaman++ {
		rows, err := l.s.ReturTidakLayak(l.ctx, l.unit, sebelum, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			break
		}
		per := map[int64]int{}
		for _, x := range rows {
			per[x.ReturID]++
			if sebelum == 0 || x.ReturID < sebelum {
				sebelum = x.ReturID
			}
		}
		if len(per) > 2 {
			t.Errorf("halaman %d memuat %d retur, batas 2", halaman, len(per))
		}
		for id, n := range per {
			if n != 2 {
				t.Errorf("retur %d terpotong: %d dari 2 baris", id, n)
			}
			semua = append(semua, id)
		}
	}
	if len(semua) != len(ids) {
		t.Fatalf("seluruh halaman memuat %d retur, want %d", len(semua), len(ids))
	}
	seen := map[int64]bool{}
	for _, id := range semua {
		if seen[id] {
			t.Errorf("retur %d muncul dua kali", id)
		}
		seen[id] = true
	}
	for _, id := range ids {
		if !seen[id] {
			t.Errorf("retur %d hilang dari daftar", id)
		}
	}
}

// TestPostgresReturTerimaVsSerahkanTanpaKebuntuan: penerimaan retur (mengunci batch menurut ED lalu ID) dan penyerahan obat dua
// jenis dengan urutan resep berlawanan tidak pernah saling mengunci dalam lingkaran. Batch obat pertama berID lebih kecil tetapi
// ED lebih jauh, jadi urutan baris resep dan urutan ED berlawanan.
func TestPostgresReturTerimaVsSerahkanTanpaKebuntuan(t *testing.T) {
	l := siapRetur(t)
	const k1, k2 = "92001267", "92001268"
	b1 := l.batch(k1, "Obat Satu", "KU1", time.Now().AddDate(0, 0, 300), 2000) // ID lebih kecil, ED jauh
	b2 := l.batch(k2, "Obat Dua", "KU2", time.Now().AddDate(0, 0, 50), 2000)   // ID lebih besar, ED dekat
	if b1 >= b2 {
		t.Fatalf("butuh ID batch 1 < ID batch 2, dapat %d dan %d", b1, b2)
	}
	const putaran = 150
	rid := l.rawatSerah(resepUji(k1, "Obat Satu", 200), resepUji(k2, "Obat Dua", 200))
	isian := apotek.IsianRetur{RawatID: rid, PermintaanID: "O1", AlasanKode: "DOSIS_BERUBAH", Alasan: "Dosis diganti dokter",
		Baris: []apotek.IsianBarisRetur{{KFA: k1, Jumlah: 1}, {KFA: k2, Jumlah: 1}}}
	gagal := 0
	for i := range putaran {
		r, err := l.s.AjukanRetur(l.ctx, isian, "Ns. Pengaju", l.perawat)
		if err != nil {
			t.Fatalf("putaran %d: ajukan: %v", i, err)
		}
		vid := fmt.Sprintf("R-SERENTAK%d/O1", i)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var errT, errS error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, errT = l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: b1, Jumlah: 1, Kondisi: apotek.KondisiLayak}, {StokID: b2, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, errS = l.s.Serahkan(l.ctx, apotek.Permintaan{Unit: l.unit, VID: vid, VisitedAt: time.Now(),
				Resep:  []rajal.Resep{resepUji(k1, "Obat Satu", 1), resepUji(k2, "Obat Dua", 1)}, // urutan baris: batch 1 lalu batch 2
				Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Ns", Nama: "Apt", Peran: apotek.PeranApotek}, l.apt2)
		}()
		close(start)
		wg.Wait()
		if errT != nil || errS != nil {
			gagal++
			t.Errorf("putaran %d: terima retur: %v; serahkan: %v", i, errT, errS)
			if gagal > 3 {
				t.Fatal("terlalu banyak kegagalan")
			}
		}
	}
	if n := l.jumlahMutasi(apotek.JenisMasukRetur); n != 2*putaran {
		t.Errorf("mutasi MASUK_RETUR = %d, want %d", n, 2*putaran)
	}
}

// TestPostgresReturSQLMentahBersamaan: penulis yang melewati aplikasi (tanpa kunci aplikasi) tetap tidak dapat melampaui jumlah
// yang diserahkan karena constraint trigger deferred mengunci penyerahan saat COMMIT dan memeriksa data yang sudah dikomit.
func TestPostgresReturSQLMentahBersamaan(t *testing.T) {
	l := siapRetur(t)
	const kfa = "92001267"
	l.batch(kfa, "Paracetamol 500 mg", "MB1", time.Now().AddDate(1, 0, 0), 30)
	rid := l.rawatSerah(resepUji(kfa, "Paracetamol 500 mg", 10))
	kunci := ranap.KunciSerah(rid, "O1")
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, melebihi := 0, 0
	start := make(chan struct{})
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			tx, err := l.pool.Begin(l.ctx)
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = tx.Rollback(l.ctx) }()
			var id int64
			if err := tx.QueryRow(l.ctx, `INSERT INTO retur_obat_ranap (facility_id, rawat_id, permintaan_id, kunci_serah, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh, diajukan_peran)
				VALUES ($1, $2, 'O1', $3, 'LAINNYA', 'uji mentah', $4, 'Prw', 'perawat') RETURNING id`, l.unit, rid, kunci, fmt.Sprintf("u-mentah-%d", i)).Scan(&id); err != nil {
				t.Error(err)
				return
			}
			if _, err := tx.Exec(l.ctx, `INSERT INTO retur_obat_ranap_baris (retur_id, kfa_kode, nama, jumlah) VALUES ($1, $2, 'Paracetamol', 3)`, id, kfa); err != nil {
				t.Error(err)
				return
			}
			err = tx.Commit(l.ctx)
			mu.Lock()
			defer mu.Unlock()
			switch pe := galatPG(err); {
			case err == nil:
				ok++
			case pe != nil && pe.ConstraintName == "retur_obat_ranap_melebihi_serah":
				melebihi++
			default:
				t.Errorf("commit: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	var total int
	if err := l.pool.QueryRow(l.ctx, `SELECT coalesce(sum(b.jumlah), 0) FROM retur_obat_ranap h JOIN retur_obat_ranap_baris b ON b.retur_id = h.id WHERE h.kunci_serah = $1`, kunci).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if ok != 3 || total != 9 || melebihi != 5 {
		t.Errorf("8 commit mentah serentak x3 dari 10: berhasil %d (want 3), melebihi %d (want 5), total tersimpan %d (want 9)", ok, melebihi, total)
	}
}

// TestPostgresReturTerimaVsSBBKTanpaKebuntuan: SBBK masuk dari GFK dan penerimaan retur pada dua batch Puskesmas yang sama,
// dengan urutan item berlawanan dengan urutan ED, tidak pernah saling mengunci dalam lingkaran.
func TestPostgresReturTerimaVsSBBKTanpaKebuntuan(t *testing.T) {
	l := siapRetur(t)
	const k1, k2 = "92001267", "92001268"
	ed1, ed2 := hariIni().AddDate(0, 0, 300), hariIni().AddDate(0, 0, 50)
	b1 := l.batch(k1, "Obat Satu", "SU1", ed1, 2000) // ID lebih kecil, ED jauh
	b2 := l.batch(k2, "Obat Dua", "SU2", ed2, 2000)  // ID lebih besar, ED dekat
	g1, err := l.pg.TambahStok(l.ctx, apotek.Batch{Unit: apotek.UnitGFK, KFA: k1, Nama: "Obat Satu", Batch: "SU1", ED: ed1, Jumlah: 100000})
	if err != nil {
		t.Fatal(err)
	}
	g2, err := l.pg.TambahStok(l.ctx, apotek.Batch{Unit: apotek.UnitGFK, KFA: k2, Nama: "Obat Dua", Batch: "SU2", ED: ed2, Jumlah: 100000})
	if err != nil {
		t.Fatal(err)
	}
	rid := l.rawatSerah(resepUji(k1, "Obat Satu", 200), resepUji(k2, "Obat Dua", 200))
	isian := apotek.IsianRetur{RawatID: rid, PermintaanID: "O1", AlasanKode: "DOSIS_BERUBAH", Alasan: "Dosis diganti dokter",
		Baris: []apotek.IsianBarisRetur{{KFA: k1, Jumlah: 1}, {KFA: k2, Jumlah: 1}}}
	const putaran = 100
	for i := range putaran {
		r, err := l.s.AjukanRetur(l.ctx, isian, "Ns. Pengaju", l.perawat)
		if err != nil {
			t.Fatalf("putaran %d: ajukan: %v", i, err)
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		var errT, errK error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, errT = l.s.TerimaRetur(l.ctx, r.ID, []apotek.IsianTerima{{StokID: b1, Jumlah: 1, Kondisi: apotek.KondisiLayak}, {StokID: b2, Jumlah: 1, Kondisi: apotek.KondisiLayak}}, "", "Apt", l.apt)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _, errK = l.pg.KirimSBBK(l.ctx, apotek.SBBK{Asal: apotek.UnitGFK, Tujuan: l.unit, Waktu: time.Now(), Oleh: "Petugas GFK", Item: []apotek.ItemSBBK{
				{KFA: k1, Nama: "Obat Satu", Batch: "SU1", ED: ed1, Jumlah: 1, SumberID: g1},
				{KFA: k2, Nama: "Obat Dua", Batch: "SU2", ED: ed2, Jumlah: 1, SumberID: g2}}})
		}()
		close(start)
		wg.Wait()
		if errT != nil || errK != nil {
			t.Fatalf("putaran %d: terima retur: %v; SBBK: %v", i, errT, errK)
		}
	}
}

// TestPostgresSerahkanLokasiDesaDanStokKurang: penyerahan di sub-stok desa (Pustu) tetap memotong batch desa, dan stok yang kurang
// di database menolak seluruh penyerahan tanpa mengubah apa pun, setelah penguncian batch berurutan.
func TestPostgresSerahkanLokasiDesaDanStokKurang(t *testing.T) {
	l := siapRetur(t)
	const kfa, desa = "92001267", "desa:62.03.09.2005"
	ed := time.Now().AddDate(1, 0, 0)
	d1, err := l.pg.TambahStok(l.ctx, apotek.Batch{Unit: l.unit, KFA: kfa, Nama: "Paracetamol 500 mg", Batch: "DS1", ED: ed, Jumlah: 10, Lokasi: desa})
	if err != nil {
		t.Fatal(err)
	}
	d2, err := l.pg.TambahStok(l.ctx, apotek.Batch{Unit: l.unit, KFA: kfa, Nama: "Paracetamol 500 mg", Batch: "DS2", ED: ed.AddDate(0, 6, 0), Jumlah: 3, Lokasi: desa})
	if err != nil {
		t.Fatal(err)
	}
	p := func(vid string, a, b int) apotek.Penyerahan {
		return apotek.Penyerahan{VID: vid, Unit: l.unit, Waktu: time.Now(), OlehNama: "Nakes Pustu", Lokasi: desa, Penerima: "Bapak X",
			Baris: []apotek.BarisSerah{{KFA: kfa, Nama: "Paracetamol 500 mg", Diminta: a + b, Diberi: a + b,
				Alokasi: []apotek.Alokasi{{BatchID: d2, Batch: "DS2", Jumlah: b}, {BatchID: d1, Batch: "DS1", Jumlah: a}}}}}
	}
	if err := l.pg.Serahkan(l.ctx, p("V-DESA-1", 4, 2), time.Now()); err != nil {
		t.Fatalf("serah desa: %v", err)
	}
	if l.stokDB(d1) != 6 || l.stokDB(d2) != 1 {
		t.Errorf("stok desa = %d dan %d, want 6 dan 1", l.stokDB(d1), l.stokDB(d2))
	}
	if err := l.pg.Serahkan(l.ctx, p("V-DESA-2", 3, 2), time.Now()); !errors.Is(err, apotek.ErrStokBerubah) {
		t.Errorf("stok desa kurang = %v, want ErrStokBerubah", err)
	}
	if l.stokDB(d1) != 6 || l.stokDB(d2) != 1 {
		t.Errorf("penolakan mengubah stok desa: %d dan %d", l.stokDB(d1), l.stokDB(d2))
	}
	// Batch desa yang dipakai sebagai alokasi Apotek (lokasi tidak cocok) ditolak tanpa mengubah stok.
	salah := p("V-DESA-3", 1, 0)
	salah.Lokasi = apotek.LokasiApotek
	if err := l.pg.Serahkan(l.ctx, salah, time.Now()); !errors.Is(err, apotek.ErrStokBerubah) {
		t.Errorf("lokasi tidak cocok = %v, want ErrStokBerubah", err)
	}
	if l.stokDB(d1) != 6 {
		t.Errorf("stok desa berubah: %d", l.stokDB(d1))
	}
}
