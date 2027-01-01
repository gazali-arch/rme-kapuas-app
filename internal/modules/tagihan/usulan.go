package tagihan

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
)

// FungsiTarif mencari tarif Perda menurut kode.
type FungsiTarif func(kode string) (loket.Tarif, bool)

var bulanSingkat = []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func tanggalTeks(t time.Time) string {
	t = t.In(loket.WIB)
	return fmt.Sprintf("%d %s %d", t.Day(), bulanSingkat[t.Month()], t.Year())
}

func buatItem(t loket.Tarif, qty int, asal string) Item {
	return Item{Kode: t.Kode, Uraian: t.Uraian, Satuan: t.Satuan, Tarif: t.Tarif, Qty: qty, Jumlah: t.Tarif * qty, Asal: asal}
}

// hariVisite mengembalikan tanggal (WIB, terurut) yang memuat CPPT dokter selama rawatan. Hanya tanggal yang dipakai;
// isi CPPT tidak pernah dibaca.
func hariVisite(r ranap.Rawat) []time.Time {
	awal := r.Masuk.In(loket.WIB).Format("2006-01-02")
	akhir := r.Pulang.Waktu.In(loket.WIB).Format("2006-01-02")
	ada := map[string]time.Time{}
	for _, c := range r.CPPT {
		if c.Profesi != "DOKTER" {
			continue
		}
		w := c.Waktu.In(loket.WIB)
		k := w.Format("2006-01-02")
		if k < awal || k > akhir {
			continue
		}
		ada[k] = time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, loket.WIB)
	}
	out := make([]time.Time, 0, len(ada))
	for _, t := range ada {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// Otomatis menghitung komponen otomatis dari catatan rawat inap yang sudah dipulangkan: administrasi (E.1), kamar
// (E.2) dan gizi (E.3) per hari rawat, kamar bersalin (E.4) per hari pada rawat kebidanan, serta visite dokter dari hari
// ber-CPPT dokter (hari kerja E.10, Sabtu dan Minggu E.11). Hari kerja yang jatuh pada tanggal merah tetap dihitung
// sebagai hari kerja dan diberi catatan "perlu konfirmasi" agar Kasir dapat mengoreksinya.
func (a *Aturan) Otomatis(r ranap.Rawat, tarif FungsiTarif) ([]Item, error) {
	if r.Pulang == nil {
		return nil, ErrBelumPulang
	}
	hari := r.HariRawat(r.Pulang.Waktu)
	var out []Item
	tambah := func(kode string, qty int, catatan string, perlu bool) error {
		if qty < 1 {
			return nil
		}
		t, ok := tarif(kode)
		if !ok {
			return fmt.Errorf("tarif %s tidak ada: %w", kode, ErrTarifTakDikenal)
		}
		it := buatItem(t, qty, AsalOtomatis)
		it.Catatan, it.Perlu = catatan, perlu
		out = append(out, it)
		return nil
	}
	if err := tambah(a.Administrasi, 1, "", false); err != nil {
		return nil, err
	}
	if err := tambah(a.Kamar, hari, "", false); err != nil {
		return nil, err
	}
	if err := tambah(a.Gizi, hari, "", false); err != nil {
		return nil, err
	}
	if r.Kebidanan {
		if err := tambah(a.KamarBersalin, hari, "", false); err != nil {
			return nil, err
		}
	}
	var kerja, libur []time.Time
	var merah []string
	for _, d := range hariVisite(r) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			libur = append(libur, d)
			continue
		}
		kerja = append(kerja, d)
		if ket, ok := a.Libur(d); ok {
			merah = append(merah, tanggalTeks(d)+" ("+ket+")")
		}
	}
	// Sumber hitungan visite disebut pada baris: tanggal diambil dari CPPT yang penulisnya memilih profesi dokter (isian
	// itu belum diverifikasi terhadap peran akun). Kasir tidak melihat isi CPPT, jadi keterangan ini yang dapat ditinjau.
	sumber := func(ds []time.Time) string {
		var t []string
		for _, d := range ds {
			t = append(t, tanggalTeks(d))
		}
		return "Dihitung dari tanggal CPPT berprofesi dokter (isian profesi belum diverifikasi): " + strings.Join(t, ", ")
	}
	catatanKerja := ""
	if len(kerja) > 0 {
		catatanKerja = sumber(kerja)
	}
	if len(merah) > 0 {
		catatanKerja += ". Perlu konfirmasi, tanggal merah dihitung sebagai hari kerja: " + strings.Join(merah, ", ")
	}
	if err := tambah(a.VisiteKerja, len(kerja), catatanKerja, len(merah) > 0); err != nil {
		return nil, err
	}
	catatanLibur := ""
	if len(libur) > 0 {
		catatanLibur = sumber(libur)
	}
	if err := tambah(a.VisiteLibur, len(libur), catatanLibur, false); err != nil {
		return nil, err
	}
	return out, nil
}

