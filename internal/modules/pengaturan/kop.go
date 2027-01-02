package pengaturan

import (
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kop"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Kop surat Puskesmas (AGENTS 5). Halaman dan simpan hanya untuk Puskesmas sesi: unit lain di jalur dijawab 404.
// Mengubah butuh IzinKopSurat (admin_puskesmas); Kapus hanya melihat. Jejak aktivitas mencatat siapa mengubah,
// tanpa isi kop.

// SetKop menyambungkan penyimpanan kop surat.
func (h *Handler) SetKop(k *kop.Store) { h.kop = k }

// KopHalaman adalah data layar "Kop surat".
type KopHalaman struct {
	Siap      bool            // penyimpan kop terpasang
	BisaUbah  bool            // peran aktif memegang IzinKopSurat
	Model     []kop.InfoModel // model baku
	Isian     kop.Isian       // isian formulir (tersimpan, atau yang baru dikirim bila ada galat)
	Galat     kop.Galat       // galat per kolom
	AdaLogo   bool            // logo unggahan tersimpan
	Tersimpan bool            // sudah pernah diatur (bukan bawaan)
	Versi     int
	Diubah    time.Time // waktu ubah terakhir (WIB)
	Oleh      string
	MaksLogo  int // KB
	UnitID    string
	KodeUnit  string
}

// KopPratinjau adalah teks pratinjau HTML (awal halaman; peramban memperbaruinya saat isian berubah).
type KopPratinjau struct {
	Pemerintah, Dinas, Nama, Alamat, Kontak, Kode string
	LogoKiri, LogoKanan                           string // alamat gambar; kosong = tanpa logo
}

// Pv menyusun pratinjau dari isian yang sedang tampil di formulir.
func (k KopHalaman) Pv() KopPratinjau { return pratinjau(k.Isian, k.KodeUnit, k.UnitID, k.AdaLogo) }

func pratinjau(in kop.Isian, kodeUnit, unit string, adaLogo bool) KopPratinjau {
	var kontak []string
	if in.Telepon != "" {
		kontak = append(kontak, "Telp. "+in.Telepon)
	}
	if in.Email != "" {
		kontak = append(kontak, "Email: "+in.Email)
	}
	if in.Situs != "" {
		kontak = append(kontak, in.Situs)
	}
	p := KopPratinjau{Pemerintah: strings.ToUpper(in.Pemerintah), Dinas: strings.ToUpper(in.Dinas), Nama: strings.ToUpper(in.Nama),
		Alamat: in.Alamat, Kontak: strings.Join(kontak, "  ·  ")}
	if in.TampilKode && kodeUnit != "" {
		p.Kode = "Kode Puskesmas " + kodeUnit
	}
	src := func(pilihan string) string {
		switch pilihan {
		case kop.LogoKabupaten:
			return "/static/img/lambang-kabupaten-kapuas.png"
		case kop.LogoPuskesmas:
			return "/static/img/logo-puskesmas.svg"
		case kop.LogoUnggah:
			if adaLogo {
				return "/rme/admin/kop-logo/" + unit
			}
		}
		return ""
	}
	p.LogoKiri, p.LogoKanan = src(in.LogoKiri), src(in.LogoKanan)
	return p
}

func (h *Handler) isiKop(d *page) {
	d.Kop = KopHalaman{Siap: h.kop != nil, BisaUbah: auth.Boleh(d.PeranAktif, auth.IzinKopSurat), Model: kop.Daftar,
		Isian: kop.IsianBawaan(d.Unit), MaksLogo: kop.MaksLogoByte >> 10, UnitID: d.Unit.ID, KodeUnit: d.Unit.Kode}
	if h.kop == nil {
		return
	}
	if k, ada := h.kop.Get(d.Unit.ID); ada {
		d.Kop.Isian, d.Kop.AdaLogo, d.Kop.Tersimpan = k.Isian, len(k.Logo) > 0, true
		d.Kop.Versi, d.Kop.Oleh = k.Versi, k.Oleh
		d.Kop.Diubah = k.Diubah
	}
}

// kopBerhasil menampilkan konfirmasi setelah pengalihan dari simpan (?tersimpan=1).
func (h *Handler) kopBerhasil(r *http.Request, d *page) {
	if r.URL.Query().Get("tersimpan") == "1" {
		d.Berhasil = "Kop surat tersimpan. Surat yang dicetak sesudah ini memakai kop baru."
	}
}

func (h *Handler) kopHalamanGalat(w http.ResponseWriter, r *http.Request, status int, in kop.Isian, g kop.Galat, pesan string) {
	d := h.base(r, "Administrasi Puskesmas")
	d.Judul, d.Sub, d.Menu, d.Dasar = "Administrasi Puskesmas", "kop", menuAdmin(d.PeranAktif), "/rme/admin/"
	h.isiKop(&d)
	d.Kop.Isian, d.Kop.Galat, d.Pesan = in, g, pesan
	w.Header().Set("Cache-Control", "no-store")
	h.render(w, status, "admin", d)
}

// kopSimpan menyimpan kop surat Puskesmas sesi. Formulir multipart: isian teks dan berkas logo opsional.
func (h *Handler) kopSimpan(w http.ResponseWriter, r *http.Request) {
	unit := auth.UnitID(r)
	if r.PathValue("unit") != unit {
		http.NotFound(w, r)
		return
	}
	sess, ok := auth.FromContext(r.Context())
	if !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinKopSurat) {
		http.Error(w, "Kop surat hanya dapat diubah Admin Puskesmas.", http.StatusForbidden)
		return
	}
	if h.kop == nil {
		http.Error(w, "Pengaturan kop surat belum tersedia di server ini.", http.StatusServiceUnavailable)
		return
	}
	// Logo paling banyak 1 MB; sisanya ruang isian teks dan batas bagian multipart.
	r.Body = http.MaxBytesReader(w, r.Body, kop.MaksLogoByte+(256<<10))
	awal := kop.IsianBawaan(h.store.UnitByID(unit))
	if err := r.ParseMultipartForm(2 << 20); err != nil { // #nosec G120 -- badan dibatasi MaxBytesReader di atas
		var besar *http.MaxBytesError
		pesan := "Formulir tidak dapat dibaca. Muat ulang halaman lalu coba lagi."
		if errors.As(err, &besar) {
			pesan = "Kiriman terlalu besar. Berkas logo paling banyak 1 MB."
		}
		h.kopHalamanGalat(w, r, http.StatusUnprocessableEntity, awal, kop.Galat{"logo": pesan}, "")
		return
	}
	in := kop.Isian{
		Model: r.PostFormValue("model"), Pemerintah: r.PostFormValue("pemerintah"), Dinas: r.PostFormValue("dinas"),
		Nama: r.PostFormValue("nama"), Alamat: r.PostFormValue("alamat"), Telepon: r.PostFormValue("telepon"),
		Email: r.PostFormValue("email"), Situs: r.PostFormValue("situs"), TampilKode: r.PostFormValue("tampil_kode") == "1",
		LogoKiri: r.PostFormValue("logo_kiri"), LogoKanan: r.PostFormValue("logo_kanan"),
	}
	lama, ada := h.kop.Get(unit)
	hapus := r.PostFormValue("hapus_logo") == "1"
	var logoBaru []byte
	var galatLogo string
	if fhs := r.MultipartForm.File["logo"]; len(fhs) > 0 && fhs[0].Size > 0 {
		logoBaru, galatLogo = bacaLogo(fhs[0])
	}
	adaLogo := len(logoBaru) > 0 || (ada && len(lama.Logo) > 0 && !hapus)
	bersih, g := kop.Periksa(in, adaLogo)
	if galatLogo != "" {
		g["logo"] = galatLogo
	}
	if len(g) > 0 {
		h.kopHalamanGalat(w, r, http.StatusUnprocessableEntity, bersih, g,
			"Kop surat belum tersimpan. Perbaiki isian yang ditandai; bila Anda memilih berkas logo, pilih ulang berkas itu.")
		return
	}
	if _, err := h.kop.Simpan(r.Context(), unit, bersih, logoBaru, hapus, sess.Nama); err != nil {
		log.Printf("simpan kop surat: %v", err)
		h.kopHalamanGalat(w, r, http.StatusInternalServerError, bersih, kop.Galat{},
			"Kop surat belum tersimpan karena gangguan server. Coba lagi; bila tetap gagal, laporkan ke Tim IT Dinkes.")
		return
	}
	h.store.Catat(auth.PelakuDari(r, "admin_puskesmas"), "UPDATE kop surat", unit)
	http.Redirect(w, r, "/rme/admin/kop?tersimpan=1", http.StatusSeeOther)
}

