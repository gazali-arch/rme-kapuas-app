package kredensial

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

func storeUji(t *testing.T) *Store {
	t.Helper()
	k, uji, err := KunciDari(config.Config{Env: "staging"})
	if err != nil || k == nil || !uji {
		t.Fatalf("kunci uji = %v %v %v", k, uji, err)
	}
	return NewStore(k)
}

var isiSatuSehat = map[string]string{"organization_id": "ORG-UJI-1", "client_id": "klien-uji", "client_secret": "rahasia-uji-sangat-rahasia", "lingkungan": "Sandbox"}

func TestSimpanBacaTerikatPuskesmas(t *testing.T) {
	s := storeUji(t)
	ctx, now := context.Background(), time.Date(2026, 12, 16, 9, 0, 0, 0, wib)
	if err := s.Simpan(ctx, "pkm-mantangai", SatuSehat, isiSatuSehat, "Admin Contoh", nil, now); err != nil {
		t.Fatal(err)
	}
	got, err := s.Baca("pkm-mantangai", SatuSehat)
	if err != nil || got["client_secret"] != "rahasia-uji-sangat-rahasia" || got["organization_id"] != "ORG-UJI-1" {
		t.Fatalf("baca = %v %v", got, err)
	}
	c := s.data[kunciData("pkm-mantangai", SatuSehat)]
	if bytes.Contains(c.Sandi, []byte("rahasia-uji")) {
		t.Fatal("sandi tersimpan memuat teks asli")
	}
	// Sandi milik Puskesmas A yang dipindah ke Puskesmas B tidak dapat dibuka (terikat facility_id).
	s.data[kunciData("pkm-lain", SatuSehat)] = Catatan{Unit: "pkm-lain", Jenis: SatuSehat, Sandi: c.Sandi}
	if _, err := s.Baca("pkm-lain", SatuSehat); err == nil {
		t.Fatal("sandi pindahan harus gagal dibuka")
	}
	if got, err := s.Baca("pkm-mantangai", PCare); err != nil || len(got) != 0 {
		t.Errorf("jenis belum diisi = %v %v", got, err)
	}
}

