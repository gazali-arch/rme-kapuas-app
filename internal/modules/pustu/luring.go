package pustu

// Mode tanpa sinyal Pustu, tahap A: kunjungan rumah khusus (Pedoman Kerja Pustu 2024 hlm. 375-380) dapat dicatat di HP
// tanpa sinyal, lalu dikirim saat sinyal kembali. Yang dibawa ke HP hanya nama, jenis kelamin, dan umur warga desa
// penugasan serta pilihan isian (AGENTS 3.8, 11.8). Catatan yang diterima server menjadi kunjungan rumah berstatus
// DIPERIKSA (draf): nakes membuka dan menandatangani dengan PIN setelah ada sinyal. Pemeriksaan lengkap, resep, obat,
// dan retribusi tetap memerlukan sinyal.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/posyandu"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Batas mode tanpa sinyal. Daftar warga berlaku 7 hari (sama dengan e-Posyandu); catatan boleh tertunda sampai 31 hari.
const (
	MasaDaftar    = 7 * 24 * time.Hour
	MaksMundur    = 31 * 24 * time.Hour
	maksMaju      = 10 * time.Minute
	maksKirim     = 100
	maksBodyKirim = 256 << 10
	maksCatatan   = 1000
)

// PasienLuring adalah warga desa di HP nakes: nama, jenis kelamin, dan umur saja.
type PasienLuring struct {
	ID   string `json:"id"`
	Nama string `json:"nama"`
	JK   string `json:"jk"`
	Umur string `json:"umur"`
}

// TitikLuring adalah satu titik layanan desa.
type TitikLuring struct {
	ID   string `json:"id"`
	Nama string `json:"nama"`
}

// PilihanLuring adalah satu pilihan isian kunjungan rumah.
type PilihanLuring struct {
	Kode string `json:"kode"`
	Teks string `json:"teks"`
}

// DataLuring adalah isi unduhan untuk mode tanpa sinyal.
type DataLuring struct {
	Desa        string          `json:"desa"`
	Pengguna    string          `json:"pengguna"`
	Dibuat      time.Time       `json:"dibuat"`
	Kedaluwarsa time.Time       `json:"kedaluwarsa"`
	Titik       []TitikLuring   `json:"titik"`
	Pasien      []PasienLuring  `json:"pasien"`
	Alasan      []PilihanLuring `json:"alasan"`
	Kelompok    []PilihanLuring `json:"kelompok"`
	Kegiatan    []PilihanLuring `json:"kegiatan"`
	Hasil       []PilihanLuring `json:"hasil"`
	Tindak      []PilihanLuring `json:"tindak"`
}

// KirimanLuring adalah satu kunjungan rumah dari antrean HP. ID adalah client_mutation_id (UUID).
type KirimanLuring struct {
	ID       string    `json:"id"`
	Pasien   string    `json:"pasien"`
	Titik    string    `json:"titik"`
	Waktu    time.Time `json:"waktu"`
	Alasan   string    `json:"alasan"`
	Kelompok []string  `json:"kelompok"`
	Kegiatan []string  `json:"kegiatan"`
	Hasil    string    `json:"hasil"`
	Tindak   string    `json:"tindak"`
	Catatan  string    `json:"catatan"`
}

// HasilKirim adalah hasil satu catatan: tersimpan, sudah (kiriman ulang), ditolak (permanen), atau gagal (sementara).
type HasilKirim struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Pesan  string `json:"pesan,omitempty"`
	Tautan string `json:"tautan,omitempty"`
}

func tulisJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("tulis JSON e-Pustu: %v", err)
	}
}

func pilihanKR(xs []rajal.PilihanKR) []PilihanLuring {
	out := make([]PilihanLuring, 0, len(xs))
	for _, x := range xs {
		out = append(out, PilihanLuring{Kode: x.Kode, Teks: x.Teks})
	}
	return out
}

func (h *Handler) luring(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Tanpa sinyal · e-Pustu")
	d.IdleMS = 0 // pencatatan tanpa sinyal dapat lebih lama dari batas diam sesi
	d.PenggunaID = sess.UserID
	h.render(w, http.StatusOK, "pustu_luring", d)
}

