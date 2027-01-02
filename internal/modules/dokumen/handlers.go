package dokumen

import (
	"context"
	"errors"
	"log"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kop"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/qrsvg"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/typst"
)

// Handler melayani unduhan PDF resmi (di bawah /rme/, izin menurut awalan jalurnya).
type Handler struct {
	Mesin *typst.Mesin
	Pem   *Pemeriksa
	// TrustProxy: alamat QR mengikuti X-Forwarded-Proto/Host dari reverse proxy tepercaya.
	TrustProxy bool
	// Kop menyediakan kop surat per Puskesmas; nil berarti semua surat memakai kop bawaan (Model Sederhana).
	Kop *kop.Store
	// Audit adalah pencatat jejak gagal-tertutup untuk cetak PDF Labkesda (PR #319); nil (uji unit) memakai Pem.Lk.Catat.
	Audit audit.Pencatat
}

// Routes mendaftarkan rute. Keterangan Lahir berada di bawah /rme/ranap (izin UGD, Rawat Inap, PONED).
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/ranap/{rid}/skl/{idx}/pdf", h.sklPDF)
	// Hasil laboratorium tervalidasi berada di bawah /rme/lab (izin laboratorium).
	mux.HandleFunc("GET /rme/lab/{vid}/pdf", h.labPDF)
	// Hasil laboratorium Labkesda tervalidasi berada di bawah /labkesda (izin Labkesda).
	mux.HandleFunc("GET /labkesda/spesimen/{kode}/pdf", h.labkesdaPDF)
	// Surat Keterangan Sehat dari CKG berada di bawah /rme/poli/periksa (izin pemeriksaan).
	mux.HandleFunc("GET /rme/poli/periksa/{vid}/surat-sehat", h.sksPDF)
	mux.HandleFunc("GET /rme/poli/periksa/{vid}/surat-rujukan", h.rujukanPDF)
	mux.HandleFunc("GET /rme/poli/periksa/{vid}/resume", h.resumePDF)
	mux.HandleFunc("POST /rme/poli/{vid}/surat-sakit", h.sakitPDF)
	// Kuitansi ber-QR berada di bawah /rme/loket (izin loket).
	mux.HandleFunc("GET /rme/loket/kuitansi/{vid}/pdf", h.kuitansiPDF)
	mux.HandleFunc("GET /rme/loket/kuitansi/ranap/{rid}/pdf", h.kuitansiRanapPDF)
	// SBBK ber-QR dari GFK berada di bawah /gfk (izin GFK).
	mux.HandleFunc("GET /gfk/sbbk/pdf", h.sbbkPDF)
}

// AlamatVerifikasi menyusun alamat publik verifikasi QR dari permintaan.
func (h *Handler) AlamatVerifikasi(r *http.Request, kode string) string {
	skema, host := "http", r.Host
	if r.TLS != nil {
		skema = "https"
	}
	if h.TrustProxy {
		if p := r.Header.Get("X-Forwarded-Proto"); p == "https" || p == "http" {
			skema = p
		}
		if x := r.Header.Get("X-Forwarded-Host"); x != "" {
			host = x
		}
	}
	u := url.URL{Scheme: skema, Host: host, Path: "/public/verify-qr/" + kode}
	return u.String()
}

// daftarkan mendaftarkan dokumen ke registri QR permanen sebelum PDF dibuat. Gagal-tertutup: bila registri tidak dapat
// ditulis, PDF tidak dicetak dan pengguna dikembalikan ke halaman asal dengan pesan "PDF belum berhasil dibuat, coba
// lagi" (?pdf=gagal), sebab QR yang tidak dapat diverifikasi lebih buruk daripada tidak ada QR. Tanpa registri (mode
// tanpa database) tidak melakukan apa pun. Mengembalikan false bila pemanggil harus berhenti.
func (h *Handler) daftarkan(w http.ResponseWriter, r *http.Request, kembali string, rg Ringkasan) bool {
	if h.Pem.Reg == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(r.Context(), batasRegistri)
	defer cancel()
	if err := h.Pem.Reg.Daftarkan(ctx, rg, h.Pem.Now()); err != nil {
		log.Printf("registri QR: cetak %s %s ditolak: %v", rg.Jenis, rg.Info.Nomor, err)
		sep := "?"
		if strings.Contains(kembali, "?") {
			sep = "&"
		}
		http.Redirect(w, r, kembali+sep+"pdf=gagal", http.StatusSeeOther) // #nosec G710 -- jalur lokal dari ID yang disandikan
		return false
	}
	return true
}

