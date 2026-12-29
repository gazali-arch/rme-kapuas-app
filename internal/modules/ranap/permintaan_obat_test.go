package ranap_test

import (
	"context"
	"errors"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func rawatUjiObat(t *testing.T) (*ranap.Store, *rajal.Catalog, ranap.Rawat, loket.Unit) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	rj := rajal.NewStore(lk, cat)
	s := ranap.NewStore(rj, master(t))
	u := lk.UnitByID("pkm-mantangai")
	oleh := audit.Sebagai("dokter")
	k, err := lk.DaftarKunjungan(u, "P-0008", "UGD", "dr. Jaga Contoh", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rj.Simpan(k.ID, "akhir", map[string]string{"rtl": ranap.RTLRawatInap}, nil, oleh); err != nil {
		t.Fatal(err)
	}
	r, err := s.Masuk(context.Background(), u, k.ID, "U-1", "dr. Jaga Contoh", "Dehidrasi", false, "Ns. Uji", oleh)
	if err != nil {
		t.Fatal(err)
	}
	return s, cat, r, u
}

// Permintaan obat: item dari katalog (kode KFA atau nama), validasi, status, pembatalan, dan pembatalan otomatis saat pulang.
func TestPermintaanObatRawatInap(t *testing.T) {
	s, cat, r, u := rawatUjiObat(t)
	ctx, oleh := context.Background(), audit.Sebagai("dokter")
	kfa := cat.KFAPaket()[0]
	obat, ok := cat.Obat(kfa)
	if !ok {
		t.Fatalf("obat paket %s tidak ada", kfa)
	}

	// Isian tidak sah ditolak dan tidak menyimpan apa pun.
	for nama, in := range map[string][]ranap.IsianObat{
		"kosong":         {{}},
		"obat tak ada":   {{Obat: "ZZZ-tidak-ada", Dosis: "1", Aturan: "1x", Jumlah: "3"}},
		"tanpa dosis":    {{Obat: kfa, Dosis: "", Aturan: "1x", Jumlah: "3"}},
		"jumlah nol":     {{Obat: kfa, Dosis: "1", Aturan: "1x", Jumlah: "0"}},
		"jumlah huruf":   {{Obat: kfa, Dosis: "1", Aturan: "1x", Jumlah: "tiga"}},
		"jumlah terlalu": {{Obat: kfa, Dosis: "1", Aturan: "1x", Jumlah: "1000"}},
	} {
		if _, err := s.BuatPermintaanObat(ctx, r.ID, u.ID, in, "", "dr. Uji", "dokter", oleh); err == nil {
			t.Errorf("%s: isian tidak sah diterima", nama)
		}
	}
	if x, _ := s.Get(r.ID); len(x.PermintaanObat) != 0 {
		t.Fatalf("isian tidak sah menyimpan %d permintaan", len(x.PermintaanObat))
	}

	// Baris kosong dilewati; nama lengkap atau kode KFA sama-sama dikenali.
	id, err := s.BuatPermintaanObat(ctx, r.ID, u.ID, []ranap.IsianObat{{}, {Obat: kfa, Dosis: "500 mg", Aturan: "3x sehari", Jumlah: "10"}, {Obat: obat.Nama, Dosis: "1 tab", Aturan: "malam", Jumlah: "5"}},
		"Cek alergi", "dr. Uji", "dokter", oleh)
	if err != nil {
		// Nama yang sama dengan beberapa sediaan boleh ditolak sebagai kembar; ulangi tanpa baris nama.
		if !errors.Is(err, ranap.ErrObatKembar) {
			t.Fatal(err)
		}
		id, err = s.BuatPermintaanObat(ctx, r.ID, u.ID, []ranap.IsianObat{{Obat: kfa, Dosis: "500 mg", Aturan: "3x sehari", Jumlah: "10"}}, "Cek alergi", "dr. Uji", "dokter", oleh)
		if err != nil {
			t.Fatal(err)
		}
	}
	x, _ := s.Get(r.ID)
	if len(x.PermintaanObat) != 1 || id != "O1" || x.PermintaanObat[0].Status != ranap.ObatMenunggu || x.PermintaanObat[0].Item[0].Kfa != kfa || x.PermintaanObat[0].Item[0].Jumlah != 10 {
		t.Fatalf("permintaan = %+v", x.PermintaanObat)
	}
	if ranap.KunciSerah(r.ID, id) != r.ID+"/O1" {
		t.Error("KunciSerah tidak sesuai")
	}

	// Pembatalan wajib beralasan dan hanya untuk yang menunggu.
	if err := s.BatalkanPermintaanObat(ctx, r.ID, u.ID, id, "", "dr. Uji", oleh); !errors.Is(err, ranap.ErrWajib) {
		t.Errorf("batal tanpa alasan = %v, want ErrWajib", err)
	}
	if err := s.BatalkanPermintaanObat(ctx, r.ID, u.ID, "O9", "salah", "dr. Uji", oleh); !errors.Is(err, ranap.ErrPermintaanTidak) {
		t.Errorf("batal ID tak ada = %v", err)
	}
	if err := s.BatalkanPermintaanObat(ctx, r.ID, u.ID, id, "dosis salah", "dr. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.TandaiObatDiserahkan(ctx, r.ID, u.ID, id, "Ns. Uji", "Apt. Uji", nil, oleh); !errors.Is(err, ranap.ErrPermintaanSelesai) {
		t.Errorf("serah permintaan batal = %v, want ErrPermintaanSelesai", err)
	}

	// Diserahkan: tidak bisa dibatalkan; permintaan yang masih menunggu dibatalkan otomatis saat pasien pulang.
	id2, err := s.BuatPermintaanObat(ctx, r.ID, u.ID, []ranap.IsianObat{{Obat: kfa, Dosis: "1", Aturan: "1x", Jumlah: "2"}}, "", "dr. Uji", "dokter", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TandaiObatDiserahkan(ctx, r.ID, u.ID, id2, "Ns. Uji", "Apt. Uji", nil, oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.BatalkanPermintaanObat(ctx, r.ID, u.ID, id2, "x", "dr. Uji", oleh); !errors.Is(err, ranap.ErrPermintaanSelesai) {
		t.Errorf("batal permintaan terserah = %v", err)
	}
	id3, err := s.BuatPermintaanObat(ctx, r.ID, u.ID, []ranap.IsianObat{{Obat: kfa, Dosis: "1", Aturan: "1x", Jumlah: "2"}}, "", "dr. Uji", "dokter", oleh)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Pulangkan(ctx, r.ID, u.ID, ranap.IsianPulang{Cara: "SEMBUH", Kondisi: "Baik", Resume: "Membaik", DxKode: []string{"A09"}}, "dr. Uji", nil, oleh); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	st := map[string]string{}
	for _, p := range x.PermintaanObat {
		st[p.ID] = p.Status
	}
	if st["O1"] != ranap.ObatBatal || st[id2] != ranap.ObatDiserahkan || st[id3] != ranap.ObatBatal {
		t.Errorf("status setelah pulang = %v, want O1 batal, %s diserahkan, %s batal", st, id2, id3)
	}
	if _, err := s.BuatPermintaanObat(ctx, r.ID, u.ID, []ranap.IsianObat{{Obat: kfa, Dosis: "1", Aturan: "1x", Jumlah: "2"}}, "", "dr. Uji", "dokter", oleh); !errors.Is(err, ranap.ErrTerkunci) {
		t.Errorf("permintaan setelah pulang = %v, want ErrTerkunci", err)
	}
}

// Permintaan yang stoknya sudah dipotong Apotek (CekSerah) tidak boleh dibatalkan walau penandaan belum selesai.
func TestPermintaanObatTidakBisaBatalSetelahApotekMemotongStok(t *testing.T) {
	s, cat, r, u := rawatUjiObat(t)
	ctx, oleh := context.Background(), audit.Sebagai("dokter")
	id, err := s.BuatPermintaanObat(ctx, r.ID, u.ID, []ranap.IsianObat{{Obat: cat.KFAPaket()[0], Dosis: "1", Aturan: "1x", Jumlah: "2"}}, "", "dr. Uji", "dokter", oleh)
	if err != nil {
		t.Fatal(err)
	}
	s.CekSerah = func(kunci string) bool { return kunci == ranap.KunciSerah(r.ID, id) }
	if err := s.BatalkanPermintaanObat(ctx, r.ID, u.ID, id, "salah", "dr. Uji", oleh); !errors.Is(err, ranap.ErrPermintaanSelesai) {
		t.Errorf("batal saat Apotek sudah memotong stok = %v, want ErrPermintaanSelesai", err)
	}
	if x, _ := s.Get(r.ID); x.PermintaanObat[0].Status != ranap.ObatMenunggu {
		t.Errorf("status = %s, harus tetap MENUNGGU", x.PermintaanObat[0].Status)
	}
	// Kekurangan stok tercatat pada penandaan.
	if err := s.TandaiObatDiserahkan(ctx, r.ID, u.ID, id, "Ns. Uji", "Apt. Uji", []string{"Obat A"}, oleh); err != nil {
		t.Fatal(err)
	}
	if x, _ := s.Get(r.ID); len(x.PermintaanObat[0].Serah.Kurang) != 1 || x.PermintaanObat[0].Serah.Kurang[0] != "Obat A" {
		t.Errorf("kekurangan tidak tercatat: %+v", x.PermintaanObat[0].Serah)
	}
}
