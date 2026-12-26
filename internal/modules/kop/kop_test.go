package kop

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

var unitUji = loket.Unit{ID: "pkm-palingkau", Nama: "Puskesmas Palingkau", Kode: "1000105173", Alamat: "Jl. Pemuda Km. 24"}

func isianSah() Isian {
	return Isian{Model: ModelPemerintah, Pemerintah: BawaanPemerintah, Dinas: BawaanDinas, Nama: "UPT Puskesmas Palingkau",
		Alamat: "Jl. Pemuda Km. 24", Telepon: "(0513) 123-456", Email: "pkm@kapuaskab.go.id", Situs: "pkm.kapuaskab.go.id",
		TampilKode: true, LogoKiri: LogoKabupaten, LogoKanan: LogoPuskesmas}
}

func TestPeriksaIsianSah(t *testing.T) {
	in, g := Periksa(isianSah(), false)
	if len(g) != 0 || in.Nama != "UPT Puskesmas Palingkau" {
		t.Fatalf("isian sah ditolak: %v", g)
	}
	// Telepon, email, dan situs boleh kosong; spasi ganda dirapikan.
	k := isianSah()
	k.Telepon, k.Email, k.Situs, k.Nama = "", "", "", "  UPT   Puskesmas  Palingkau "
	in, g = Periksa(k, false)
	if len(g) != 0 || in.Nama != "UPT Puskesmas Palingkau" {
		t.Fatalf("isian opsional kosong: %v %q", g, in.Nama)
	}
}

func TestPeriksaGalatPerKolom(t *testing.T) {
	panjang := func(n int) string { return strings.Repeat("a", n) }
	kasus := []struct {
		nama, kolom string
		ubah        func(*Isian)
		pesan       string
	}{
		{"model tak dikenal", "model", func(i *Isian) { i.Model = "bebas" }, "Pilih salah satu model"},
		{"model kosong", "model", func(i *Isian) { i.Model = "" }, "Pilih salah satu model"},
		{"nama kosong", "nama", func(i *Isian) { i.Nama = "  " }, "Nama tampil wajib diisi"},
		{"nama terlalu panjang", "nama", func(i *Isian) { i.Nama = panjang(MaksNama + 1) }, "paling banyak 80 karakter"},
		{"pemerintah panjang", "pemerintah", func(i *Isian) { i.Pemerintah = panjang(MaksPemerintah + 1) }, "paling banyak 60"},
		{"dinas panjang", "dinas", func(i *Isian) { i.Dinas = panjang(MaksDinas + 1) }, "paling banyak 60"},
		{"alamat panjang", "alamat", func(i *Isian) { i.Alamat = panjang(MaksAlamat + 1) }, "paling banyak 200"},
		{"alamat baris baru", "alamat", func(i *Isian) { i.Alamat = "Jl. A\nJl. B" }, "baris baru"},
		{"telepon huruf", "telepon", func(i *Isian) { i.Telepon = "0513-abc" }, "hanya boleh berisi angka"},
		{"telepon tanpa angka", "telepon", func(i *Isian) { i.Telepon = "+ - ()" }, "hanya boleh berisi angka"},
		{"telepon panjang", "telepon", func(i *Isian) { i.Telepon = strings.Repeat("1", MaksTelepon+1) }, "paling banyak 30"},
		{"email tanpa at", "email", func(i *Isian) { i.Email = "pkm.kapuaskab.go.id" }, "Format email"},
		{"email dua at", "email", func(i *Isian) { i.Email = "a@b@c.id" }, "Format email"},
		{"email tanpa titik", "email", func(i *Isian) { i.Email = "a@localhost" }, "Format email"},
		{"email spasi", "email", func(i *Isian) { i.Email = "a b@c.id" }, "Format email"},
		{"email panjang", "email", func(i *Isian) { i.Email = panjang(MaksEmail) + "@x.id" }, "paling banyak 80"},
		{"situs spasi", "situs", func(i *Isian) { i.Situs = "pkm kapuas.go.id" }, "Situs web tidak sah"},
		{"situs tanpa titik", "situs", func(i *Isian) { i.Situs = "localhost" }, "Situs web tidak sah"},
		{"logo kiri liar", "logo_kiri", func(i *Isian) { i.LogoKiri = "../../etc/passwd" }, "Pilih salah satu pilihan logo"},
		{"logo kanan liar", "logo_kanan", func(i *Isian) { i.LogoKanan = "svg" }, "Pilih salah satu pilihan logo"},
		{"logo kiri unggah tanpa berkas", "logo_kiri", func(i *Isian) { i.LogoKiri = LogoUnggah }, "Unggah berkas logo"},
		{"logo kanan unggah tanpa berkas", "logo_kanan", func(i *Isian) { i.LogoKanan = LogoUnggah }, "Unggah berkas logo"},
	}
	for _, k := range kasus {
		in := isianSah()
		k.ubah(&in)
		_, g := Periksa(in, false)
		if !strings.Contains(g[k.kolom], k.pesan) {
			t.Errorf("%s: galat[%s] = %q, want memuat %q (semua: %v)", k.nama, k.kolom, g[k.kolom], k.pesan, g)
		}
	}
	// Logo unggahan yang tidak dipakai model tidak menjadi galat.
	in := isianSah()
	in.Model, in.LogoKiri = ModelSederhana, LogoUnggah
	if _, g := Periksa(in, false); len(g) != 0 {
		t.Errorf("model Sederhana mengabaikan logo: %v", g)
	}
	// Batas tepat diterima, dihitung dalam rune (bukan byte).
	in = isianSah()
	in.Nama = strings.Repeat("é", MaksNama)
	if _, g := Periksa(in, false); g["nama"] != "" {
		t.Errorf("80 rune beraksen harus diterima: %v", g)
	}
	// Dengan logo tersimpan, pilihan unggah sah.
	in = isianSah()
	in.LogoKiri = LogoUnggah
	if _, g := Periksa(in, true); len(g) != 0 {
		t.Errorf("unggah dengan logo tersimpan: %v", g)
	}
}