func (h *Handler) sklPDF(w http.ResponseWriter, r *http.Request) {
	kembali := "/rme/ranap/" + url.PathEscape(r.PathValue("rid")) + "/skl/" + url.PathEscape(r.PathValue("idx"))
	x, ok := h.Pem.Inap.Get(r.PathValue("rid"))
	idx, err := strconv.Atoi(r.PathValue("idx"))
	unit := auth.UnitID(r)
	sess, adaSesi := auth.FromContext(r.Context())
	if ok && adaSesi && !h.Pem.Inap.BolehAkses(sess, x) {
		ok = false // nakes Pustu: bukan persalinan di titik layanan desanya
	}
	if !ok || x.Unit != unit || x.Persalinan == nil || err != nil || idx < 0 || idx >= len(x.Persalinan.Bayi) || x.Persalinan.Bayi[idx].SKL == nil {
		http.NotFound(w, r)
		return
	}
	b := x.Persalinan.Bayi[idx]
	ibu, _ := h.Pem.Lk.PasienByID(x.PasienID)
	u := h.Pem.Lk.UnitByID(unit)
	d := DataSKL(x, b, ibu, u, h.Pem.Inap.M, h.Pem.Now())
	d.TempatLahir = h.Pem.TempatLahir(x, u)
	kode := h.Pem.Pen.Kode(JenisSKL, b.SKL.No)
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, kode), h.Pem.Pen.PIN(JenisSKL, b.SKL.No)
	if !h.daftarkan(w, r, kembali, Ringkasan{Jenis: JenisSKL, Unit: u.ID, Info: infoSKL(temuanSKL{R: x, B: b, Ibu: ibu, U: u}, kode)}) {
		return
	}
	h.kirimPDF(w, r, kembali, "keterangan_lahir", "keterangan-lahir.pdf", d.VerifikasiURL, &d, "PRINT_CERT PDF Keterangan Lahir "+b.SKL.No, x.ID)
}

