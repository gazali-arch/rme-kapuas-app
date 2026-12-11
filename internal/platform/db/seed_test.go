package db_test

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
)

func bacaCSV(t *testing.T, name string) []map[string]string {
	t.Helper()
	f, err := rmekapuas.Assets.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for _, r := range rows[1:] {
		m := map[string]string{}
		for i, h := range rows[0] {
			m[h] = r[i]
		}
		out = append(out, m)
	}
	return out
}

// TestSeedSesuaiCSV memastikan migrasi 00002 memuat seluruh Puskesmas dan wilayah kerja yang sama dengan CSV aplikasi.
func TestSeedSesuaiCSV(t *testing.T) {
	b, err := fs.ReadFile(rmekapuas.Assets, "db/migrations/00002_wilayah_puskesmas.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := strings.ReplaceAll(string(b), "''", "'")
	idOf := map[string]string{}
	for _, p := range bacaCSV(t, "data/wilayah/puskesmas.csv") {
		idOf[p["nama"]] = p["id"]
		if !strings.Contains(sql, "('"+p["id"]+"', '"+p["kode"]+"', 'Puskesmas "+p["nama"]+"', 'PUSKESMAS', '"+p["kemampuan"]+"'") {
			t.Errorf("Puskesmas %s tidak sama dengan CSV", p["nama"])
		}
	}
	wk := bacaCSV(t, "data/wilayah/wilayah-kerja.csv")
	if len(wk) != 231 {
		t.Fatalf("wilayah-kerja.csv = %d baris", len(wk))
	}
	for _, r := range wk {
		if !strings.Contains(sql, "('"+r["kode_desa"]+"', '"+idOf[r["puskesmas"]]+"')") {
			t.Errorf("wilayah kerja desa %s (%s) tidak sama dengan CSV", r["desa"], r["kode_desa"])
		}
		if !strings.Contains(sql, "('"+r["kode_desa"]+"', '"+r["desa"]+"', ") {
			t.Errorf("desa %s (%s) tidak ada di migrasi", r["desa"], r["kode_desa"])
		}
	}
}

// TestSeedTarifSesuaiCSV memastikan migrasi 00005 memuat 144 tarif yang sama dengan CSV aplikasi.
func TestSeedTarifSesuaiCSV(t *testing.T) {
	b, err := fs.ReadFile(rmekapuas.Assets, "db/migrations/00005_tarif_layanan.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := strings.ReplaceAll(string(b), "''", "'")
	rows := bacaCSV(t, "data/tarif/tarif-puskesmas.csv")
	if len(rows) != 144 {
		t.Fatalf("tarif-puskesmas.csv = %d baris", len(rows))
	}
	for i, r := range rows {
		want := fmt.Sprintf("('%s', %d, '%s', '%s', '%s', %s, ", r["kode"], i+1, r["kelompok"], r["uraian"], r["satuan"], r["tarif"])
		if !strings.Contains(sql, want) {
			t.Errorf("tarif %s tidak sama dengan CSV", r["kode"])
		}
	}
}

// TestSeedPendudukSesuaiCSV memastikan migrasi 00008 memuat penduduk yang sama dengan CSV aplikasi (KMK 920/2025).
func TestSeedPendudukSesuaiCSV(t *testing.T) {
	b, err := fs.ReadFile(rmekapuas.Assets, "db/migrations/00008_penduduk_desa.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	rows := bacaCSV(t, "data/wilayah/penduduk-desa.csv")
	if len(rows) != 4*231 {
		t.Fatalf("penduduk-desa.csv = %d baris, want 924", len(rows))
	}
	for _, r := range rows {
		if !strings.Contains(sql, fmt.Sprintf("('%s', %s, %s, %s, ", r["kode_desa"], r["tahun"], r["laki_laki"], r["perempuan"])) {
			t.Errorf("penduduk %s %s tidak sama dengan CSV", r["kode_desa"], r["tahun"])
		}
	}
}