func gambar(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 90, A: 255}) // #nosec G115 -- uji, nilai dipotong sengaja
		}
	}
	return img
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, gambar(w, h)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// jpegBerEXIF menyisipkan segmen APP1 "Exif" berisi penanda lokasi tepat setelah SOI.
func jpegBerEXIF(t *testing.T, w, h int, rahasia string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, gambar(w, h), &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	isi := append([]byte("Exif\x00\x00"), []byte("GPS:"+rahasia)...)
	seg := []byte{0xff, 0xe1, byte((len(isi) + 2) >> 8), byte(len(isi) + 2)} // #nosec G115 -- uji
	seg = append(seg, isi...)
	out := append([]byte{}, b.Bytes()[:2]...)
	out = append(out, seg...)
	return append(out, b.Bytes()[2:]...)
}

// pngBerTeks menyisipkan potongan tEXt (metadata) sebelum IDAT dan data liar setelah IEND.
func pngBerTeks(t *testing.T, w, h int, rahasia string) []byte {
	t.Helper()
	asli := pngBytes(t, w, h)
	idat := bytes.Index(asli, []byte("IDAT")) - 4
	data := []byte("Comment\x00" + rahasia)
	potong := make([]byte, 8, 8+len(data)+4)
	binary.BigEndian.PutUint32(potong, uint32(len(data))) // #nosec G115 -- uji
	copy(potong[4:], "tEXt")
	potong = append(potong, data...)
	crc := make([]byte, 4)
	binary.BigEndian.PutUint32(crc, crc32.ChecksumIEEE(potong[4:]))
	potong = append(potong, crc...)
	out := append([]byte{}, asli[:idat]...)
	out = append(out, potong...)
	out = append(out, asli[idat:]...)
	return append(out, []byte("EKOR-"+rahasia)...)
}

func TestProsesLogoDiterimaDanDikodeUlangTanpaMetadata(t *testing.T) {
	const rahasia = "LOKASI-RAHASIA-7f3a"
	for nama, masuk := range map[string][]byte{
		"png":         pngBytes(t, 200, 120),
		"png+teks":    pngBerTeks(t, 200, 120, rahasia),
		"jpeg+exif":   jpegBerEXIF(t, 200, 120, rahasia),
		"batas atas":  pngBytes(t, MaksLogoSisi, 40),
		"batas bawah": pngBytes(t, MinLogoSisi, MinLogoSisi),
	} {
		keluar, err := ProsesLogo(masuk)
		if err != nil {
			t.Fatalf("%s: %v", nama, err)
		}
		if !bytes.HasPrefix(keluar, magicPNG) {
			t.Errorf("%s: keluaran bukan PNG", nama)
		}
		for _, larang := range []string{rahasia, "EKOR-", "Exif", "tEXt", "GPS:"} {
			if bytes.Contains(keluar, []byte(larang)) {
				t.Errorf("%s: keluaran masih memuat %q", nama, larang)
			}
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(keluar))
		if err != nil {
			t.Fatalf("%s: keluaran tak terbaca: %v", nama, err)
		}
		asli, _, _ := image.DecodeConfig(bytes.NewReader(masuk))
		if cfg.Width != asli.Width || cfg.Height != asli.Height {
			t.Errorf("%s: ukuran berubah %dx%d -> %dx%d", nama, asli.Width, asli.Height, cfg.Width, cfg.Height)
		}
	}
	if m := jpegBerEXIF(t, 64, 64, rahasia); !bytes.Contains(m, []byte(rahasia)) {
		t.Fatal("uji tidak sahih: masukan JPEG tidak memuat EXIF")
	}
}

