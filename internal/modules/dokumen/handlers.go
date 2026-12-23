package dokumen

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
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
}

// Routes mendaftarkan rute. Keterangan Lahir berada di bawah /rme/ranap (izin UGD, Rawat Inap, PONED).
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rme/ranap/{rid}/skl/{idx}/pdf", h.sklPDF)
	// Hasil laboratorium tervalidasi berada di bawah /rme/lab (izin laboratorium).
	mux.HandleFunc("GET /rme/lab/{vid}/pdf", h.labPDF)
	// Surat Keterangan Sehat dari CKG berada di bawah /rme/poli/periksa (izin pemeriksaan).
	mux.HandleFunc("GET /rme/poli/periksa/{vid}/surat-sehat", h.sksPDF)
	mux.HandleFunc("GET /rme/poli/periksa/{vid}/surat-rujukan", h.rujukanPDF)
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
	h.kirimPDF(w, r, kembali, "keterangan_lahir", "keterangan-lahir.pdf", d.VerifikasiURL, d, "PRINT_CERT PDF Keterangan Lahir "+b.SKL.No, x.ID)
}

// kirimPDF menyusun PDF dari template; galat mengarahkan kembali dengan ?pdf=tidak|gagal.
func (h *Handler) kirimPDF(w http.ResponseWriter, r *http.Request, kembali, templat, nama, alamat string, data any, auditAksi, target string) {
	svg, err := qrsvg.SVG(alamat)
	var pdf []byte
	if err == nil {
		pdf, err = h.Mesin.Cetak(r.Context(), templat, data, map[string][]byte{"qr.svg": []byte(svg)})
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
	h.kirimPDF(w, r, "/rme/lab/"+url.PathEscape(vid), "hasil_lab", "hasil-laboratorium.pdf", d.VerifikasiURL, d,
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
	h.kirimPDF(w, r, kembali, "keterangan_sehat", "surat-keterangan-sehat.pdf", d.VerifikasiURL, d,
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
	d := DataRujukanUntuk(h.Pem.Lk.UnitByID(unit), b, e, h.Pem.Now(), rajal.BolehHIV(sess, adaSesi, b, e))
	d.VerifikasiURL, d.PIN = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisRujukan, d.No)), h.Pem.Pen.PIN(JenisRujukan, d.No)
	h.kirimPDF(w, r, kembali, "surat_rujukan", "surat-rujukan.pdf", d.VerifikasiURL, d, "PRINT_CERT PDF Surat Rujukan "+d.No, vid)
}
