package pustu

// Mode tanpa sinyal Pustu: kunjungan rumah khusus (Pedoman Kerja Pustu 2024 hlm. 375-380) dan kunjungan baru
// (pendaftaran layanan, penjamin, tanda vital, keluhan) dapat dicatat di HP tanpa sinyal, lalu dikirim saat sinyal kembali. Yang dibawa ke HP hanya nama, jenis kelamin, dan umur warga desa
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

// PasienLuring adalah warga desa di HP nakes: nama, jenis kelamin, dan umur saja (umur dalam bulan untuk menyaring
// layanan menurut kelompok umur; -1 bila tidak diketahui).
type PasienLuring struct {
	ID    string `json:"id"`
	Nama  string `json:"nama"`
	JK    string `json:"jk"`
	Umur  string `json:"umur"`
	Bulan int    `json:"bulan"`
}

// LayananLuring adalah satu layanan Pustu yang dapat didaftarkan tanpa sinyal, beserta batas umurnya (bulan; -1 tanpa batas).
type LayananLuring struct {
	Kode     string `json:"kode"`
	Nama     string `json:"nama"`
	BulanMin int    `json:"bulan_min"`
	BulanMax int    `json:"bulan_maks"`
	Jenis    string `json:"jenis"`
}

// Jenis catatan tanpa sinyal.
const (
	JenisRumah     = "rumah"
	JenisKunjungan = "kunjungan"
)

// VitalLuring adalah tanda vital dan antropometri yang boleh dibawa pada kunjungan baru tanpa sinyal.
var VitalLuring = []string{"td_sis", "td_dia", "suhu", "nadi", "napas", "tb", "bb"}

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
	Layanan     []LayananLuring `json:"layanan"`
	Alasan      []PilihanLuring `json:"alasan"`
	Kelompok    []PilihanLuring `json:"kelompok"`
	Kegiatan    []PilihanLuring `json:"kegiatan"`
	Hasil       []PilihanLuring `json:"hasil"`
	Tindak      []PilihanLuring `json:"tindak"`
}