func TestProsesLogoDitolak(t *testing.T) {
	var gifB bytes.Buffer
	if err := gif.Encode(&gifB, gambar(64, 64), nil); err != nil {
		t.Fatal(err)
	}
	var besar bytes.Buffer // PNG sah tetapi hasil encode ulang melebihi 1 MB: derau tak termampatkan
	derau := image.NewNRGBA(image.Rect(0, 0, MaksLogoSisi, MaksLogoSisi))
	seed := uint32(12345)
	for i := range derau.Pix {
		seed = seed*1664525 + 1013904223
		derau.Pix[i] = byte(seed >> 24)
	}
	for q := 60; q >= 5 && (besar.Len() == 0 || besar.Len() > MaksLogoByte); q -= 5 { // kualitas tertinggi yang masih <= 1 MB
		besar.Reset()
		if err := jpeg.Encode(&besar, derau, &jpeg.Options{Quality: q}); err != nil {
			t.Fatal(err)
		}
	}
	kasus := []struct {
		nama string
		isi  []byte
		want error
	}{
		{"SVG", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><rect width="64" height="64"/></svg>`), ErrLogoFormat},
		{"SVG berawalan XML", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`), ErrLogoFormat},
		{"GIF", gifB.Bytes(), ErrLogoFormat},
		{"berkas palsu .png (teks)", []byte("ini bukan gambar sama sekali, hanya diberi nama logo.png"), ErrLogoFormat},
		{"PDF", []byte("%PDF-1.7\n..."), ErrLogoFormat},
		{"kosong", nil, ErrLogoFormat},
		{"magic PNG isi sampah", append(append([]byte{}, magicPNG...), []byte("sampah sampah sampah")...), ErrLogoRusak},
		{"magic JPEG isi sampah", append(append([]byte{}, magicJPEG...), []byte("sampah sampah sampah")...), ErrLogoRusak},
		{"PNG terpotong", pngBytes(t, 100, 100)[:80], ErrLogoRusak},
		{"lebar melebihi batas", pngBytes(t, MaksLogoSisi+1, 40), ErrLogoDimensi},
		{"tinggi melebihi batas", pngBytes(t, 40, MaksLogoSisi+1), ErrLogoDimensi},
		{"terlalu kecil", pngBytes(t, MinLogoSisi-1, 64), ErrLogoDimensi},
		{"unggahan melebihi 1 MB", append(append([]byte{}, magicPNG...), make([]byte, MaksLogoByte)...), ErrLogoUkuran},
	}
	for _, k := range kasus {
		if _, err := ProsesLogo(k.isi); !errors.Is(err, k.want) {
			t.Errorf("%s: err = %v, want %v", k.nama, err, k.want)
		}
	}
	if besar.Len() > MaksLogoByte {
		t.Fatalf("uji tidak sahih: JPEG derau %d byte", besar.Len())
	}
	if _, err := ProsesLogo(besar.Bytes()); !errors.Is(err, ErrLogoUkuran) {
		t.Errorf("JPEG %d byte yang hasil PNG-nya melebihi 1 MB: err = %v, want ErrLogoUkuran", besar.Len(), err)
	}
}

// penyimpanUji mencatat versi yang ditambahkan; gagal bila diminta.
type penyimpanUji struct {
	tambah []Konfigurasi
	gagal  bool
	muat   []Konfigurasi
}

