package apotek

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

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/impor"
)

const masaPratinjauImpor = 30 * time.Minute

type sesiImporApotek struct {
	UserID string
	Unit   string
	Berkas string
	Baris  map[int]PenerimaanStok
	Dibuat time.Time
}

type imporApotekPage struct {
	pageBase
	Impor      *HasilImporStok
	ImporToken string
}

func tokenAcakImpor() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("buat token pratinjau: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func (h *Handler) imporTemplat(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Template stok", "stok")
	data, err := BuatTemplatStok(b.Unit.Nama)
	if err != nil {
		log.Printf("apotek: buat template impor stok: %v", err)
		http.Error(w, "Template belum dapat dibuat. Coba lagi.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="template-stok-`+b.Unit.ID+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		log.Printf("apotek: tulis template impor stok: %v", err)
	}
}

func (h *Handler) imporHalaman(w http.ResponseWriter, r *http.Request) {
	d := imporApotekPage{pageBase: h.base(r, "Impor Excel stok", "stok")}
	h.render(w, http.StatusOK, "apotek_impor", d)
}

func (h *Handler) imporPratinjau(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, impor.BatasUkuranBerkas+(64<<10))
	d := imporApotekPage{pageBase: h.base(r, "Pratinjau impor stok", "stok")}
	if err := r.ParseMultipartForm(1 << 20); err != nil { // #nosec G120 -- dibatasi MaxBytesReader (5 MiB + 64 KiB)
		d.Pesan = "Berkas lebih dari 5 MB atau tidak terbaca."
		h.render(w, http.StatusUnprocessableEntity, "apotek_impor", d)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	berkas, hdr, err := r.FormFile("berkas")
	if err != nil {
		d.Pesan = "Pilih berkas Excel (.xlsx) lebih dulu."
		h.render(w, http.StatusUnprocessableEntity, "apotek_impor", d)
		return
	}
	defer func() { _ = berkas.Close() }()

	oleh := h.oleh(r)
	hasil, err := h.s.PratinjauImporStok(r.Context(), berkas, hdr.Filename, d.Unit.ID, h.olehNama(r), d.Now, oleh)
	if err != nil {
		msg := PesanGalatImpor(err)
		if msg == "" {
			log.Printf("apotek: pratinjau impor stok: %v", err)
			msg = "Berkas belum dapat dibaca karena gangguan. Coba lagi."
		}
		d.Pesan = msg
		h.render(w, http.StatusUnprocessableEntity, "apotek_impor", d)
		return
	}
	d.Impor = &hasil
	if hasil.JumlahSiap > 0 {
		token, terr := tokenAcakImpor()
		if terr != nil {
			log.Printf("apotek: token impor: %v", terr)
			d.Pesan = "Pratinjau belum dapat disimpan sementara. Coba lagi."
			h.render(w, http.StatusInternalServerError, "apotek_impor", d)
			return
		}
		sesi := &sesiImporApotek{UserID: oleh.UserID, Unit: d.Unit.ID, Berkas: hasil.NamaBerkas, Baris: map[int]PenerimaanStok{}, Dibuat: d.Now}
		for _, b := range hasil.Baris {
			if b.BolehDiimpor {
				sesi.Baris[b.Nomor] = b.Data
			}
		}
		h.impMu.Lock()
		if h.imp == nil {
			h.imp = map[string]*sesiImporApotek{}
		}
		for k, x := range h.imp {
			if d.Now.Sub(x.Dibuat) > masaPratinjauImpor {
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
		d.ImporToken = token
	}
	h.render(w, http.StatusOK, "apotek_impor", d)
}

func (h *Handler) imporSimpan(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d := imporApotekPage{pageBase: h.base(r, "Impor Excel stok", "stok")}
	oleh := h.oleh(r)
	token := r.PostFormValue("token")
	h.impMu.Lock()
	sesi, ada := h.imp[token]
	kedaluwarsa := ada && d.Now.Sub(sesi.Dibuat) > masaPratinjauImpor
	milik := ada && sesi.UserID == oleh.UserID && sesi.Unit == d.Unit.ID && !kedaluwarsa
	if kedaluwarsa || milik {
		delete(h.imp, token)
	}
	h.impMu.Unlock()
	if !milik {
		d.Pesan = "Pratinjau sudah kedaluwarsa atau sudah disimpan. Unggah ulang berkasnya."
		h.render(w, http.StatusUnprocessableEntity, "apotek_impor", d)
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
		q.Unit, q.OlehNama, q.IzinkanTanpaKFA = d.Unit.ID, h.olehNama(r), true
		if _, err := h.s.Terima(r.Context(), q, oleh); err != nil {
			log.Printf("apotek: simpan impor stok baris %d: %v", n, err)
			gagal++
			continue
		}
		sukses++
	}
	h.s.rj.Lk.Catat(oleh, fmt.Sprintf("IMPORT_EXCEL simpan stok berkas=%q tersimpan=%d gagal=%d", sesi.Berkas, sukses, gagal), d.Unit.ID)
	http.Redirect(w, r, fmt.Sprintf("/rme/apotek/stok?ok=impor&n=%d&gagal=%d", sukses, gagal), http.StatusSeeOther)
}

func (h *Handler) editCepat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d := stokPage{pageBase: h.base(r, "Stok obat", "stok")}
	id, idErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	fisik, fErr := strconv.Atoi(strings.TrimSpace(r.PostFormValue("fisik")))
	var err error
	switch {
	case idErr != nil || id <= 0:
		err = ErrBatchTidak
	case fErr != nil:
		err = ErrJumlahFisik
	default:
		err = h.s.EditCepat(r.Context(), d.Unit.ID, id, r.PostFormValue("nama"), r.PostFormValue("kfa"), fisik, r.PostFormValue("alasan"), h.olehNama(r), h.oleh(r))
	}
	if err != nil {
		d.Pesan, d.ErrID = pesanStok(err), id
		h.stokHalaman(w, r, http.StatusUnprocessableEntity, d)
		return
	}
	http.Redirect(w, r, "/rme/apotek/stok?ok=edit", http.StatusSeeOther)
}
