package gfk

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/impor"
)

const masaPratinjauImpor = 30 * time.Minute

type sesiImporGFK struct {
	UserID string
	Berkas string
	Baris  map[int]apotek.PenerimaanStok
	Dibuat time.Time
}

func tokenAcakImpor() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("buat token pratinjau: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func (h *Handler) imporTemplat(w http.ResponseWriter, r *http.Request) {
	h.lihat(r, "unduh template impor stok GFK", "gfk")
	data, err := apotek.BuatTemplatStok("GFK Kabupaten Kapuas")
	if err != nil {
		log.Printf("gfk: buat template impor stok: %v", err)
		http.Error(w, "Template belum dapat dibuat. Coba lagi.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="template-stok-gfk.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		log.Printf("gfk: tulis template impor stok: %v", err)
	}
}

func (h *Handler) imporHalaman(w http.ResponseWriter, r *http.Request) {
	p := h.base(r, "Impor Excel stok GFK", "stok")
	h.lihat(r, "halaman impor stok GFK", "gfk")
	h.render(w, http.StatusOK, "gfk_impor", p)
}

func (h *Handler) imporPratinjau(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, impor.BatasUkuranBerkas+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { // #nosec G120 -- dibatasi MaxBytesReader (5 MiB + 64 KiB)
		p := h.base(r, "Impor Excel stok GFK", "stok")
		p.Pesan = "Berkas lebih dari 5 MB atau tidak terbaca."
		h.render(w, http.StatusUnprocessableEntity, "gfk_impor", p)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	berkas, hdr, err := r.FormFile("berkas")
	if err != nil {
		p := h.base(r, "Impor Excel stok GFK", "stok")
		p.Pesan = "Pilih berkas Excel (.xlsx) lebih dulu."
		h.render(w, http.StatusUnprocessableEntity, "gfk_impor", p)
		return
	}
	defer func() { _ = berkas.Close() }()

	p := h.base(r, "Pratinjau impor stok GFK", "stok")
	oleh := h.oleh(r)
	hasil, err := h.s.PratinjauImporStok(r.Context(), berkas, hdr.Filename, apotek.UnitGFK, h.olehNama(r), p.Now, oleh)
	if err != nil {
		msg := apotek.PesanGalatImpor(err)
		if msg == "" {
			log.Printf("gfk: pratinjau impor stok: %v", err)
			msg = "Berkas belum dapat dibaca karena gangguan. Coba lagi."
		}
		p.Pesan = msg
		h.render(w, http.StatusUnprocessableEntity, "gfk_impor", p)
		return
	}
	p.Impor = &hasil
	if hasil.JumlahSiap > 0 {
		token, terr := tokenAcakImpor()
		if terr != nil {
			log.Printf("gfk: token impor: %v", terr)
			p.Pesan = "Pratinjau belum dapat disimpan sementara. Coba lagi."
			h.render(w, http.StatusInternalServerError, "gfk_impor", p)
			return
		}
		sesi := &sesiImporGFK{UserID: oleh.UserID, Berkas: hasil.NamaBerkas, Baris: map[int]apotek.PenerimaanStok{}, Dibuat: p.Now}
		for _, b := range hasil.Baris {
			if b.BolehDiimpor {
				sesi.Baris[b.Nomor] = b.Data
			}
		}
		h.impMu.Lock()
		if h.imp == nil {
			h.imp = map[string]*sesiImporGFK{}
		}
		for k, x := range h.imp {
			if p.Now.Sub(x.Dibuat) > masaPratinjauImpor {
				delete(h.imp, k)
			}
		}
		for len(h.imp) >= 100 {
			var terlamaK string
			var terlamaT time.Time
			for k, x := range h.imp {
				if terlamaK == "" || x.Dibuat.Before(terlamaT) {
					terlamaK, terlamaT = k, x.Dibuat
				}
			}
			delete(h.imp, terlamaK)
		}
		h.imp[token] = sesi
		h.impMu.Unlock()
		p.ImporToken = token
	}
	h.render(w, http.StatusOK, "gfk_impor", p)
}

func (h *Handler) imporSimpan(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	now := h.lk.Now()
	oleh := h.oleh(r)
	token := r.PostFormValue("token")
	h.impMu.Lock()
	sesi, ada := h.imp[token]
	kedaluwarsa := ada && now.Sub(sesi.Dibuat) > masaPratinjauImpor
	milik := ada && sesi.UserID == oleh.UserID && !kedaluwarsa
	if kedaluwarsa || milik {
		delete(h.imp, token)
	}
	h.impMu.Unlock()
	if !milik {
		p := h.base(r, "Impor Excel stok GFK", "stok")
		p.Pesan = "Pratinjau sudah kedaluwarsa atau sudah disimpan. Unggah ulang berkasnya."
		h.render(w, http.StatusUnprocessableEntity, "gfk_impor", p)
		return
	}
	nomor := make([]int, 0, len(sesi.Baris))
	for n := range sesi.Baris {
		nomor = append(nomor, n)
	}
	sort.Ints(nomor)
	sukses, gagal := 0, 0
	for _, n := range nomor {
		q := sesi.Baris[n]
		q.Unit, q.OlehNama, q.IzinkanTanpaKFA = apotek.UnitGFK, h.olehNama(r), true
		if _, err := h.s.Terima(r.Context(), q, oleh); err != nil {
			log.Printf("gfk: simpan impor stok baris %d: %v", n, err)
			gagal++
			continue
		}
		sukses++
	}
	h.lk.Catat(oleh, fmt.Sprintf("IMPORT_EXCEL simpan stok GFK berkas=%q tersimpan=%d gagal=%d", sesi.Berkas, sukses, gagal), apotek.UnitGFK)
	http.Redirect(w, r, fmt.Sprintf("%s/stok?ok=impor&n=%d&gagal=%d", Awalan, sukses, gagal), http.StatusSeeOther)
}

func (h *Handler) editCepat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	p := h.base(r, "Stok pusat", "stok")
	id, idErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	fisik, fErr := strconv.Atoi(strings.TrimSpace(r.PostFormValue("fisik")))
	var err error
	switch {
	case idErr != nil || id <= 0:
		err = apotek.ErrBatchTidak
	case fErr != nil:
		err = apotek.ErrJumlahFisik
	default:
		err = h.s.EditCepat(r.Context(), apotek.UnitGFK, id, r.PostFormValue("nama"), r.PostFormValue("kfa"), fisik, r.PostFormValue("alasan"), h.olehNama(r), h.oleh(r))
	}
	if err != nil {
		p.Pesan, p.ErrID = pesan(err), id
		h.stokHalaman(w, r, http.StatusUnprocessableEntity, p)
		return
	}
	http.Redirect(w, r, Awalan+"/stok?ok=edit", http.StatusSeeOther)
}
