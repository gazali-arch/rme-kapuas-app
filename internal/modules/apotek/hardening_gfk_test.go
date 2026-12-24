package apotek_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestHardeningGFKHTTP menguji validasi jenis koreksi (GFK-01) dan urutan validasi obat serta format ED (GFK-09) pada handler Apotek.
func TestHardeningGFKHTTP(t *testing.T) {
	_, s, _, mux, kfa := siapkanApotekHTTP(t)
	const unit = "pkm-mantangai"
	stok := s.Stok(unit)
	if len(stok) == 0 {
		t.Fatal("stok contoh kosong")
	}
	post := func(path string, form url.Values) (int, string) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = req.WithContext(auth.WithSession(req.Context(), auth.Session{
			UserID: "u-apo", Nama: "Apt Uji", Aktif: auth.Penugasan{Peran: "apoteker_unit", FacilityID: unit},
		}))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}

	code, body := post("/rme/apotek/stok/"+strconv.FormatInt(stok[0].ID, 10)+"/koreksi", url.Values{
		"jenis": {"ASING"}, "fisik": {"1"}, "alasan": {"alasan valid"},
	})
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "jenis koreksi") {
		t.Errorf("HTTP koreksi jenis asing = %d, want 422 pesan jenis koreksi", code)
	}
	code, body = post("/rme/apotek/terima", url.Values{
		"kfa": {kfa}, "batch": {"EDFMT1"}, "ed": {"31/12/2027"}, "jumlah": {"10"}, "sumber": {"Lainnya"},
	})
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "YYYY-MM-DD") {
		t.Errorf("HTTP terima ED rusak = %d, want 422 pesan YYYY-MM-DD", code)
	}
	code, body = post("/rme/apotek/terima", url.Values{
		"kfa": {"99999999"}, "batch": {"OBT1"}, "ed": {"bukan-tanggal"}, "jumlah": {"10"}, "sumber": {"Lainnya"},
	})
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Pilih obat dari katalog") {
		t.Errorf("HTTP terima obat tidak ada = %d, want 422 pesan pilih obat", code)
	}
}

// TestPostgresHardeningDistribusiDanBatas menguji GFK-15 (desa_kode di SQL), GFK-16 (batas stok), dan GFK-20 (ED beda di pindahTx).
func TestPostgresHardeningDistribusiDanBatas(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, sql := range []string{
			`ALTER TABLE mutasi_stok DISABLE TRIGGER mutasi_stok_tetap`,
			`DELETE FROM mutasi_stok WHERE jenis = 'PINDAH'`,
			`ALTER TABLE mutasi_stok ENABLE TRIGGER mutasi_stok_tetap`,
			`ALTER TABLE stok_obat DISABLE TRIGGER stok_obat_tanpa_hapus`,
			`DELETE FROM stok_obat WHERE lokasi <> ''`,
			`ALTER TABLE stok_obat ENABLE TRIGGER stok_obat_tanpa_hapus`,
		} {
			if _, err := pool.Exec(bg, sql); err != nil {
				t.Errorf("bersihkan data uji distribusi (%s): %v", sql, err)
			}
		}
		if err := db.MigrasiTurun(bg, pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	pg := &apotek.Postgres{Pool: pool}
	now := time.Now()
	ed := now.AddDate(1, 0, 0)
	const unit, desaBenar, desaSalah, kfa = "pkm-mantangai", "62.03.09.2005", "62.03.09.2006", "92001267"

	// GFK-16: TambahStok melebihi batas ditolak eksplisit.
	if _, err := pg.TambahStok(ctx, apotek.Batch{Unit: unit, KFA: kfa, Nama: "Paracetamol", Batch: "MAX1", ED: ed, Jumlah: 1_000_001}); !errors.Is(err, apotek.ErrBatasJumlah) {
		t.Errorf("TambahStok >1 juta = %v, want ErrBatasJumlah", err)
	}
	idAsal, err := pg.TambahStok(ctx, apotek.Batch{Unit: unit, KFA: kfa, Nama: "Paracetamol", Batch: "DST1", ED: ed, Jumlah: 20})
	if err != nil {
		t.Fatal(err)
	}
	d := apotek.Distribusi{
		ID: "DO-HRD-1", Unit: unit, Desa: desaBenar, Status: apotek.StatusDikirim, DikirimOleh: "Apt", Dikirim: now,
		Item: []apotek.ItemDistribusi{{KFA: kfa, Nama: "Paracetamol", Batch: "DST1", ED: ed, Jumlah: 5}},
	}
	kirimIDs, err := pg.Kirim(ctx, d, []apotek.Langkah{{AsalID: idAsal, AsalLokasi: apotek.LokasiApotek, TujuanLokasi: "kirim:" + desaBenar, KFA: kfa, Nama: "Paracetamol", Batch: "DST1", ED: ed, Jumlah: 5, Oleh: "Apt"}})
	if err != nil || len(kirimIDs) != 1 {
		t.Fatalf("Kirim sah: %v", err)
	}

	// GFK-15: TerimaKiriman dengan desa berbeda harus ditolak oleh filter WHERE desa_kode di SQL.
	dSalah := d
	dSalah.Desa, dSalah.Status, dSalah.DiterimaOleh, dSalah.Diterima = desaSalah, apotek.StatusDiterima, "Pustu", now
	if _, err := pg.TerimaKiriman(ctx, dSalah, []apotek.Langkah{{AsalID: kirimIDs[0], AsalLokasi: "kirim:" + desaBenar, TujuanLokasi: apotek.LokasiDesa(desaSalah), KFA: kfa, Nama: "Paracetamol", Batch: "DST1", ED: ed, Jumlah: 5, Oleh: "Pustu"}}); !errors.Is(err, apotek.ErrDistribusiTidak) {
		t.Errorf("TerimaKiriman desa beda = %v, want ErrDistribusiTidak", err)
	}

	// GFK-20: batch tujuan di desaBenar punya ED berbeda -> TerimaKiriman ditolak ErrEDBeda.
	if _, err := pg.TambahStok(ctx, apotek.Batch{Unit: unit, KFA: kfa, Nama: "Paracetamol", Batch: "DST1", ED: ed.AddDate(0, 4, 0), Jumlah: 1, Lokasi: apotek.LokasiDesa(desaBenar)}); err != nil {
		t.Fatal(err)
	}
	dBenar := d
	dBenar.Status, dBenar.DiterimaOleh, dBenar.Diterima = apotek.StatusDiterima, "Pustu", now
	if _, err := pg.TerimaKiriman(ctx, dBenar, []apotek.Langkah{{AsalID: kirimIDs[0], AsalLokasi: "kirim:" + desaBenar, TujuanLokasi: apotek.LokasiDesa(desaBenar), KFA: kfa, Nama: "Paracetamol", Batch: "DST1", ED: ed, Jumlah: 5, Oleh: "Pustu"}}); !errors.Is(err, apotek.ErrEDBeda) {
		t.Errorf("TerimaKiriman ED beda di pindahTx = %v, want ErrEDBeda", err)
	}
}