// PaketObat menentukan kode paket obat (P.1 sampai P.3) dari daftar obat satu permintaan.
type PaketObat func(resep []rajal.Resep) string

// ObatBersih mengembalikan obat satu permintaan yang benar-benar menjadi tanggungan pasien: obat yang diserahkan Apotek
// dikurangi yang stoknya tidak mencukupi saat serah. Titik perluasan retur obat rawat inap (Gelombang 2b): jumlah
// yang diretur dikurangkan di sini, dan permintaan yang habis diretur tidak lagi menghasilkan baris tagihan.
func ObatBersih(p ranap.PermintaanObat) []rajal.Resep {
	kurang := map[string]bool{}
	if p.Serah != nil {
		for _, n := range p.Serah.Kurang {
			kurang[n] = true
		}
	}
	var out []rajal.Resep
	for _, it := range p.Item {
		if it.Jumlah > 0 && !it.TebusLuar && !kurang[it.Nama] {
			out = append(out, it)
		}
	}
	return out
}

// Obat menghitung baris obat: satu paket Perda (P.1 sampai P.3) per permintaan berstatus DISERAHKAN, dihitung dari
// jumlah bersih (ObatBersih). Baris membawa ref = ID permintaan supaya dapat disinkronkan tanpa menyentuh baris Kasir.
func Obat(r ranap.Rawat, paket PaketObat, tarif FungsiTarif) ([]Item, error) {
	var out []Item
	for _, p := range r.PermintaanObat {
		if p.Status != ranap.ObatDiserahkan {
			continue
		}
		bersih := ObatBersih(p)
		if len(bersih) == 0 {
			continue
		}
		kode := paket(bersih)
		if kode == "" {
			continue
		}
		t, ok := tarif(kode)
		if !ok {
			return nil, fmt.Errorf("tarif %s tidak ada: %w", kode, ErrTarifTakDikenal)
		}
		it := buatItem(t, 1, AsalObat)
		it.Ref = p.ID
		if len(bersih) > rajal.MaksJenisPaket {
			it.Catatan = fmt.Sprintf("%d jenis obat, melebihi %d jenis per paket; periksa", len(bersih), rajal.MaksJenisPaket)
			it.Perlu = true
		}
		out = append(out, it)
	}
	return out, nil
}

// SinkronObat mengganti seluruh baris berasal OBAT pada items dengan baris obat terbaru dan mengembalikan rincian baru
// serta apakah ada yang berubah. Baris OTOMATIS dan MANUAL tidak disentuh.
func SinkronObat(items, obat []Item) ([]Item, bool) {
	var lama []Item
	out := make([]Item, 0, len(items)+len(obat))
	for _, it := range items {
		if it.Asal == AsalObat {
			lama = append(lama, it)
			continue
		}
		out = append(out, it)
	}
	if samaItem(lama, obat) {
		return items, false
	}
	return append(out, obat...), true
}

func samaItem(a, b []Item) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