func TestSimpanKolomKosongMemakaiNilaiLama(t *testing.T) {
	s := storeUji(t)
	ctx, now := context.Background(), time.Date(2026, 12, 16, 9, 0, 0, 0, wib)
	if err := s.Simpan(ctx, "pkm-mantangai", SatuSehat, isiSatuSehat, "Admin", nil, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Simpan(ctx, "pkm-mantangai", SatuSehat, map[string]string{"client_secret": "rahasia-baru"}, "Admin", nil, now); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Baca("pkm-mantangai", SatuSehat)
	if got["client_secret"] != "rahasia-baru" || got["client_id"] != "klien-uji" {
		t.Errorf("hasil ganti sebagian = %v", got)
	}
}

func TestValidasiIsian(t *testing.T) {
	s := storeUji(t)
	ctx, now := context.Background(), time.Now()
	var ie IsianError
	if err := s.Simpan(ctx, "pkm-mantangai", SatuSehat, map[string]string{"client_id": "x"}, "Admin", nil, now); !errors.As(err, &ie) {
		t.Errorf("kolom wajib kosong = %v", err)
	}
	bad := map[string]string{"organization_id": "a", "client_id": "b", "client_secret": "c", "lingkungan": "Lain"}
	if err := s.Simpan(ctx, "pkm-mantangai", SatuSehat, bad, "Admin", nil, now); !errors.As(err, &ie) {
		t.Errorf("pilihan di luar daftar = %v", err)
	}
	bad = map[string]string{"cons_id": "a\x00b", "password": "c"}
	if err := s.Simpan(ctx, "pkm-mantangai", Sisrute, bad, "Admin", nil, now); !errors.As(err, &ie) {
		t.Errorf("karakter kendali = %v", err)
	}
	if err := s.Simpan(ctx, "pkm-mantangai", "dukcapil", map[string]string{}, "Admin", nil, now); !errors.Is(err, ErrJenis) {
		t.Errorf("jenis asing = %v", err)
	}
	if len(s.data) != 0 {
		t.Error("isian tidak valid tidak boleh tersimpan")
	}
}

func TestTanpaKunciDitolak(t *testing.T) {
	k, _, err := KunciDari(config.Config{Env: "production"})
	if err != nil || k != nil {
		t.Fatalf("produksi tanpa kunci = %v %v", k, err)
	}
	s := NewStore(nil)
	if err := s.Simpan(context.Background(), "pkm-mantangai", SatuSehat, isiSatuSehat, "Admin", nil, time.Now()); !errors.Is(err, ErrTanpaKunci) {
		t.Errorf("simpan tanpa kunci = %v", err)
	}
	if _, _, err := KunciDari(config.Config{Env: "production", BridgingKey: "pendek"}); err == nil {
		t.Error("APP_BRIDGING_KEY tidak valid harus ditolak")
	}
	k1, uji, _ := KunciDari(config.Config{Env: "production", TOTPKey: "dWppdWppdWppdWppdWppdWppdWppdWppdWppdWppdWo="})
	if k1 == nil || uji {
		t.Error("kunci harus diturunkan dari APP_TOTP_KEY")
	}
}

func TestStatusMasaBerlaku(t *testing.T) {
	s := storeUji(t)
	ctx, now := context.Background(), time.Date(2026, 12, 16, 9, 0, 0, 0, wib)
	b1, _ := ParseBerlaku("2027-01-05")
	b2, _ := ParseBerlaku("2026-12-15")
	isiPCare := map[string]string{"cons_id": "1", "secret_key": "2", "user_key": "3", "username": "4", "password": "5"}
	if err := s.Simpan(ctx, "pkm-mantangai", PCare, isiPCare, "Admin", b1, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Simpan(ctx, "pkm-mantangai", Sisrute, map[string]string{"cons_id": "1", "password": "2"}, "Admin", b2, now); err != nil {
		t.Fatal(err)
	}
	st := map[string]Status{}
	for _, x := range s.Status("pkm-mantangai", now) {
		st[x.Jenis] = x
	}
	if !st[PCare].Terisi || !st[PCare].SegeraHabis || st[PCare].Kedaluwarsa {
		t.Errorf("PCare = %+v", st[PCare])
	}
	if !st[Sisrute].Kedaluwarsa || st[SatuSehat].Terisi {
		t.Errorf("SISRUTE/SATUSEHAT = %+v %+v", st[Sisrute], st[SatuSehat])
	}
	if _, err := ParseBerlaku("15-12-2026"); !errors.Is(err, ErrBerlaku) {
		t.Error("format tanggal salah harus ditolak")
	}
	if j := s.Jumlah(); j[PCare] != 1 || j[Sisrute] != 1 || j[SatuSehat] != 0 {
		t.Errorf("jumlah = %v", j)
	}
}

func TestPostgresKredensial(t *testing.T) {
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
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
	now := time.Now().Truncate(time.Microsecond)
	s := storeUji(t)
	if err := s.PakaiPenyimpan(ctx, &Postgres{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	b, _ := ParseBerlaku("2027-06-30")
	if err := s.Simpan(ctx, "pkm-mantangai", SatuSehat, isiSatuSehat, "Admin Contoh", b, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Simpan(ctx, "pkm-mantangai", SatuSehat, map[string]string{"client_secret": "rahasia-kedua"}, "Admin Contoh", b, now); err != nil {
		t.Fatal(err)
	}
	var n int
	var mentah []byte
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM kredensial_bridging WHERE facility_id = 'pkm-mantangai'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT sandi FROM kredensial_bridging WHERE facility_id = 'pkm-mantangai' AND jenis = 'satusehat'").Scan(&mentah); err != nil {
		t.Fatal(err)
	}
	if n != 1 || bytes.Contains(mentah, []byte("rahasia")) {
		t.Fatalf("baris = %d, sandi memuat teks asli = %v", n, bytes.Contains(mentah, []byte("rahasia")))
	}
	// Dimuat ulang (server mulai ulang) dengan kunci yang sama: dapat dibuka.
	s2 := storeUji(t)
	if err := s2.PakaiPenyimpan(ctx, &Postgres{Pool: pool}); err != nil {
		t.Fatal(err)
	}
	got, err := s2.Baca("pkm-mantangai", SatuSehat)
	if err != nil || got["client_secret"] != "rahasia-kedua" || got["client_id"] != "klien-uji" {
		t.Fatalf("baca setelah muat ulang = %v %v", got, err)
	}
	if st := s2.Status("pkm-mantangai", now); !st[1].Terisi || st[1].BerlakuSampai == nil {
		t.Errorf("status setelah muat ulang = %+v", st)
	}
}
