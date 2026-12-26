package dinkes

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/brankas"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func sesiBrankas(id, nama, bidang string) auth.Session {
	return auth.Session{UserID: id, Nama: nama, Aktif: auth.Penugasan{Peran: "dinkes_bidang", Bidang: bidang}}
}

func kirimSesi(mux http.Handler, s auth.Session, metode, path string, f url.Values) (int, string) {
	var r *http.Request
	if f != nil {
		r = httptest.NewRequest(metode, path, strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(metode, path, nil)
	}
	r = r.WithContext(auth.WithSession(r.Context(), s))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// Dua akun bernama tampil sama tetapi ID berbeda: yang bukan pengunggah ditolak (403, DENIED) dan tidak melihat tombol
// batal; pengunggah yang mengganti nama tampil tetap berhak; berkas lama tanpa ID memakai cadangan nama; admin boleh.
func TestBrankasBatalMemakaiIDAkun(t *testing.T) {
	h, lk, mux := siapkan(t)
	now := time.Date(2027, 3, 15, 10, 0, 0, 0, time.UTC)
	h.Brankas = brankas.NewStore(brankas.DirBerkas{Dir: t.TempDir()}, func() time.Time { return now })
	ctx := t.Context()
	pdf := append([]byte("%PDF-1.7\n"), []byte("isi")...)

	pengunggah := sesiBrankas("id-budi-1", "Budi", "kepegawaian")
	kembar := sesiBrankas("id-budi-2", "Budi", "kepegawaian") // nama sama, ID lain
	admin := sesiBrankas("id-admin", "Admin", BidangAdmin)

	baru, err := h.Brankas.Unggah(ctx, "kepegawaian", "laporan_terkunci", "baru.pdf", "2027-03", pengunggah.Nama, pengunggah.UserID, pdf)
	if err != nil {
		t.Fatal(err)
	}
	lama, err := h.Brankas.Unggah(ctx, "kepegawaian", "laporan_terkunci", "lama.pdf", "2027-02", "Budi", "", pdf) // legacy: tanpa ID
	if err != nil {
		t.Fatal(err)
	}
	tombol := func(s auth.Session, id string) bool {
		_, hal := kirimSesi(mux, s, http.MethodGet, "/dinkes/brankas?kategori=laporan_terkunci", nil)
		return strings.Contains(hal, "/dinkes/brankas/"+id+"/batal")
	}
	// HTML: tombol hanya untuk pemilik ID (nama sama tidak cukup); admin melihat semuanya.
	if !tombol(pengunggah, baru.ID) || tombol(kembar, baru.ID) || !tombol(admin, baru.ID) {
		t.Error("tombol batal berkas ber-ID harus hanya untuk pengunggah (ID) dan admin")
	}
	// Berkas lama: cadangan nama persis, jadi akun kembar ikut melihat tombol (keterbatasan terdokumentasi).
	if !tombol(pengunggah, lama.ID) || !tombol(kembar, lama.ID) || !tombol(admin, lama.ID) {
		t.Error("tombol batal berkas lama harus mengikuti cadangan nama persis dan admin")
	}
	if tombol(sesiBrankas("id-lain", "Budi Lain", "kepegawaian"), lama.ID) {
		t.Error("nama berbeda tidak boleh melihat tombol batal berkas lama")
	}

	alasan := url.Values{"alasan": {"salah unggah versi"}}
	if code, _ := kirimSesi(mux, kembar, http.MethodPost, "/dinkes/brankas/"+baru.ID+"/batal", alasan); code != http.StatusForbidden {
		t.Errorf("akun bernama sama, ID beda = %d, want 403", code)
	}
	if !adaJejak(lk, "DENIED CANCEL_VAULT_DOC") {
		t.Error("penolakan harus tercatat DENIED CANCEL_VAULT_DOC")
	}
	if d, err := h.Brankas.Ambil("kepegawaian", baru.ID); err != nil || d.Dibatalkan {
		t.Fatalf("berkas harus utuh setelah ditolak: %+v %v", d, err)
	}
	// Mengganti nama tampil tidak menghilangkan hak.
	ganti := sesiBrankas("id-budi-1", "Budi Santoso", "kepegawaian")
	if code, _ := kirimSesi(mux, ganti, http.MethodPost, "/dinkes/brankas/"+baru.ID+"/batal", alasan); code != http.StatusSeeOther {
		t.Errorf("pengunggah ganti nama = %d, want 303", code)
	}
	// Berkas lama: nama persis boleh; admin boleh.
	if code, _ := kirimSesi(mux, kembar, http.MethodPost, "/dinkes/brankas/"+lama.ID+"/batal", alasan); code != http.StatusSeeOther {
		t.Errorf("berkas lama, nama persis = %d, want 303", code)
	}
	adm, err := h.Brankas.Unggah(ctx, "kepegawaian", "laporan_terkunci", "adm.pdf", "", "Budi", pengunggah.UserID, pdf)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := kirimSesi(mux, admin, http.MethodPost, "/dinkes/brankas/"+adm.ID+"/batal", alasan); code != http.StatusSeeOther {
		t.Errorf("admin = %d, want 303", code)
	}
}