func (h *Handler) dataLuring(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "e-Pustu")
	if !d.AdaDesa || h.Rj == nil {
		tulisJSON(w, http.StatusForbidden, map[string]any{"pesan": "Akun belum dapat memakai mode tanpa sinyal."})
		return
	}
	kr := h.Rj.Cat.KR
	out := DataLuring{Desa: d.Desa.Nama, Pengguna: sess.UserID, Dibuat: d.Now, Kedaluwarsa: d.Now.Add(MasaDaftar),
		Titik: []TitikLuring{}, Pasien: []PasienLuring{}, Alasan: pilihanKR(kr.Alasan), Kelompok: pilihanKR(kr.Kelompok),
		Kegiatan: pilihanKR(kr.Kegiatan), Hasil: pilihanKR(kr.Hasil), Tindak: pilihanKR(kr.Tindak)}
	for _, t := range d.Titik {
		out.Titik = append(out.Titik, TitikLuring{ID: t.ID, Nama: t.Nama})
	}
	for _, p := range h.lk.PasienDesa(d.Desa.Nama) {
		out.Pasien = append(out.Pasien, PasienLuring{ID: p.ID, Nama: p.Nama, JK: p.JK, Umur: p.Umur(d.Now)})
	}
	h.lk.Catat(sess.Pelaku(d.Unit.ID), "EXPORT_DATA daftar warga luring pustu", d.Unit.ID+" "+d.Desa.Kode)
	tulisJSON(w, http.StatusOK, out)
}