// kopLogo melayani logo unggahan Puskesmas sesi untuk pratinjau. Unit lain, atau belum ada logo: 404.
func (h *Handler) kopLogo(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinAdmin) {
		http.Error(w, "Logo kop surat hanya untuk Admin Puskesmas dan Kepala Puskesmas.", http.StatusForbidden)
		return
	}
	if h.kop == nil || r.PathValue("unit") != auth.UnitID(r) {
		http.NotFound(w, r)
		return
	}
	k, ada := h.kop.Get(auth.UnitID(r))
	if !ada || len(k.Logo) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(k.Logo); err != nil { // #nosec G705 -- PNG hasil encode ulang (image/png, nosniff), bukan HTML
		log.Printf("tulis logo kop: %v", err)
	}
}

// bacaLogo membaca berkas unggahan dan memprosesnya; galat dikembalikan sebagai pesan untuk pengguna.
func bacaLogo(fh *multipart.FileHeader) ([]byte, string) {
	f, err := fh.Open()
	if err != nil {
		return nil, "Berkas logo tidak dapat dibaca."
	}
	defer func() { _ = f.Close() }()
	isi, err := io.ReadAll(io.LimitReader(f, kop.MaksLogoByte+1))
	if err != nil {
		return nil, "Berkas logo tidak dapat dibaca."
	}
	png, err := kop.ProsesLogo(isi)
	if err != nil {
		for _, aman := range []error{kop.ErrLogoFormat, kop.ErrLogoUkuran, kop.ErrLogoDimensi, kop.ErrLogoRusak} {
			if errors.Is(err, aman) {
				m := aman.Error()
				return nil, strings.ToUpper(m[:1]) + m[1:] + "."
			}
		}
		log.Printf("proses logo kop: %v", err)
		return nil, "Logo belum dapat diproses. Coba berkas lain."
	}
	return png, ""
}
