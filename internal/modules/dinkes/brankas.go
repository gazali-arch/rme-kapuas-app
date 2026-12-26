package dinkes

import (
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/brankas"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Brankas Arsip Terpadu (AGENTS 8B.A): batas pandang menurut ruang lingkup bidang petugas; setiap unggah, unduh, dan
// pembatalan tercatat di jejak aktivitas dengan peran aktif.

type halamanBrankas struct {
	Bidang    string
	Kategori  []brankas.Kategori
	Pilih     string
	Dokumen   []barisBrankas
	Penyimpan bool
}

// barisBrankas adalah satu baris daftar berkas beserta hak pembatalan pemanggil.
type barisBrankas struct {
	brankas.Dokumen
	BisaBatal bool
}

func bidangSesi(r *http.Request) string {
	if sess, ok := auth.FromContext(r.Context()); ok {
		return sess.Aktif.Bidang
	}
	return ""
}

// idPetugas mengembalikan ID akun sesi (bukan username atau nama tampil); kosong bila tidak ada sesi.
func idPetugas(r *http.Request) string {
	if sess, ok := auth.FromContext(r.Context()); ok {
		return sess.UserID
	}
	return ""
}

func (h *Handler) brankasHalaman(w http.ResponseWriter, r *http.Request, status int, pesan string) {
	p := h.base(r, "Brankas Arsip", "brankas")
	bidang := bidangSesi(r)
	hb := &halamanBrankas{Bidang: bidang, Kategori: brankas.KategoriUntuk(bidang), Pilih: r.URL.Query().Get("kategori"), Penyimpan: h.Brankas != nil && h.Brankas.Disk != nil}
	if k, ok := brankas.KategoriByKode(hb.Pilih); !ok || !brankas.Boleh(bidang, k) {
		hb.Pilih = ""
	}
	if h.Brankas != nil {
		oleh, olehID := namaPetugas(r), idPetugas(r)
		for _, d := range h.Brankas.Daftar(bidang, hb.Pilih) {
			hb.Dokumen = append(hb.Dokumen, barisBrankas{Dokumen: d, BisaBatal: brankas.BolehBatal(bidang, olehID, oleh, d)})
		}
	}
	p.Pesan, p.Brk = pesan, hb
	switch r.URL.Query().Get("ok") {
	case "unggah":
		p.Berhasil = "Berkas tersimpan di brankas."
	case "batal":
		p.Berhasil = "Berkas dibatalkan. Isi berkas tetap tersimpan sebagai arsip."
	}
	if status == http.StatusOK {
		h.render(w, "dinkes_brankas", p)
		return
	}
	h.render422(w, "dinkes_brankas", p)
}

func (h *Handler) brankasDaftar(w http.ResponseWriter, r *http.Request) {
	h.brankasHalaman(w, r, http.StatusOK, "")
}

func pesanBrankas(err error) string {
	for _, aman := range []error{brankas.ErrLingkup, brankas.ErrKategori, brankas.ErrKosong, brankas.ErrBesar, brankas.ErrTipe, brankas.ErrPeriode,
		brankas.ErrAlasan, brankas.ErrSudahBatal, brankas.ErrTidakAda, brankas.ErrIntegritas, brankas.ErrPenyimpanan} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("dinkes: brankas: %v", err)
	return "Perubahan belum tersimpan karena gangguan. Coba lagi."
}

// tolakBrankas mencatat penolakan ke jejak dan menjawab 403 (di luar ruang lingkup) atau 404 (tidak ada).
func (h *Handler) tolakBrankas(w http.ResponseWriter, r *http.Request, aksi, target string, err error) {
	if errors.Is(err, brankas.ErrLingkup) {
		h.catat(r, "DENIED "+aksi, target)
		pesan := "Berkas ini di luar ruang lingkup bidang Anda."
		if errors.Is(err, brankas.ErrBukanPengunggah) {
			pesan = "Hanya pengunggah atau Admin A-Dinkes yang dapat membatalkan berkas ini."
		}
		http.Error(w, pesan, http.StatusForbidden)
		return
	}
	if errors.Is(err, brankas.ErrTidakAda) {
		http.NotFound(w, r)
		return
	}
	log.Printf("dinkes: brankas %s: %v", aksi, err)
	http.Error(w, pesanBrankas(err), http.StatusUnprocessableEntity)
}

// bidangTerisi menolak akun dinkes_bidang tanpa bidang pada aksi yang mengubah data.
func bidangTerisi(b string) bool { return b != "" }

func (h *Handler) brankasUnggah(w http.ResponseWriter, r *http.Request) {
	if h.tolakBidang(w, r, bidangTerisi, "UPLOAD_VAULT_DOC", "", "Akun Anda belum memiliki ruang lingkup bidang.") {
		return
	}
	if h.Brankas == nil {
		http.Error(w, "Brankas belum tersedia.", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, brankas.MaksUkuran+(256<<10))
	if err := r.ParseMultipartForm(brankas.MaksUkuran + (256 << 10)); err != nil { // #nosec G120 -- badan permintaan dibatasi http.MaxBytesReader di atas
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			h.brankasHalaman(w, r, http.StatusUnprocessableEntity, pesanBrankas(brankas.ErrBesar))
			return
		}
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	f, hdr, err := r.FormFile("berkas")
	if err != nil {
		h.brankasHalaman(w, r, http.StatusUnprocessableEntity, pesanBrankas(brankas.ErrKosong))
		return
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, brankas.MaksUkuran+1))
	if err != nil {
		http.Error(w, "Berkas tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	kategori := r.PostFormValue("kategori")
	d, err := h.Brankas.Unggah(r.Context(), bidangSesi(r), kategori, hdr.Filename, r.PostFormValue("periode"), namaPetugas(r), idPetugas(r), data)
	if err != nil {
		if errors.Is(err, brankas.ErrLingkup) {
			// Hanya kode katalog yang dicatat; nilai mentah dari formulir tidak masuk jejak.
			target := ""
			if k, ok := brankas.KategoriByKode(kategori); ok {
				target = k.Kode
			}
			h.catat(r, "DENIED UPLOAD_VAULT_DOC", target)
		}
		h.brankasHalaman(w, r, http.StatusUnprocessableEntity, pesanBrankas(err))
		return
	}
	h.catat(r, "UPLOAD_VAULT_DOC", d.ID+" "+d.Kategori)
	http.Redirect(w, r, Awalan+"/brankas?ok=unggah", http.StatusSeeOther)
}

func (h *Handler) brankasUnduh(w http.ResponseWriter, r *http.Request) {
	if h.Brankas == nil {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("id")
	d, isi, err := h.Brankas.Isi(bidangSesi(r), id)
	if err != nil {
		h.tolakBrankas(w, r, "DOWNLOAD_VAULT_DOC", id, err)
		return
	}
	h.catat(r, "DOWNLOAD_VAULT_DOC", d.ID)
	tipe := map[string]string{
		"pdf":  "application/pdf",
		"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	}[d.Tipe]
	w.Header().Set("Content-Type", tipe)
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(d.Nama))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(isi); err != nil { // #nosec G705 -- isi berkas tervalidasi PDF/XLSX/DOCX, dikirim sebagai lampiran dengan Content-Type tetap dan nosniff, bukan HTML
		log.Printf("dinkes: tulis unduhan brankas: %v", err)
	}
}

func (h *Handler) brankasBatal(w http.ResponseWriter, r *http.Request) {
	if h.tolakBidang(w, r, bidangTerisi, "CANCEL_VAULT_DOC", r.PathValue("id"), "Akun Anda belum memiliki ruang lingkup bidang.") {
		return
	}
	if h.Brankas == nil {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	id := r.PathValue("id")
	if _, err := h.Brankas.Batalkan(r.Context(), bidangSesi(r), id, r.PostFormValue("alasan"), namaPetugas(r), idPetugas(r)); err != nil {
		if errors.Is(err, brankas.ErrAlasan) || errors.Is(err, brankas.ErrSudahBatal) {
			h.brankasHalaman(w, r, http.StatusUnprocessableEntity, pesanBrankas(err))
			return
		}
		h.tolakBrankas(w, r, "CANCEL_VAULT_DOC", id, err)
		return
	}
	h.catat(r, "CANCEL_VAULT_DOC", id)
	http.Redirect(w, r, Awalan+"/brankas?ok=batal", http.StatusSeeOther)
}
