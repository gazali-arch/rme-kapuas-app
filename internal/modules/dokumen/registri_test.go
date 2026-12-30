package dokumen

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// regPalsu menggantikan tabel dokumen_terbit: Daftarkan idempoten per kode, status SAH hanya bergeser ke DIBATALKAN
// atau DIGANTI, dan UbahStatus berlaku untuk semua kode satu dokumen.
type regPalsu struct {
	mu         sync.Mutex
	baris      map[string]*Terdaftar
	gagalBaca  bool
	gagalTulis bool
	tulis      int
	ubah       int
}

func (r *regPalsu) Daftarkan(_ context.Context, rg Ringkasan, terbit time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gagalTulis {
		return errors.New("gagal tulis")
	}
	r.tulis++
	if r.baris == nil {
		r.baris = map[string]*Terdaftar{}
	}
	if rg.Status == "" {
		rg.Status = StatusSah
	}
	if x, ada := r.baris[rg.Info.Kode]; ada {
		if x.Status == StatusSah && rg.Status != StatusSah {
			x.Status, x.Info.Status = rg.Status, rg.Status
		}
		return nil
	}
	rg.Info.Status = rg.Status
	r.baris[rg.Info.Kode] = &Terdaftar{Ringkasan: rg, Terbit: terbit}
	return nil
}

func (r *regPalsu) CariKode(_ context.Context, kode string) (Terdaftar, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gagalBaca {
		return Terdaftar{}, false, errors.New("gagal baca")
	}
	x, ada := r.baris[kode]
	if !ada {
		return Terdaftar{}, false, nil
	}
	return *x, true, nil
}

func (r *regPalsu) UbahStatus(_ context.Context, jenis, nomor, unit, status, alasan string, _ time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ubah++
	var n int64
	for _, x := range r.baris {
		if x.Jenis == jenis && x.Info.Nomor == nomor && x.Unit == unit && x.Status == StatusSah {
			x.Status, x.Info.Status, x.Alasan = status, status, alasan
			n++
		}
	}
	return n, nil
}

func (r *regPalsu) baca(kode string) (Terdaftar, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x, ada := r.baris[kode]; ada {
		return *x, true
	}
	return Terdaftar{}, false
}

// Kode di registri ditemukan tanpa dokumen sumber di memori (di luar jendela): ringkasan tampil, PIN diperiksa dengan
// batas percobaan yang sama, dan rincian belum tersedia daring.
func TestRegistriDokumenLuarJendela(t *testing.T) {
	p, _ := siapkanSBBK(t)
	reg := &regPalsu{}
	p.Reg = reg
	const no = "KW/MANTANGAI/2026/01/0007"
	kode := p.Pen.Kode(JenisKuitansi, no)
	if err := reg.Daftarkan(context.Background(), Ringkasan{Jenis: JenisKuitansi, Unit: "pkm-mantangai", Info: Info{
		Kode: kode, Jenis: "Kuitansi Retribusi", Nomor: no, Faskes: "Puskesmas Mantangai", NamaSamar: "A*** B***", SidikSah: true, Ditandatangani: true}}, p.Now()); err != nil {
		t.Fatal(err)
	}
	in, ok, err := p.Periksa(kode)
	if err != nil || !ok || in.Nomor != no || in.Status != StatusSah || !in.SidikSah || len(in.Rincian) != 0 {
		t.Fatalf("Periksa = %+v ok=%v err=%v", in, ok, err)
	}
	if _, err := p.BukaRincian(kode, "0000"); !errors.Is(err, ErrPIN) {
		t.Errorf("PIN salah = %v, want ErrPIN", err)
	}
	if _, err := p.BukaRincian(kode, p.Pen.PIN(JenisKuitansi, no)); !errors.Is(err, ErrRincianLuarJendela) {
		t.Errorf("PIN benar di luar jendela = %v, want ErrRincianLuarJendela", err)
	}
	for range maksGagal {
		_, _ = p.BukaRincian(kode, "0000")
	}
	if _, err := p.BukaRincian(kode, p.Pen.PIN(JenisKuitansi, no)); !errors.Is(err, ErrTerblokir) {
		t.Errorf("setelah %d PIN salah = %v, want ErrTerblokir", maksGagal, err)
	}
	// Kode yang tidak terdaftar dan tidak ada di memori, atau panjangnya salah, tidak ditemukan tanpa galat.
	for _, k := range []string{p.Pen.Kode(JenisKuitansi, "KW/LAIN"), "pendek", ""} {
		if _, ok, err := p.Periksa(k); ok || err != nil {
			t.Errorf("Periksa(%q) ok=%v err=%v, want tidak ditemukan tanpa galat", k, ok, err)
		}
	}
}