func (p *penyimpanUji) Tambah(_ context.Context, k Konfigurasi) error {
	if p.gagal {
		return errors.New("database mati")
	}
	p.tambah = append(p.tambah, k)
	return nil
}
func (p *penyimpanUji) Muat(context.Context) ([]Konfigurasi, error) { return p.muat, nil }

func asetUji() fstest.MapFS {
	return fstest.MapFS{
		asetKabupaten: {Data: []byte("PNG-KABUPATEN")},
		asetPuskesmas: {Data: []byte("<svg>PUSKESMAS</svg>")},
	}
}

func TestSusunTanpaKonfigurasiMemakaiBawaan(t *testing.T) {
	s := NewStore(asetUji(), nil)
	d, lamp := s.Susun(unitUji)
	want := Data{Model: ModelSederhana, Nama: "Puskesmas Palingkau", Alamat: "Jl. Pemuda Km. 24", Kode: "1000105173"}
	if d != want || len(lamp) != 0 {
		t.Errorf("bawaan = %+v lampiran %d, want %+v tanpa lampiran", d, len(lamp), want)
	}
	var kosong *Store
	if d2, _ := kosong.Susun(unitUji); d2 != want {
		t.Errorf("Store nil harus memberi bawaan: %+v", d2)
	}
	// Alamat dan kode kosong tercetak "—" seperti perilaku sebelum ada pengaturan kop.
	if d3 := DataBawaan(loket.Unit{Nama: "X"}); d3.Alamat != "—" || d3.Kode != "—" {
		t.Errorf("bawaan tanpa alamat/kode: %+v", d3)
	}
}

