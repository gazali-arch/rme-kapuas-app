package dinkes

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
)

// Konfigurasi Berversi (AGENTS 8.2, 10.3, 11.3): perubahan selalu versi baru, didahului pratinjau, dan tercatat di jejak.

// IsianKonfigurasi adalah isian formulir yang ditampilkan ulang bila gagal.
type IsianKonfigurasi struct {
	Kunci, Mulai, Alasan string
	Nilai                map[string]string
}

// Pratinjau membandingkan nilai versi terakhir dengan nilai yang diusulkan sebelum disimpan.
type Pratinjau struct {
	Ada    bool // sudah ada versi sebelumnya
	Lama   map[string]string
	Baru   map[string]string
	Bidang []konfigurasi.Bidang
	Mulai  time.Time
}

type halamanKonfigurasi struct {
	Jenis     konfigurasi.Jenis
	Daftar    []konfigurasi.Jenis
	Baris     []konfigurasi.Baris
	Kunci     string
	Riwayat   []konfigurasi.Versi
	Isian     IsianKonfigurasi
	Pratinjau *Pratinjau
}

func (h *Handler) konfigurasi(w http.ResponseWriter, r *http.Request) {
	h.tampilKonfigurasi(w, r, http.StatusOK, r.URL.Query().Get("jenis"), IsianKonfigurasi{}, "", nil)
	h.catat(r, "VIEW A-Dinkes konfigurasi berversi", r.URL.Query().Get("jenis"))
}

func (h *Handler) tampilKonfigurasi(w http.ResponseWriter, r *http.Request, status int, jenis string, isian IsianKonfigurasi, pesan string, pr *Pratinjau) {
	j, ok := konfigurasi.JenisByKode(jenis)
	if !ok {
		j = konfigurasi.Katalog[0]
	}
	p := h.base(r, "Konfigurasi Berversi", "konfigurasi")
	hk := &halamanKonfigurasi{Jenis: j, Daftar: konfigurasi.Katalog, Isian: isian, Pratinjau: pr}
	if h.Konfig != nil {
		hk.Baris = h.Konfig.Daftar(j.Kode, p.Now)
		if k := r.URL.Query().Get("kunci"); k != "" {
			hk.Kunci, hk.Riwayat = k, h.Konfig.Riwayat(j.Kode, k)
		}
	}
	if isian.Nilai == nil {
		hk.Isian.Nilai = map[string]string{}
	}
	if hk.Isian.Mulai == "" {
		hk.Isian.Mulai = p.Now.Format("2006-01-02")
	}
	p.Konf, p.Pesan = hk, pesan
	if r.URL.Query().Get("ok") != "" {
		p.Berhasil = "Versi konfigurasi tersimpan."
	}
	if status == http.StatusOK {
		h.render(w, "dinkes_konfigurasi", p)
		return
	}
	h.render422(w, "dinkes_konfigurasi", p)
}

func pesanKonfigurasi(err error) string {
	var ei konfigurasi.ErrIsian
	if errors.As(err, &ei) {
		return ei.Error() + "."
	}
	for _, aman := range []error{konfigurasi.ErrJenis, konfigurasi.ErrKunci, konfigurasi.ErrAlasan, konfigurasi.ErrTanggal, konfigurasi.ErrTanggalLalu, konfigurasi.ErrBentrok, konfigurasi.ErrSamaDenganAktif} {
		if errors.Is(err, aman) {
			m := aman.Error()
			return strings.ToUpper(m[:1]) + m[1:] + "."
		}
	}
	log.Printf("dinkes: konfigurasi: %v", err)
	return "Perubahan belum tersimpan karena gangguan. Coba lagi."
}

func (h *Handler) konfigurasiUbah(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	if h.Konfig == nil {
		http.Error(w, "Konfigurasi belum tersedia.", http.StatusServiceUnavailable)
		return
	}
	jenis := r.PostFormValue("jenis")
	m := konfigurasi.Masukan{Jenis: jenis, Kunci: strings.TrimSpace(r.PostFormValue("kunci")), BerlakuMulai: r.PostFormValue("mulai"),
		Alasan: r.PostFormValue("alasan"), Nilai: map[string]string{}, Oleh: namaPetugas(r)}
	if j, ok := konfigurasi.JenisByKode(jenis); ok {
		for _, b := range j.Bidang {
			m.Nilai[b.Kode] = r.PostFormValue("n_" + b.Kode)
		}
	}
	isian := IsianKonfigurasi{Kunci: m.Kunci, Mulai: m.BerlakuMulai, Alasan: m.Alasan, Nilai: m.Nilai}
	j, nilai, mulai, err := konfigurasi.Normalisasi(m)
	if err != nil {
		h.tampilKonfigurasi(w, r, http.StatusUnprocessableEntity, jenis, isian, pesanKonfigurasi(err), nil)
		return
	}
	if r.PostFormValue("aksi") != "simpan" {
		pr := &Pratinjau{Baru: nilai, Bidang: j.Bidang, Mulai: mulai}
		if riw := h.Konfig.Riwayat(j.Kode, m.Kunci); len(riw) > 0 {
			pr.Ada, pr.Lama = true, riw[len(riw)-1].Nilai
		}
		h.tampilKonfigurasi(w, r, http.StatusOK, jenis, isian, "", pr)
		return
	}
	v, err := h.Konfig.Tambah(r.Context(), m)
	if err != nil {
		h.tampilKonfigurasi(w, r, http.StatusUnprocessableEntity, jenis, isian, pesanKonfigurasi(err), nil)
		return
	}
	h.catat(r, "CREATE konfigurasi berversi", v.Jenis+"/"+v.Kunci+" v"+strconv.Itoa(v.Nomor)+" berlaku "+v.BerlakuMulai.Format("2006-01-02"))
	http.Redirect(w, r, Awalan+"/konfigurasi?jenis="+v.Jenis+"&kunci="+v.Kunci+"&ok=1", http.StatusSeeOther)
}