func (h *Handler) sinkron(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "e-Pustu")
	if !d.AdaDesa || h.Rj == nil {
		tulisJSON(w, http.StatusForbidden, map[string]any{"pesan": "Akun belum dapat memakai mode tanpa sinyal."})
		return
	}
	// Hanya JSON: formulir lintas situs tidak dapat mengirim jenis ini tanpa izin CORS (cookie juga SameSite=Strict).
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		tulisJSON(w, http.StatusUnsupportedMediaType, map[string]any{"pesan": "Kiriman harus berformat JSON."})
		return
	}
	var in struct {
		Catatan []KirimanLuring `json:"catatan"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maksBodyKirim)).Decode(&in); err != nil || len(in.Catatan) > maksKirim {
		tulisJSON(w, http.StatusBadRequest, map[string]any{"pesan": "Kiriman tidak terbaca atau terlalu besar. Kirim paling banyak 100 catatan sekaligus."})
		return
	}
	h.sinkronMu.Lock() // satu kiriman pada satu waktu: pemeriksaan kiriman ganda dan pembuatan kunjungan tidak berselang-seling
	defer h.sinkronMu.Unlock()
	out := make([]HasilKirim, 0, len(in.Catatan))
	for _, x := range in.Catatan {
		out = append(out, h.terimaLuring(d, sess.Nama, sess.Pelaku(d.Unit.ID), x))
	}
	tulisJSON(w, http.StatusOK, map[string]any{"hasil": out})
}

// kunjunganKlien mencari kunjungan rumah yang sudah dibuat dari client_mutation_id yang sama.
func (h *Handler) kunjunganKlien(d page, id string) (string, bool) {
	for _, b := range h.lk.KunjunganPeriode(d.Unit, d.Now.Add(-MaksMundur-48*time.Hour), d.Now.Add(time.Minute)) {
		if b.K.Layanan == loket.LayananKunjunganRumah && h.Rj.Get(b.K.ID).Fields["kr_klien_id"] == id {
			return b.K.ID, true
		}
	}
	return "", false
}

func (h *Handler) terimaLuring(d page, nama string, oleh audit.Pelaku, x KirimanLuring) HasilKirim {
	tolak := func(pesan string) HasilKirim { return HasilKirim{ID: x.ID, Status: "ditolak", Pesan: pesan} }
	x.ID = strings.ToLower(x.ID)
	if !posyandu.MutasiSah(x.ID) {
		return tolak("Kode catatan tidak sah.")
	}
	if vid, ada := h.kunjunganKlien(d, x.ID); ada {
		return HasilKirim{ID: x.ID, Status: "sudah", Tautan: "/rme/poli/periksa/" + vid}
	}
	p, ada := h.lk.PasienByID(x.Pasien)
	if !ada || p.Desa != d.Desa.Nama {
		return tolak("Pasien tidak ditemukan di desa penugasan Anda.")
	}
	titikSah := false
	for _, t := range d.Titik {
		titikSah = titikSah || t.ID == x.Titik
	}
	if !titikSah {
		return tolak("Titik layanan bukan titik di desa penugasan Anda.")
	}
	switch {
	case x.Waktu.IsZero() || x.Waktu.After(d.Now.Add(maksMaju)):
		return tolak("Waktu pencatatan tidak sah (periksa jam dan tanggal HP).")
	case x.Waktu.Before(d.Now.Add(-MaksMundur)):
		return tolak("Catatan lebih dari 31 hari; catat manual di Pustu.")
	case len(x.Catatan) > maksCatatan:
		return tolak("Catatan terlalu panjang.")
	}
	single := map[string]string{"kr_alasan": x.Alasan, "kr_hasil": x.Hasil, "kr_tindak": x.Tindak, "kr_catatan": strings.TrimSpace(x.Catatan)}
	multi := map[string][]string{"kr_kelompok": x.Kelompok, "kr_kegiatan": x.Kegiatan}
	cat := h.Rj.Cat
	cek := rajal.Encounter{Fields: single, Multi: multi}
	if s := cat.SyaratSelesaiKR(cek); len(s) > 0 {
		return tolak(strings.Join(s, " "))
	}
	for k, daftar := range map[string][]rajal.PilihanKR{"kr_kelompok": cat.KR.Kelompok, "kr_kegiatan": cat.KR.Kegiatan} {
		for _, v := range multi[k] {
			if !cat.KR.Punya(daftar, v) {
				return tolak("Pilihan isian tidak dikenal. Unduh ulang daftar dan catat kembali.")
			}
		}
	}
	penjamin := "UMUM"
	if p.StatusBPJS == "AKTIF" {
		penjamin = "BPJS"
	}
	k, err := h.lk.DaftarLayananJejaring(d.Unit, d.Desa.Kode, p.ID, x.Titik, nama, penjamin, loket.LayananKunjunganRumah, oleh)
	if err != nil {
		for _, aman := range pesanAman {
			if errors.Is(err, aman) {
				m := aman.Error()
				return tolak(strings.ToUpper(m[:1]) + m[1:] + ". Buka kunjungan hari ini di Pustu.")
			}
		}
		log.Printf("sinkron kunjungan rumah Pustu: %v", err)
		return HasilKirim{ID: x.ID, Status: "gagal", Pesan: "Gangguan server; catatan tetap di HP dan dikirim ulang nanti."}
	}
	gagal := func(err error) HasilKirim {
		log.Printf("sinkron kunjungan rumah Pustu, langkah setelah pendaftaran: %v", err)
		return HasilKirim{ID: x.ID, Status: "gagal", Pesan: "Gangguan server; catatan tetap di HP dan dikirim ulang nanti."}
	}
	if err := h.lk.UbahStatus(k.ID, "DIPERIKSA", oleh); err != nil {
		return gagal(err)
	}
	if err := h.Rj.Simpan(k.ID, "rumah", single, multi, oleh); err != nil {
		return gagal(err)
	}
	klien := map[string]string{"kr_klien_id": x.ID, "kr_waktu_catat": x.Waktu.In(loket.WIB).Format(time.RFC3339)}
	if err := h.Rj.Simpan(k.ID, "rumah_luring", klien, nil, oleh); err != nil {
		return gagal(err)
	}
	// Catatan dari hari sebelumnya ditandai di jejak aktivitas (AGENTS 3.5 BACKDATE_ENTRY).
	if x.Waktu.In(loket.WIB).Format("2006-01-02") != d.Now.In(loket.WIB).Format("2006-01-02") {
		h.lk.Catat(oleh, "BACKDATE_ENTRY kunjungan rumah pustu "+x.Waktu.In(loket.WIB).Format("2006-01-02"), k.ID)
	}
	return HasilKirim{ID: x.ID, Status: "tersimpan", Tautan: "/rme/poli/periksa/" + k.ID}
}

// sw melayani service worker e-Pustu dari jalur /rme/pustu/ agar cakupannya halaman e-Pustu saja.
func (h *Handler) sw(w http.ResponseWriter, r *http.Request) {
	if h.Aset == nil {
		http.NotFound(w, r)
		return
	}
	b, err := fs.ReadFile(h.Aset, "static/js/pustu-sw.js")
	if err != nil {
		log.Printf("service worker e-Pustu: %v", err)
		http.Error(w, "Terjadi gangguan pada server.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if _, err := w.Write(b); err != nil {
		log.Printf("tulis service worker e-Pustu: %v", err)
	}
}