func TestSimpanVersiDanSusun(t *testing.T) {
	p := &penyimpanUji{}
	s := NewStore(asetUji(), func() time.Time { return time.Date(2026, 8, 1, 3, 0, 0, 0, time.UTC) })
	if err := s.PakaiPenyimpan(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	in := isianSah()
	k1, err := s.Simpan(context.Background(), unitUji.ID, in, nil, false, "Admin Satu")
	if err != nil || k1.Versi != 1 || k1.Oleh != "Admin Satu" {
		t.Fatalf("simpan 1 = %+v %v", k1, err)
	}
	d, lamp := s.Susun(unitUji)
	if d.Model != ModelPemerintah || d.Pemerintah != BawaanPemerintah || d.Dinas != BawaanDinas || d.Nama != "UPT Puskesmas Palingkau" ||
		d.Telepon != "(0513) 123-456" || d.Email != "pkm@kapuaskab.go.id" || d.Situs != "pkm.kapuaskab.go.id" || d.Kode != "1000105173" ||
		d.LogoKiri != "kop-kiri.png" || d.LogoKanan != "kop-kanan.svg" {
		t.Errorf("data kop = %+v", d)
	}
	if string(lamp["kop-kiri.png"]) != "PNG-KABUPATEN" || string(lamp["kop-kanan.svg"]) != "<svg>PUSKESMAS</svg>" || len(lamp) != 2 {
		t.Errorf("lampiran = %v", lamp)
	}

	// Versi 2: kode disembunyikan, telepon dikosongkan, model Puskesmas (hanya logo kiri), logo unggahan.
	in.Model, in.TampilKode, in.Telepon, in.LogoKiri = ModelPuskesmas, false, "", LogoUnggah
	k2, err := s.Simpan(context.Background(), unitUji.ID, in, []byte("PNG-UNGGAH"), false, "Admin Dua")
	if err != nil || k2.Versi != 2 {
		t.Fatalf("simpan 2 = %+v %v", k2, err)
	}
	d, lamp = s.Susun(unitUji)
	if d.Kode != "" || d.Telepon != "" || d.Pemerintah != "" || d.Dinas != "" || d.LogoKanan != "" || d.LogoKiri != "kop-kiri.png" || string(lamp["kop-kiri.png"]) != "PNG-UNGGAH" || len(lamp) != 1 {
		t.Errorf("data kop v2 = %+v lampiran %v", d, lamp)
	}
	// Logo lama dipertahankan saat tidak ada unggahan baru, dihapus bila diminta.
	in.Model = ModelDuaLogo
	in.LogoKanan = LogoUnggah
	if _, err := s.Simpan(context.Background(), unitUji.ID, in, nil, false, "Admin Dua"); err != nil {
		t.Fatal(err)
	}
	if _, lamp = s.Susun(unitUji); string(lamp["kop-kiri.png"]) != "PNG-UNGGAH" || string(lamp["kop-kanan.png"]) != "PNG-UNGGAH" {
		t.Errorf("logo tersimpan hilang: %v", lamp)
	}
	in.LogoKiri, in.LogoKanan = LogoTanpa, LogoTanpa
	k4, _ := s.Simpan(context.Background(), unitUji.ID, in, nil, true, "Admin Dua")
	if len(k4.Logo) != 0 || k4.Versi != 4 {
		t.Errorf("hapus logo: %+v", k4)
	}
	// Model Sederhana tidak pernah membawa logo atau baris pemerintah.
	in.Model, in.LogoKiri = ModelSederhana, LogoKabupaten
	if _, err := s.Simpan(context.Background(), unitUji.ID, in, nil, false, "Admin Dua"); err != nil {
		t.Fatal(err)
	}
	if d, lamp = s.Susun(unitUji); d.LogoKiri != "" || d.Pemerintah != "" || len(lamp) != 0 {
		t.Errorf("model Sederhana: %+v %v", d, lamp)
	}
	// Setiap simpan menambah baris (append-only), berurutan versinya.
	if len(p.tambah) != 5 {
		t.Fatalf("baris tertambah = %d, want 5", len(p.tambah))
	}
	for i, k := range p.tambah {
		if k.Versi != i+1 || k.Unit != unitUji.ID {
			t.Errorf("baris %d: %+v", i, k)
		}
	}
	// Unit lain tidak terpengaruh.
	if d, _ := s.Susun(loket.Unit{ID: "pkm-dadahup", Nama: "Puskesmas Dadahup"}); d.Model != ModelSederhana || d.Nama != "Puskesmas Dadahup" {
		t.Errorf("unit lain = %+v", d)
	}
}

func TestSimpanGagalMemoriTidakBerubah(t *testing.T) {
	p := &penyimpanUji{}
	s := NewStore(asetUji(), nil)
	_ = s.PakaiPenyimpan(context.Background(), p)
	if _, err := s.Simpan(context.Background(), unitUji.ID, isianSah(), nil, false, "A"); err != nil {
		t.Fatal(err)
	}
	p.gagal = true
	baru := isianSah()
	baru.Nama = "Berubah"
	if _, err := s.Simpan(context.Background(), unitUji.ID, baru, nil, false, "A"); err == nil || !strings.Contains(err.Error(), "simpan kop surat") {
		t.Fatalf("galat dibungkus? %v", err)
	}
	if k, _ := s.Get(unitUji.ID); k.Nama != "UPT Puskesmas Palingkau" || k.Versi != 1 {
		t.Errorf("memori berubah walau penyimpan gagal: %+v", k)
	}
}

func TestPakaiPenyimpanMemuatVersiTertinggi(t *testing.T) {
	in := isianSah()
	p := &penyimpanUji{muat: []Konfigurasi{{Isian: in, Unit: unitUji.ID, Versi: 7, Logo: []byte("x"), Oleh: "A"}}}
	s := NewStore(nil, nil)
	if err := s.PakaiPenyimpan(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	k, err := s.Simpan(context.Background(), unitUji.ID, in, nil, false, "B")
	if err != nil || k.Versi != 8 || string(k.Logo) != "x" {
		t.Errorf("lanjut dari versi tersimpan: %+v %v", k, err)
	}
	// Tanpa Aset, logo bawaan dilewati (kop tetap tercetak).
	if d, lamp := s.Susun(unitUji); d.LogoKiri != "" || len(lamp) != 0 {
		t.Errorf("tanpa aset: %+v %v", d, lamp)
	}
}

func TestGetMengembalikanSalinanLogo(t *testing.T) {
	s := NewStore(nil, nil)
	_, _ = s.Simpan(context.Background(), "u", isianSah(), []byte("abc"), false, "A")
	k, _ := s.Get("u")
	k.Logo[0] = 'z'
	if k2, _ := s.Get("u"); string(k2.Logo) != "abc" {
		t.Errorf("logo tersimpan berubah lewat salinan: %s", k2.Logo)
	}
}

func TestPeriksaTolakKarakterTidakSah(t *testing.T) {
	for _, v := range []string{"Puskesmas \xff", "Puskesmas \u202eabc", "Pus\u200bkesmas"} {
		in := Isian{Model: "sederhana", Nama: v}
		if _, g := Periksa(in, false); g["nama"] == "" {
			t.Errorf("nama %q harus ditolak", v)
		}
	}
}
