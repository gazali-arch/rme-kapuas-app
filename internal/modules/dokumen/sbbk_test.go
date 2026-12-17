package dokumen

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/qrsvg"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/typst"
)

func siapkanSBBK(t *testing.T) (*Pemeriksa, apotek.SBBK) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	ap := apotek.NewStore(rajal.NewStore(lk, cat))
	oleh := audit.Pelaku{UserID: "u1", Peran: "gfk", FacilityID: apotek.UnitGFK}
	sb, err := ap.KirimSBBK(context.Background(), apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: "pkm-palingkau",
		Jumlah: map[string]int{cat.KFAPaket()[0]: 3}, OlehNama: "Petugas GFK"}, oleh)
	if err != nil {
		t.Fatalf("KirimSBBK: %v", err)
	}
	return &Pemeriksa{Pen: NewPenanda([]byte("kunci-uji-sbbk")), Lk: lk, Apotek: ap, Now: lk.Now}, sb
}

// Kode verifikasi SBBK menemukan dokumen terdaftar (bukan ditandatangani); rincian baru terbuka dengan PIN yang benar.
func TestVerifikasiSBBK(t *testing.T) {
	p, sb := siapkanSBBK(t)
	kode := p.Pen.Kode(JenisSBBK, sb.Nomor)
	in, ok := p.Cari(kode)
	if !ok || in.Nomor != sb.Nomor || in.Faskes != NamaGFK || in.Ditandatangani || in.SidikSah || len(in.Rincian) != 0 {
		t.Fatalf("Cari = %+v ok=%v", in, ok)
	}
	if _, ok := p.Cari(p.Pen.Kode(JenisSBBK, "SBBK/GFK/TIDAK-ADA")); ok {
		t.Error("kode untuk nomor yang tidak ada tidak boleh ditemukan")
	}
	if _, err := p.BukaRincian(kode, "000000"); !errors.Is(err, ErrPIN) {
		t.Errorf("PIN salah: %v, want ErrPIN", err)
	}
	buka, err := p.BukaRincian(kode, p.Pen.PIN(JenisSBBK, sb.Nomor))
	if err != nil {
		t.Fatal(err)
	}
	var gabung []string
	for _, x := range buka.Rincian {
		gabung = append(gabung, x.Label+" "+x.Nilai)
	}
	if teks := strings.Join(gabung, "\n"); !strings.Contains(teks, "Puskesmas Palingkau") || !strings.Contains(teks, "Jumlah satuan 3") {
		t.Errorf("rincian = %q", teks)
	}
	// Sidik berubah bila isi berubah.
	lain := sb
	lain.Item = append([]apotek.ItemSBBK(nil), sb.Item...)
	lain.Item[0].Jumlah++
	if SidikSBBK(sb) == "" || SidikSBBK(sb) == SidikSBBK(lain) {
		t.Error("sidik SBBK harus ada dan berubah bila isi berubah")
	}
}

func TestPDFSBBK(t *testing.T) {
	m := typst.Baru(rmekapuas.Assets, "", 2)
	if !m.Tersedia() {
		t.Skip("Typst belum terpasang; uji PDF dilewati")
	}
	p, sb := siapkanSBBK(t)
	d := DataSBBKDari(p.Lk, sb, p.Now())
	if d.No != sb.Nomor || d.Total != 3 || len(d.Baris) == 0 || !strings.Contains(d.Kepada, "Palingkau") {
		t.Fatalf("data SBBK = %+v", d)
	}
	d.VerifikasiURL, d.PIN = "https://contoh.id/public/verify-qr/AAAA", "1234"
	svg, err := qrsvg.SVG(d.VerifikasiURL)
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := m.Cetak(context.Background(), "sbbk", d, map[string][]byte{"qr.svg": []byte(svg)})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Error("hasil bukan PDF")
	}
}
