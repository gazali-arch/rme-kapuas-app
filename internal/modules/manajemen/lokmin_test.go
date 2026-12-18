package manajemen

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
)

type memLokmin struct{ revisi []Lokmin }

func (m *memLokmin) SimpanRevisiLokmin(_ context.Context, l Lokmin) error {
	m.revisi = append(m.revisi, salinLokmin(l))
	return nil
}
func (m *memLokmin) MuatLokminTerakhir(context.Context) ([]Lokmin, error) { return nil, nil }

// Alur lokakarya mini: notulen dilengkapi lalu ditetapkan; RTL-nya otomatis dipantau pada lokakarya berikutnya, dan
// RTL yang belum selesai terbawa lagi. Revisi lama tidak berubah.
func TestLokminRTLTerbawaKeLokakaryaBerikutnya(t *testing.T) {
	m, err := MuatMaster(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Lokmin) != 4 {
		t.Fatalf("jenis lokakarya mini = %d, want 4", len(m.Lokmin))
	}
	s := NewStoreLokmin(m, func() time.Time { return time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC) })
	p := &memLokmin{}
	if err := s.PakaiPenyimpan(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	ctx, u := context.Background(), "pkm-mantangai"
	jan := time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC)
	if _, err := s.Buat(ctx, u, "TIDAK_ADA", jan, "Admin", oleh); !errors.Is(err, ErrJenisLokmin) {
		t.Errorf("jenis tak dikenal = %v", err)
	}
	l1, err := s.Buat(ctx, u, "BULANAN_PERTAMA", jan, "Admin", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Tetapkan(ctx, u, l1.ID, Penetapan{Nama: "Kapus"}, oleh); !errors.Is(err, ErrNotulenKurang) {
		t.Errorf("tetapkan notulen kosong = %v", err)
	}
	j, _ := m.JenisLokminByKode("BULANAN_PERTAMA")
	if err := s.SimpanUmum(ctx, u, l1.ID, IsianUmum{Pemimpin: "Kapus", Kesimpulan: "RPK disepakati", Peserta: []string{"PJ Klaster 1", " ", "PJ Klaster 2"},
		Agenda: []string{j.Agenda[0], "agenda karangan"}}, "Admin", oleh); err != nil {
		t.Fatal(err)
	}
	for _, r := range []RTL{{Kegiatan: "Sweeping K6", PJ: "Bidan desa"}, {Kegiatan: "Rapat lintas sektor", PJ: "Kapus"}} {
		if err := s.TambahRTL(ctx, u, l1.ID, r, "Admin", oleh); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := s.Get(u, l1.ID)
	if len(got.Peserta) != 2 || len(got.Agenda) != 1 || len(got.RTLAktif()) != 2 {
		t.Errorf("notulen = %+v", got)
	}
	if err := s.Tetapkan(ctx, u, l1.ID, Penetapan{Nama: "Kapus"}, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahRTL(ctx, u, l1.ID, RTL{Kegiatan: "X", PJ: "Y"}, "Admin", oleh); !errors.Is(err, ErrTerkunci) {
		t.Errorf("ubah setelah ditetapkan = %v", err)
	}
	feb := time.Date(2027, 2, 10, 9, 0, 0, 0, time.UTC)
	l2, err := s.Buat(ctx, u, "BULANAN_RUTIN", feb, "Admin", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if len(l2.Pantau) != 2 || l2.Pantau[0].Asal != l1.ID || l2.Pantau[0].Status != RTLBelum {
		t.Fatalf("pantau RTL lokmin Februari = %+v", l2.Pantau)
	}
	if err := s.Pantau(ctx, u, l2.ID, l1.ID, "R-1", RTLSelesai, "sudah dilaksanakan", "Admin", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanUmum(ctx, u, l2.ID, IsianUmum{Pemimpin: "Kapus", Kesimpulan: "lanjut", Peserta: []string{"PJ"}}, "Admin", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.Tetapkan(ctx, u, l2.ID, Penetapan{Nama: "Kapus"}, oleh); err != nil {
		t.Fatal(err)
	}
	l3, err := s.Buat(ctx, u, "BULANAN_RUTIN", time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC), "Admin", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if len(l3.Pantau) != 1 || l3.Pantau[0].RTLID != "R-2" || l3.Pantau[0].Asal != l1.ID {
		t.Errorf("RTL belum selesai harus terbawa ke lokmin Maret: %+v", l3.Pantau)
	}
	if len(s.Daftar(u, 2027)) != 3 || len(s.Daftar("pkm-palingkau", 2027)) != 0 {
		t.Error("daftar notulen per Puskesmas tidak sesuai")
	}
	if p.revisi[0].Versi != 1 || len(p.revisi[0].RTL) != 0 {
		t.Error("revisi pertama tidak boleh berubah oleh revisi berikutnya")
	}
}

// Tautan dokumentasi opsional: hanya https dari penyimpanan awan yang dikenal; tanpa nama pengguna atau port; kosong sah.
func TestTautanDokumentasi(t *testing.T) {
	sah := []string{"", "  ", "https://drive.google.com/drive/folders/abc123", "https://docs.google.com/document/d/x/edit", "https://1drv.ms/f/s!abc",
		"https://onedrive.live.com/?id=1", "https://puskesmas.sharepoint.com/sites/lokmin/Shared%20Documents", "HTTPS://Drive.Google.com/x"}
	for _, s := range sah {
		if _, err := TautanDokumentasi(s); err != nil {
			t.Errorf("%q harus sah: %v", s, err)
		}
	}
	tolak := []string{"http://drive.google.com/x", "https://contoh.com/x", "https://drive.google.com.penipu.example/x", "https://user:sandi@drive.google.com/x",
		"https://drive.google.com:8443/x", "https://sharepoint.com/x", "https://evilsharepoint.com/x", "javascript:alert(1)", "drive.google.com/x",
		"https://drive.google.com/" + strings.Repeat("a", 600)}
	for _, s := range tolak {
		if _, err := TautanDokumentasi(s); !errors.Is(err, ErrTautan) {
			n := len(s)
			if n > 40 {
				n = 40
			}
			t.Errorf("%q harus ditolak, err=%v", s[:n], err)
		}
	}
}

// Tautan tersimpan pada notulen lewat SimpanUmum; tautan tidak sah menolak seluruh penyimpanan tanpa mengubah notulen.
func TestSimpanUmumTautan(t *testing.T) {
	m, err := MuatMaster(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStoreLokmin(m, func() time.Time { return time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC) })
	if err := s.PakaiPenyimpan(context.Background(), &memLokmin{}); err != nil {
		t.Fatal(err)
	}
	ctx, u := context.Background(), "pkm-mantangai"
	l, err := s.Buat(ctx, u, "BULANAN_PERTAMA", time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC), "Admin", oleh)
	if err != nil {
		t.Fatal(err)
	}
	const sah = "https://drive.google.com/drive/folders/lokmin-jan"
	if err := s.SimpanUmum(ctx, u, l.ID, IsianUmum{Pemimpin: "Kapus", Tautan: sah}, "Admin", oleh); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(u, l.ID); got.Tautan != sah {
		t.Fatalf("tautan tersimpan = %q", got.Tautan)
	}
	if err := s.SimpanUmum(ctx, u, l.ID, IsianUmum{Pemimpin: "Kapus Baru", Tautan: "https://contoh.com/x"}, "Admin", oleh); !errors.Is(err, ErrTautan) {
		t.Fatalf("tautan tidak sah = %v, want ErrTautan", err)
	}
	if got, _ := s.Get(u, l.ID); got.Tautan != sah || got.Pemimpin != "Kapus" {
		t.Errorf("penolakan tidak boleh mengubah notulen: %+v", got)
	}
}