// KirimanLuring adalah satu kunjungan rumah dari antrean HP. ID adalah client_mutation_id (UUID).
type KirimanLuring struct {
	ID       string    `json:"id"`
	Jenis    string    `json:"jenis"` // "rumah" (bawaan) atau "kunjungan"
	Pasien   string    `json:"pasien"`
	Titik    string    `json:"titik"`
	Waktu    time.Time `json:"waktu"`
	Alasan   string    `json:"alasan"`
	Kelompok []string  `json:"kelompok"`
	Kegiatan []string  `json:"kegiatan"`
	Hasil    string    `json:"hasil"`
	Tindak   string    `json:"tindak"`
	Catatan  string    `json:"catatan"`
	// Khusus jenis "kunjungan".
	Layanan  string            `json:"layanan"`
	Penjamin string            `json:"penjamin"`
	Keluhan  string            `json:"keluhan"`
	Vital    map[string]string `json:"vital"`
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
		Titik: []TitikLuring{}, Pasien: []PasienLuring{}, Layanan: []LayananLuring{}, Alasan: pilihanKR(kr.Alasan), Kelompok: pilihanKR(kr.Kelompok),
		Kegiatan: pilihanKR(kr.Kegiatan), Hasil: pilihanKR(kr.Hasil), Tindak: pilihanKR(kr.Tindak)}
	for _, t := range d.Titik {
		out.Titik = append(out.Titik, TitikLuring{ID: t.ID, Nama: t.Nama})
	}
	for _, p := range h.lk.PasienDesa(d.Desa.Nama) {
		out.Pasien = append(out.Pasien, PasienLuring{ID: p.ID, Nama: p.Nama, JK: p.JK, Umur: p.Umur(d.Now), Bulan: rajal.UmurBulan(p, d.Now)})
	}
	for _, l := range loket.LayananPustu {
		if l.Kode != loket.LayananKunjunganRumah {
			out.Layanan = append(out.Layanan, LayananLuring{Kode: l.Kode, Nama: l.Nama, BulanMin: l.BulanMin, BulanMax: l.BulanMaks, Jenis: l.Jenis})
		}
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

// kunjunganKlien mencari kunjungan Pustu di desa penugasan yang sudah dibuat dari client_mutation_id yang sama.
func (h *Handler) kunjunganKlien(d page, id string) (string, bool) {
	for _, b := range h.lk.KunjunganPeriode(d.Unit, d.Now.Add(-MaksMundur-48*time.Hour), d.Now.Add(time.Minute)) {
		if b.K.TitikLayanan == "" {
			continue
		}
		if t, ok := h.lk.TitikByID(b.K.TitikLayanan); !ok || t.KodeDesa != d.Desa.Kode {
			continue
		}
		if h.Rj.Get(b.K.ID).Fields["klien_id"] == id {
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
	if vid, ada := h.kunjunganKlien(d, x.ID); ada {
		return HasilKirim{ID: x.ID, Status: "sudah", Tautan: "/rme/poli/periksa/" + vid}
	}
	switch {
	case x.Waktu.IsZero() || x.Waktu.After(d.Now.Add(maksMaju)):
		return tolak("Waktu pencatatan tidak sah (periksa jam dan tanggal HP).")
	case x.Waktu.Before(d.Now.Add(-MaksMundur)):
		return tolak("Catatan lebih dari 31 hari; catat manual di Pustu.")
	case len(x.Catatan) > maksCatatan:
		return tolak("Catatan terlalu panjang.")
	}
	if x.Jenis == JenisKunjungan {
		return h.terimaKunjungan(d, nama, oleh, x, p)
	}
	return h.terimaRumah(d, nama, oleh, x, p)
}

// buatDraf mendaftarkan kunjungan Pustu dan membukanya sebagai draf (status diperiksa). hasil tidak nil bila gagal atau ditolak.
func (h *Handler) buatDraf(d page, nama string, oleh audit.Pelaku, x KirimanLuring, p loket.Pasien, layanan, penjamin string) (loket.Kunjungan, *HasilKirim) {
	k, err := h.lk.DaftarLayananJejaring(d.Unit, d.Desa.Kode, p.ID, x.Titik, nama, penjamin, layanan, oleh)
	if err != nil {
		var ue loket.UmurLayananError
		if errors.As(err, &ue) {
			m := ue.Error()
			return k, &HasilKirim{ID: x.ID, Status: "ditolak", Pesan: strings.ToUpper(m[:1]) + m[1:] + "."}
		}
		for _, aman := range pesanAman {
			if errors.Is(err, aman) {
				m := aman.Error()
				return k, &HasilKirim{ID: x.ID, Status: "ditolak", Pesan: strings.ToUpper(m[:1]) + m[1:] + ". Buka kunjungan hari ini di Pustu."}
			}
		}
		log.Printf("sinkron kunjungan Pustu: %v", err)
		return k, &HasilKirim{ID: x.ID, Status: "gagal", Pesan: "Gangguan server; catatan tetap di HP dan dikirim ulang nanti."}
	}
	if err := h.lk.UbahStatus(k.ID, "DIPERIKSA", oleh); err != nil {
		return k, h.gagalLuring(x.ID, err)
	}
	return k, nil
}

func (h *Handler) gagalLuring(id string, err error) *HasilKirim {
	log.Printf("sinkron kunjungan Pustu, langkah setelah pendaftaran: %v", err)
	return &HasilKirim{ID: id, Status: "gagal", Pesan: "Gangguan server; catatan tetap di HP dan dikirim ulang nanti."}
}

// selesaiLuring menandai asal catatan, mencatat input susulan bila bukan hari ini, dan menyusun hasil.
func (h *Handler) selesaiLuring(d page, oleh audit.Pelaku, x KirimanLuring, vid, jenis string) HasilKirim {
	if err := h.Rj.Simpan(vid, "luring", map[string]string{"klien_id": x.ID, "waktu_catat": x.Waktu.In(loket.WIB).Format(time.RFC3339)}, nil, oleh); err != nil {
		return *h.gagalLuring(x.ID, err)
	}
	// Catatan dari hari sebelumnya ditandai di jejak aktivitas (AGENTS 3.5 BACKDATE_ENTRY).
	if x.Waktu.In(loket.WIB).Format("2006-01-02") != d.Now.In(loket.WIB).Format("2006-01-02") {
		h.lk.Catat(oleh, "BACKDATE_ENTRY "+jenis+" pustu "+x.Waktu.In(loket.WIB).Format("2006-01-02"), vid)
	}
	return HasilKirim{ID: x.ID, Status: "tersimpan", Tautan: "/rme/poli/periksa/" + vid}
}

func (h *Handler) terimaRumah(d page, nama string, oleh audit.Pelaku, x KirimanLuring, p loket.Pasien) HasilKirim {
	tolak := func(pesan string) HasilKirim { return HasilKirim{ID: x.ID, Status: "ditolak", Pesan: pesan} }
	single := map[string]string{"kr_alasan": x.Alasan, "kr_hasil": x.Hasil, "kr_tindak": x.Tindak, "kr_catatan": strings.TrimSpace(x.Catatan)}
	multi := map[string][]string{"kr_kelompok": x.Kelompok, "kr_kegiatan": x.Kegiatan}
	cat := h.Rj.Cat
	if s := cat.SyaratSelesaiKR(rajal.Encounter{Fields: single, Multi: multi}); len(s) > 0 {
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
	k, hasil := h.buatDraf(d, nama, oleh, x, p, loket.LayananKunjunganRumah, penjamin)
	if hasil != nil {
		return *hasil
	}
	if err := h.Rj.Simpan(k.ID, "rumah", single, multi, oleh); err != nil {
		return *h.gagalLuring(x.ID, err)
	}
	return h.selesaiLuring(d, oleh, x, k.ID, "kunjungan rumah")
}

// terimaKunjungan menerima pendaftaran kunjungan baru (layanan, penjamin) dengan tanda vital dan keluhan. Pemeriksaan
// selebihnya (diagnosis, resep, tindakan) dilengkapi nakes saat ada sinyal.
func (h *Handler) terimaKunjungan(d page, nama string, oleh audit.Pelaku, x KirimanLuring, p loket.Pasien) HasilKirim {
	tolak := func(pesan string) HasilKirim { return HasilKirim{ID: x.ID, Status: "ditolak", Pesan: pesan} }
	l, ok := loket.LayananJejaringByKode(x.Layanan)
	if !ok || l.Kode == loket.LayananKunjunganRumah {
		return tolak("Pilih layanan dari daftar.")
	}
	if x.Penjamin != "UMUM" && x.Penjamin != "BPJS" {
		return tolak("Pilih penjamin Umum atau BPJS.")
	}
	if len(x.Keluhan) > maksCatatan {
		return tolak("Keluhan terlalu panjang.")
	}
	vital := map[string]string{}
	for _, k := range VitalLuring {
		vital[k] = strings.TrimSpace(x.Vital[k])
	}
	if errs := rajal.Validasi(vital); len(errs) > 0 {
		var pesan []string
		for _, k := range VitalLuring {
			if e := errs[k]; e != "" {
				pesan = append(pesan, e)
			}
		}
		return tolak(strings.Join(pesan, " "))
	}
	k, hasil := h.buatDraf(d, nama, oleh, x, p, l.Kode, x.Penjamin)
	if hasil != nil {
		return *hasil
	}
	var err error
	switch l.Jenis {
	case "Sakit":
		if err = h.Rj.Simpan(k.ID, "fisik", vital, nil, oleh); err == nil {
			err = h.Rj.Simpan(k.ID, "anamnesis", map[string]string{"keluhan_utama": strings.TrimSpace(x.Keluhan)}, nil, oleh)
		}
	case "CKG":
		err = h.Rj.Simpan(k.ID, "ckg", vital, nil, oleh)
	default:
		sehat := map[string]string{"catatan_sehat": strings.TrimSpace(x.Keluhan)}
		for kk, v := range vital {
			sehat[kk] = v
		}
		err = h.Rj.Simpan(k.ID, "sehat", sehat, nil, oleh)
	}
	if err != nil {
		return *h.gagalLuring(x.ID, err)
	}
	return h.selesaiLuring(d, oleh, x, k.ID, "kunjungan")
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