// kirimPDF menyusun PDF dari template; galat mengarahkan kembali dengan ?pdf=tidak|gagal.
func (h *Handler) kirimPDF(w http.ResponseWriter, r *http.Request, kembali, templat, nama, alamat string, data any, auditAksi, target string) {
	svg, err := qrsvg.SVG(alamat)
	var pdf []byte
	if err == nil {
		lampiran := map[string][]byte{"qr.svg": []byte(svg)}
		if bk, ok := data.(berKop); ok { // surat Puskesmas non-rujukan: kop menurut pengaturan unit sesi
			k, logo := h.Kop.Susun(h.Pem.Lk.UnitByID(auth.UnitID(r)))
			bk.pasangKop(k)
			maps.Copy(lampiran, logo)
		}
		pdf, err = h.Mesin.Cetak(r.Context(), templat, data, lampiran)
	}
	if err != nil {
		alasan := "gagal"
		if errors.Is(err, typst.ErrTidakTersedia) {
			alasan = "tidak"
		} else {
			log.Printf("PDF %s: %v", templat, err)
		}
		sep := "?"
		if strings.Contains(kembali, "?") {
			sep = "&"
		}
		http.Redirect(w, r, kembali+sep+"pdf="+alasan, http.StatusSeeOther) // #nosec G710 -- jalur lokal dari ID yang disandikan
		return
	}
	if sess, ok := auth.FromContext(r.Context()); ok {
		h.Pem.Lk.Catat(sess.Pelaku(auth.UnitID(r)), auditAksi, target)
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+nama+`"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(pdf); err != nil { // #nosec G705 -- berkas PDF dari Typst (Content-Type application/pdf, nosniff), bukan HTML
		log.Printf("tulis PDF: %v", err)
	}
}

func (h *Handler) labPDF(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	unit := auth.UnitID(r)
	b, ok := h.Pem.Lk.KunjunganByID(vid)
	if h.Pem.Lab == nil || !ok || h.Pem.Lk.UnitKunjungan(vid) != unit {
		http.NotFound(w, r)
		return
	}
	hs, ada := h.Pem.Lab.Hasil(vid)
	if !ada || !hs.Valid {
		http.NotFound(w, r)
		return
	}
	u := h.Pem.Lk.UnitByID(unit)
	d := DataLab(u, b, hs, h.Pem.Lab.Order(vid), h.Pem.Now())
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisLab, d.No)), h.Pem.Pen.PIN(JenisLab, d.No)
	kembali := "/rme/lab/" + url.PathEscape(vid)
	if !h.daftarkan(w, r, kembali, Ringkasan{Jenis: JenisLab, Unit: u.ID, Info: infoLab(temuanLab{H: hs, B: b, U: u}, h.Pem.Pen.Kode(JenisLab, d.No))}) {
		return
	}
	h.kirimPDF(w, r, kembali, "hasil_lab", "hasil-laboratorium.pdf", d.VerifikasiURL, &d,
		"PRINT_CERT PDF Hasil Laboratorium "+d.No, vid)
}

func (h *Handler) sksPDF(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	unit := auth.UnitID(r)
	b, ok := h.Pem.Lk.KunjunganByID(vid)
	if h.Pem.Rj == nil || !ok || h.Pem.Lk.UnitKunjungan(vid) != unit {
		http.NotFound(w, r)
		return
	}
	kembali := "/rme/poli/periksa/" + url.PathEscape(vid)
	e := h.Pem.Rj.Get(vid)
	if AlasanTanpaSKS(h.Pem.Rj, b, e) != "" {
		http.Redirect(w, r, kembali+"?pdf=syarat", http.StatusSeeOther) // #nosec G710 -- jalur lokal dari ID yang disandikan
		return
	}
	u := h.Pem.Lk.UnitByID(unit)
	d := DataSKS(u, b, e, h.Pem.Now())
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisSKS, d.No)), h.Pem.Pen.PIN(JenisSKS, d.No)
	if !h.daftarkan(w, r, kembali, Ringkasan{Jenis: JenisSKS, Unit: u.ID, Info: infoSKS(temuanSKS{B: b, E: e, U: u}, h.Pem.Pen.Kode(JenisSKS, d.No))}) {
		return
	}
	h.kirimPDF(w, r, kembali, "keterangan_sehat", "surat-keterangan-sehat.pdf", d.VerifikasiURL, &d,
		"PRINT_CERT PDF Surat Keterangan Sehat "+d.No, vid)
}

func (h *Handler) rujukanPDF(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	unit := auth.UnitID(r)
	b, ok := h.Pem.Lk.KunjunganByID(vid)
	if h.Pem.Rj == nil || !ok || h.Pem.Lk.UnitKunjungan(vid) != unit {
		http.NotFound(w, r)
		return
	}
	kembali := "/rme/poli/periksa/" + url.PathEscape(vid)
	e := h.Pem.Rj.Get(vid)
	if !e.BolehRujukan() {
		http.Redirect(w, r, kembali+"?pdf=syarat", http.StatusSeeOther) // #nosec G710 -- jalur lokal dari ID yang disandikan
		return
	}
	sess, adaSesi := auth.FromContext(r.Context())
	u := h.Pem.Lk.UnitByID(unit)
	d := DataRujukanUntuk(u, b, e, h.Pem.Now(), rajal.BolehHIV(sess, adaSesi, b, e))
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisRujukan, d.No)), h.Pem.Pen.PIN(JenisRujukan, d.No)
	if !h.daftarkan(w, r, kembali, Ringkasan{Jenis: JenisRujukan, Unit: u.ID, Info: infoRujukan(temuanRujukan{B: b, E: e, U: u}, h.Pem.Pen.Kode(JenisRujukan, d.No))}) {
		return
	}
	h.kirimPDF(w, r, kembali, "surat_rujukan", "surat-rujukan.pdf", d.VerifikasiURL, d, "PRINT_CERT PDF Surat Rujukan "+d.No, vid)
}

// kembaliPeriksa adalah halaman periksa tempat tombol dokumen berada.
func kembaliPeriksa(vid string) string { return "/rme/poli/periksa/" + url.PathEscape(vid) }

func (h *Handler) resumePDF(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	unit := auth.UnitID(r)
	b, ok := h.Pem.Lk.KunjunganByID(vid)
	if h.Pem.Rj == nil || !ok || h.Pem.Lk.UnitKunjungan(vid) != unit {
		http.NotFound(w, r)
		return
	}
	kembali := kembaliPeriksa(vid)
	e := h.Pem.Rj.Get(vid)
	if AlasanTanpaSurat(b, e) != "" {
		http.Redirect(w, r, kembali+"?pdf=syarat", http.StatusSeeOther) // #nosec G710 -- jalur lokal dari ID yang disandikan
		return
	}
	sess, adaSesi := auth.FromContext(r.Context())
	u := h.Pem.Lk.UnitByID(unit)
	d := DataResumeUntuk(u, b, e, h.Pem.Rj.Addenda(vid), h.Pem.Now(), rajal.BolehHIV(sess, adaSesi, b, e))
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisResume, d.No)), h.Pem.Pen.PIN(JenisResume, d.No)
	if !h.daftarkan(w, r, kembali, Ringkasan{Jenis: JenisResume, Unit: u.ID, Info: infoResume(temuanResume{B: b, E: e, U: u}, h.Pem.Pen.Kode(JenisResume, d.No))}) {
		return
	}
	h.kirimPDF(w, r, kembali, "resume_medis", "resume-medis.pdf", d.VerifikasiURL, &d, "PRINT_CERT PDF Resume Medis "+d.No, vid)
}

// sakitPDF menerbitkan (POST) atau menampilkan ulang surat sakit. Kiriman ulang untuk kunjungan yang sudah punya surat
// mengembalikan surat yang sama; isian formulir diabaikan.
func (h *Handler) sakitPDF(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	unit := auth.UnitID(r)
	b, ok := h.Pem.Lk.KunjunganByID(vid)
	if h.Pem.Rj == nil || h.Pem.Sakit == nil || !ok || h.Pem.Lk.UnitKunjungan(vid) != unit {
		http.NotFound(w, r)
		return
	}
	sess, adaSesi := auth.FromContext(r.Context())
	if !adaSesi || !PeranPenerbitSakit[sess.Aktif.Peran] {
		http.Error(w, "Surat Keterangan Sakit hanya diterbitkan dokter atau dokter gigi.", http.StatusForbidden)
		return
	}
	kembali := kembaliPeriksa(vid)
	alihkan := func(alasan string) {
		http.Redirect(w, r, kembali+"?pdf="+alasan, http.StatusSeeOther) // #nosec G710 -- jalur lokal dari ID yang disandikan
	}
	e := h.Pem.Rj.Get(vid)
	if AlasanTanpaSurat(b, e) != "" {
		alihkan("syarat")
		return
	}
	if !h.Mesin.Tersedia() { // jangan menghabiskan nomor bila PDF tidak dapat dibuat
		alihkan("tidak")
		return
	}
	u := h.Pem.Lk.UnitByID(unit)
	sk, ada := h.Pem.Sakit.Get(vid)
	if !ada {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			tolakSakit(w, "Isian surat sakit tidak terbaca.")
			return
		}
		f, err := ParseFormSakit(r.PostFormValue("lama"), r.PostFormValue("mulai"), r.PostFormValue("cantum"), b.K.Daftar)
		if err != nil {
			tolakSakit(w, strings.TrimPrefix(err.Error(), ErrSakitSyarat.Error()+": ")+".")
			return
		}
		if f.CantumDx && DxSensitifSurat(b, e) {
			tolakSakit(w, "Diagnosis tidak boleh dicantumkan pada surat sakit untuk kunjungan ini. Terbitkan tanpa mencentang diagnosis.")
			return
		}
		var baru bool
		sk, baru, err = h.Pem.Sakit.Terbitkan(r.Context(), u, b, f, Dokter{ID: sess.UserID, Nama: sess.Nama, Peran: sess.Aktif.Peran})
		if err != nil {
			log.Printf("terbitkan surat sakit: %v", err)
			alihkan("gagal")
			return
		}
		if baru {
			// Penerbitan dicatat terpisah dari cetak: nomor sudah terpakai walau render PDF sesudahnya gagal.
			h.Pem.Lk.Catat(sess.Pelaku(auth.UnitID(r)), "CREATE surat sakit "+sk.Nomor, vid)
		}
	}
	d := DataSakit(u, b, e, sk, h.Pem.Now())
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisSuratSakit, d.No)), h.Pem.Pen.PIN(JenisSuratSakit, d.No)
	if !h.daftarkan(w, r, kembali, Ringkasan{Jenis: JenisSuratSakit, Unit: u.ID, Info: infoSakit(temuanSakit{B: b, E: e, U: u, SK: sk}, h.Pem.Pen.Kode(JenisSuratSakit, d.No))}) {
		return
	}
	h.kirimPDF(w, r, kembali, "surat_sakit", "surat-keterangan-sakit.pdf", d.VerifikasiURL, &d, "PRINT_CERT PDF Surat Keterangan Sakit "+d.No, vid)
}

// tolakSakit menjawab isian surat sakit yang ditolak. Formulir terbuka di tab baru, jadi jawabannya halaman teks
// tersendiri; tidak ada nomor yang terpakai.
func tolakSakit(w http.ResponseWriter, pesan string) {
	http.Error(w, "Surat Keterangan Sakit belum diterbitkan. "+pesan+" Tutup tab ini dan perbaiki isian.", http.StatusUnprocessableEntity)
}

func (h *Handler) kuitansiPDF(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	unit := auth.UnitID(r)
	b, ok := h.Pem.Lk.KunjunganByID(vid)
	if !ok || h.Pem.Lk.UnitKunjungan(vid) != unit {
		http.NotFound(w, r)
		return
	}
	kembali := "/rme/loket/kuitansi/" + url.PathEscape(vid)
	if !BisaKuitansi(b) {
		http.NotFound(w, r)
		return
	}
	b = h.Pem.Lk.Tampilkan(b)
	u := h.Pem.Lk.UnitByID(unit)
	d := DataKuitansiDari(u, b, h.Pem.Now())
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisKuitansi, d.No)), h.Pem.Pen.PIN(JenisKuitansi, d.No)
	if !h.daftarkan(w, r, kembali, Ringkasan{Jenis: JenisKuitansi, Unit: u.ID, Info: infoKuitansi(temuanKuitansi{B: b, U: u}, h.Pem.Pen.Kode(JenisKuitansi, d.No))}) {
		return
	}
	h.kirimPDF(w, r, kembali, "kuitansi", "kuitansi.pdf", d.VerifikasiURL, &d, "PRINT_CERT PDF Kuitansi "+d.No, vid)
}

// kuitansiRanapPDF mencetak Kuitansi Rawat Inap (KWR) untuk tagihan LUNAS milik Puskesmas sesi. Tagihan belum lunas, JKN, yang
// dibatalkan, atau milik Puskesmas lain dijawab 404 yang sama. Registri QR sudah memuat barisnya sejak pembayaran (transaksi
// yang sama); pendaftaran di sini idempoten dan menjaga mode tanpa database.
func (h *Handler) kuitansiRanapPDF(w http.ResponseWriter, r *http.Request) {
	rid, unit := r.PathValue("rid"), auth.UnitID(r)
	if h.Pem.Tagihan == nil {
		http.NotFound(w, r)
		return
	}
	t, ada, err := h.Pem.Tagihan.Ambil(r.Context(), unit, rid)
	if err != nil {
		log.Printf("kuitansi rawat inap: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		return
	}
	rr, pas, errR := h.Pem.Tagihan.Rawatan(unit, rid)
	if !ada || errR != nil || t.Status != tagihan.StatusLunas || t.NomorKuitansi == "" {
		http.NotFound(w, r)
		return
	}
	kembali := "/rme/loket/kasir/ranap/" + url.PathEscape(rid)
	// Pendaftaran registri (idempoten) di bawah kunci baris tagihan: pembatalan serentak tidak dapat meninggalkan baris SAH.
	t, err = h.Pem.Tagihan.TerbitkanKWR(r.Context(), unit, rid)
	switch {
	case errors.Is(err, tagihan.ErrBukanLunas), errors.Is(err, tagihan.ErrTidakAda):
		http.NotFound(w, r)
		return
	case err != nil:
		log.Printf("registri QR: cetak KWR ditolak: %v", err)
		http.Redirect(w, r, kembali+"?pdf=gagal", http.StatusSeeOther) // #nosec G710 -- jalur lokal dari ID yang divalidasi
		return
	}
	u := h.Pem.Lk.UnitByID(unit)
	d := DataKuitansiRanapDari(u, pas, rr, t, h.Pem.Tagihan.Tampil(t.Items), h.Pem.Now())
	kode := h.Pem.Pen.Kode(JenisKuitansiRanap, d.No)
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, kode), h.Pem.Pen.PIN(JenisKuitansiRanap, d.No)
	h.kirimPDF(w, r, kembali, "kuitansi_ranap", "kuitansi-rawat-inap.pdf", d.VerifikasiURL, &d, "PRINT_CERT PDF Kuitansi Rawat Inap "+d.No, rid)
}