// Registri tidak terbaca: galatnya ErrRegistri (bukan "tidak ditemukan"), termasuk untuk kode yang ada di memori.
func TestRegistriGagalBacaGagalTertutup(t *testing.T) {
	p, sb := siapkanSBBK(t)
	p.Reg = &regPalsu{gagalBaca: true}
	kode := p.Pen.Kode(JenisSBBK, sb.Nomor)
	if _, ok, err := p.Periksa(kode); ok || !errors.Is(err, ErrRegistri) {
		t.Errorf("Periksa = ok %v err %v, want ErrRegistri", ok, err)
	}
	if _, ok := p.Cari(kode); ok {
		t.Error("Cari menemukan dokumen saat registri tidak terbaca")
	}
	if _, err := p.BukaRincian(kode, p.Pen.PIN(JenisSBBK, sb.Nomor)); !errors.Is(err, ErrRegistri) {
		t.Errorf("BukaRincian = %v, want ErrRegistri", err)
	}
}

// Dokumen yang dicetak sebelum registri ada didaftarkan saat pertama diverifikasi (pengisian malas) dengan status
// aktualnya, dan verifikasi berikutnya dilayani registri tanpa menulis ulang.
func TestRegistriPengisianMalas(t *testing.T) {
	p, sb := siapkanSBBK(t)
	reg := &regPalsu{}
	p.Reg = reg
	kode := p.Pen.Kode(JenisSBBK, sb.Nomor)
	in, ok, err := p.Periksa(kode)
	if err != nil || !ok || in.Nomor != sb.Nomor || in.Status != StatusSah {
		t.Fatalf("Periksa = %+v ok=%v err=%v", in, ok, err)
	}
	x, ada := reg.baca(kode)
	if !ada || x.Jenis != JenisSBBK || x.Unit != apotek.UnitGFK || x.Status != StatusSah || x.Info.Faskes != NamaGFK || len(x.Info.Rincian) != 0 {
		t.Fatalf("baris malas = %+v ada=%v", x, ada)
	}
	if _, ok, _ := p.Periksa(kode); !ok || reg.tulis != 1 {
		t.Errorf("verifikasi kedua: ok=%v penulisan=%d, want 1", ok, reg.tulis)
	}
	// Kegagalan menulis pada pengisian malas tidak menggagalkan verifikasi.
	p2, sb2 := siapkanSBBK(t)
	p2.Reg = &regPalsu{gagalTulis: true}
	if _, ok, err := p2.Periksa(p2.Pen.Kode(JenisSBBK, sb2.Nomor)); !ok || err != nil {
		t.Errorf("pengisian malas gagal tulis: ok=%v err=%v, want verifikasi tetap berhasil", ok, err)
	}
}

// SBBK yang dikoreksi menandai semua versi cetaknya DIBATALKAN. Dikoreksi sebelum pernah dicetak: UbahStatus nol baris
// bukan galat, dan pendaftaran berikutnya menulis status aktual (DIBATALKAN), bukan SAH.
func TestRegistriSBBKDikoreksi(t *testing.T) {
	ctx := context.Background()
	oleh := audit.Pelaku{UserID: "u1", Peran: "gfk", FacilityID: apotek.UnitGFK}
	pasang := func(p *Pemeriksa, reg *regPalsu) {
		p.Reg = reg
		p.Apotek.SetSBBKDikoreksi(func(ctx context.Context, nomor, unit string, waktu time.Time) error {
			_, err := reg.UbahStatus(ctx, JenisSBBK, nomor, unit, StatusDibatalkan, AlasanSBBKDikoreksi, waktu)
			return err
		})
	}

	// Sudah terdaftar, lalu dikoreksi.
	p, sb := siapkanSBBK(t)
	reg := &regPalsu{}
	pasang(p, reg)
	kode := p.Pen.Kode(JenisSBBK, sb.Nomor)
	if _, ok, _ := p.Periksa(kode); !ok {
		t.Fatal("SBBK tidak ditemukan")
	}
	if _, err := p.Apotek.KoreksiSBBK(ctx, sb.Nomor, "Salah tujuan pengiriman", "Petugas GFK", oleh); err != nil {
		t.Fatalf("KoreksiSBBK: %v", err)
	}
	if x, _ := reg.baca(kode); x.Status != StatusDibatalkan || x.Alasan != AlasanSBBKDikoreksi {
		t.Errorf("setelah koreksi: status %q alasan %q", x.Status, x.Alasan)
	}
	if in, ok, _ := p.Periksa(kode); !ok || in.Status != StatusDibatalkan || in.Berlaku() {
		t.Errorf("Periksa setelah koreksi = %+v ok=%v", in, ok)
	}

	// Dikoreksi sebelum pernah terdaftar.
	p2, sb2 := siapkanSBBK(t)
	reg2 := &regPalsu{}
	pasang(p2, reg2)
	if _, err := p2.Apotek.KoreksiSBBK(ctx, sb2.Nomor, "Salah tujuan pengiriman", "Petugas GFK", oleh); err != nil {
		t.Fatalf("KoreksiSBBK: %v", err)
	}
	if reg2.ubah != 1 || len(reg2.baris) != 0 {
		t.Fatalf("UbahStatus dipanggil %d kali, baris %d; want 1 panggilan tanpa baris dan tanpa galat", reg2.ubah, len(reg2.baris))
	}
	kode2 := p2.Pen.Kode(JenisSBBK, sb2.Nomor)
	if in, ok, _ := p2.Periksa(kode2); !ok || in.Status != StatusDibatalkan {
		t.Fatalf("Periksa SBBK terkoreksi = %+v ok=%v", in, ok)
	}
	if x, ada := reg2.baca(kode2); !ada || x.Status != StatusDibatalkan {
		t.Errorf("baris malas SBBK terkoreksi = %+v ada=%v, want DIBATALKAN", x, ada)
	}
}

// Registri tidak dapat ditandai: koreksi ditolak (gagal-tertutup), SBBK belum dikoreksi dan tidak ada stok yang bergerak;
// setelah registri pulih, koreksi yang sama berhasil.
func TestRegistriSBBKDikoreksiGagalTertutup(t *testing.T) {
	p, sb := siapkanSBBK(t)
	rusak := true
	reg := &regPalsu{}
	p.Apotek.SetSBBKDikoreksi(func(ctx context.Context, nomor, unit string, waktu time.Time) error {
		if rusak {
			return errors.New("registri mati")
		}
		_, err := reg.UbahStatus(ctx, JenisSBBK, nomor, unit, StatusDibatalkan, AlasanSBBKDikoreksi, waktu)
		return err
	})
	oleh := audit.Pelaku{UserID: "u1", Peran: "gfk", FacilityID: apotek.UnitGFK}
	stokTujuan := p.Apotek.Stok(sb.Tujuan)
	if _, err := p.Apotek.KoreksiSBBK(context.Background(), sb.Nomor, "Salah tujuan pengiriman", "Petugas GFK", oleh); !errors.Is(err, apotek.ErrRegistriSBBK) {
		t.Fatalf("KoreksiSBBK saat registri rusak = %v, want ErrRegistriSBBK", err)
	}
	if _, ada := p.Apotek.SBBKKoreksiBySBBK(sb.Nomor); ada {
		t.Error("koreksi tersimpan walau registri gagal")
	}
	if got := p.Apotek.Stok(sb.Tujuan); len(got) != len(stokTujuan) || (len(got) > 0 && got[0].Jumlah != stokTujuan[0].Jumlah) {
		t.Error("stok berubah walau koreksi ditolak")
	}
	rusak = false
	if _, err := p.Apotek.KoreksiSBBK(context.Background(), sb.Nomor, "Salah tujuan pengiriman", "Petugas GFK", oleh); err != nil {
		t.Fatalf("koreksi setelah registri pulih: %v", err)
	}
}
