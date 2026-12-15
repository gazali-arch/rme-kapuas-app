package posyandu

// Mode tanpa sinyal (tahap 2, AGENTS 1 dan 7.3, 11.8). Peramban HP kader menyimpan daftar sasaran berkolom minimum
// dan antrean catatan di IndexedDB. Saat sinyal ada, antrean dikirim ke /rme/posyandu/sinkron; setiap catatan membawa
// client_mutation_id (UUID) sehingga kiriman ulang tidak menggandakan data. Penilaian (Normal/Perlu dirujuk) tetap
// dihitung server setelah catatan diterima, bukan di peramban.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Batas mode tanpa sinyal. Perlu konfirmasi Dinkes (docs/catatan-posyandu.md).
const (
	MasaDaftar    = 7 * 24 * time.Hour  // daftar sasaran di HP kedaluwarsa setelah 7 hari
	MaksMundur    = 31 * 24 * time.Hour // catatan luring paling lama 31 hari sebelum dikirim
	maksMaju      = 10 * time.Minute    // toleransi jam HP yang sedikit lebih cepat
	maksKirim     = 100                 // catatan per kiriman
	maksBodyKirim = 256 << 10
)

// SasaranLuring adalah satu baris daftar sasaran di HP kader: hanya ID, nama, jenis kelamin, umur, dan kelompok
// yang cocok. Tanpa NIK, alamat, nomor telepon, riwayat kunjungan, atau diagnosis (AGENTS 11.7–11.8).
type SasaranLuring struct {
	ID       string   `json:"id"`
	Nama     string   `json:"nama"`
	JK       string   `json:"jk"`
	Umur     string   `json:"umur"`
	Kelompok []string `json:"kelompok"`
}

// IsianLuring adalah definisi satu kolom formulir untuk peramban.
type IsianLuring struct {
	Kode    string   `json:"kode"`
	Label   string   `json:"label"`
	Satuan  string   `json:"satuan,omitempty"`
	Jenis   string   `json:"jenis"`
	Min     string   `json:"min,omitempty"`
	Maks    string   `json:"maks,omitempty"`
	Wajib   bool     `json:"wajib"`
	JK      string   `json:"jk"`
	Pilihan []string `json:"pilihan,omitempty"`
}

// KelompokLuring adalah satu kelompok sasaran beserta isiannya.
type KelompokLuring struct {
	Kode  string        `json:"kode"`
	Nama  string        `json:"nama"`
	Isian []IsianLuring `json:"isian"`
}

// DataLuring adalah isi unduhan daftar sasaran.
type DataLuring struct {
	Posyandu    string           `json:"posyandu"`
	PosyanduID  string           `json:"posyandu_id"`
	Pengguna    string           `json:"pengguna"`
	Dibuat      time.Time        `json:"dibuat"`
	Kedaluwarsa time.Time        `json:"kedaluwarsa"`
	Kelompok    []KelompokLuring `json:"kelompok"`
	Sasaran     []SasaranLuring  `json:"sasaran"`
	// Daftar kunjungan rumah untuk dibawa tanpa sinyal: nama, alamat, dan tindakan generik saja (AGENTS 11.7–11.8).
	Kunjungan []KunjunganLuring `json:"kunjungan"`
}

// KunjunganLuring adalah satu baris daftar kunjungan rumah di HP kader.
type KunjunganLuring struct {
	Nama     string `json:"nama"`
	Alamat   string `json:"alamat"`
	Tindakan string `json:"tindakan"`
}

func (h *Handler) luring(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Tanpa sinyal · e-Posyandu")
	// Pencatatan tanpa sinyal dapat berlangsung lebih lama dari batas diam sesi; peringatan sesi tidak dipasang di
	// halaman ini. Sesi server tetap berakhir; pengiriman antrean meminta masuk kembali bila perlu.
	d.IdleMS = 0
	d.PenggunaID = sess.UserID
	h.render(w, http.StatusOK, "posyandu_luring", d)
}

func (h *Handler) dataLuring(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "e-Posyandu")
	if !d.Ada {
		tulisJSON(w, http.StatusForbidden, map[string]any{"pesan": d.Alasan})
		return
	}
	out := DataLuring{Posyandu: d.Pos.Nama, PosyanduID: d.Pos.ID, Pengguna: sess.UserID, Dibuat: d.Now, Kedaluwarsa: d.Now.Add(MasaDaftar),
		Kelompok: []KelompokLuring{}, Sasaran: []SasaranLuring{}, Kunjungan: []KunjunganLuring{}}
	for _, k := range h.s.M.Kelompok {
		kl := KelompokLuring{Kode: k.Kode, Nama: k.Nama, Isian: []IsianLuring{}}
		for _, x := range h.s.M.Isian[k.Kode] {
			il := IsianLuring{Kode: x.Kode, Label: x.Label, Satuan: x.Satuan, Jenis: x.Jenis, Wajib: x.Wajib, JK: x.JK, Pilihan: x.Pilihan}
			if x.Jenis != "pilihan" {
				il.Min, il.Maks = rajal.TeksPersepuluhan(x.Min), rajal.TeksPersepuluhan(x.Maks)
			}
			kl.Isian = append(kl.Isian, il)
		}
		out.Kelompok = append(out.Kelompok, kl)
	}
	// Warga desa Posyandu ditambah sasaran dari desa lain yang pernah dicatat di Posyandu ini (13 bulan terakhir).
	ada := map[string]bool{}
	tambah := func(p loket.Pasien) {
		if ada[p.ID] || !h.diWilayah(d.Unit, p) {
			return
		}
		ks := h.kelompokCocok(p, d.Now)
		if len(ks) == 0 {
			return
		}
		ada[p.ID] = true
		s := SasaranLuring{ID: p.ID, Nama: p.Nama, JK: p.JK, Umur: p.Umur(d.Now)}
		for _, k := range ks {
			s.Kelompok = append(s.Kelompok, k.Kode)
		}
		out.Sasaran = append(out.Sasaran, s)
	}
	for _, p := range h.lk.PasienDesa(d.Desa.Nama) {
		tambah(p)
	}
	for _, c := range h.s.Antara(d.Unit.ID, d.Pos.ID, d.Now.Add(-JangkaMuat), d.Now.Add(time.Minute)) {
		if p, ok := h.lk.PasienByID(c.PasienID); ok {
			tambah(p)
		}
	}
	for _, t := range h.s.DaftarTindakLanjut(d.Unit.ID, d.Pos.ID, d.Now, h.terlayani(d.Unit)) {
		if p, ok := h.lk.PasienByID(t.PasienID); ok {
			out.Kunjungan = append(out.Kunjungan, KunjunganLuring{Nama: p.Nama, Alamat: alamatSingkat(p), Tindakan: h.s.M.TeksTindakan(t.Kode)})
		}
	}
	if h.s.Audit != nil {
		h.s.Audit(sess.Pelaku(d.Unit.ID), "EXPORT_DATA daftar sasaran luring posyandu", d.Pos.ID)
	}
	tulisJSON(w, http.StatusOK, out)
}

// KirimanLuring adalah satu catatan dari antrean HP kader.
type KirimanLuring struct {
	ID       string            `json:"id"` // client_mutation_id (UUID)
	Pasien   string            `json:"pasien"`
	Kelompok string            `json:"kelompok"`
	Waktu    time.Time         `json:"waktu"`
	Isian    map[string]string `json:"isian"`
}

// HasilKirim adalah jawaban per catatan. Status: "tersimpan", "sudah" (pernah diterima), atau "ditolak".
type HasilKirim struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Pesan  string `json:"pesan,omitempty"`
	Rujuk  bool   `json:"rujuk"`
	Hasil  string `json:"hasil,omitempty"` // tautan halaman hasil
}

func tulisJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("tulis JSON e-Posyandu: %v", err)
	}
}

func (h *Handler) sinkron(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "e-Posyandu")
	if !d.Ada {
		tulisJSON(w, http.StatusForbidden, map[string]any{"pesan": d.Alasan})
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
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maksBodyKirim))
	if err := dec.Decode(&in); err != nil || len(in.Catatan) > maksKirim {
		tulisJSON(w, http.StatusBadRequest, map[string]any{"pesan": "Kiriman tidak terbaca atau terlalu besar. Kirim paling banyak 100 catatan sekaligus."})
		return
	}
	out := make([]HasilKirim, 0, len(in.Catatan))
	for _, x := range in.Catatan {
		out = append(out, h.terimaLuring(r, d, sess.Nama, sess.UserID, sess.Pelaku(d.Unit.ID), x))
	}
	tulisJSON(w, http.StatusOK, map[string]any{"hasil": out})
}

func (h *Handler) terimaLuring(r *http.Request, d page, nama, userID string, oleh audit.Pelaku, x KirimanLuring) HasilKirim {
	tolak := func(pesan string) HasilKirim { return HasilKirim{ID: x.ID, Status: "ditolak", Pesan: pesan} }
	x.ID = strings.ToLower(x.ID)
	if !MutasiSah(x.ID) {
		return tolak("Kode catatan tidak sah.")
	}
	k, ok := h.s.M.KelompokByKode(x.Kelompok)
	p, ada := h.lk.PasienByID(x.Pasien)
	if !ok || !ada || !h.diWilayah(d.Unit, p) {
		return tolak("Sasaran atau kelompok tidak ditemukan di wilayah kerja Puskesmas.")
	}
	switch {
	case x.Waktu.IsZero() || x.Waktu.After(d.Now.Add(maksMaju)):
		return tolak("Waktu pencatatan tidak sah (periksa jam dan tanggal HP).")
	case x.Waktu.Before(d.Now.Add(-MaksMundur)):
		return tolak("Catatan lebih dari 31 hari; serahkan ke nakes Puskesmas untuk dicatat manual.")
	}
	bulan := rajal.UmurBulan(p, x.Waktu)
	if bulan < 0 || !k.Cocok(bulan, p.JK) {
		return tolak("Sasaran tidak termasuk kelompok " + k.Nama + " pada tanggal pencatatan.")
	}
	bersih, errs := h.s.M.Validasi(k.Kode, p.JK, x.Isian)
	if len(errs) > 0 {
		var pesan []string
		for _, isi := range h.s.M.IsianUntuk(k.Kode, p.JK) {
			if e := errs[isi.Kode]; e != "" {
				pesan = append(pesan, e)
			}
		}
		return tolak(strings.Join(pesan, " "))
	}
	c := Catatan{MutasiID: x.ID, Unit: d.Unit.ID, Posyandu: d.Pos.ID, PasienID: p.ID, Kelompok: k.Kode, Waktu: x.Waktu, Isian: bersih,
		Oleh: nama, OlehID: userID, Sumber: SumberLuring}
	c, baru, err := h.s.Simpan(r.Context(), c, p.JK, bulan, oleh)
	if err != nil {
		for _, aman := range []error{ErrMutasi, ErrTidakCocok, ErrTanpaTglLhr} {
			if errors.Is(err, aman) {
				m := aman.Error()
				return tolak(strings.ToUpper(m[:1]) + m[1:] + ".")
			}
		}
		log.Printf("sinkron catatan Posyandu: %v", err)
		return HasilKirim{ID: x.ID, Status: "gagal", Pesan: "Gangguan server; catatan tetap di HP dan dikirim ulang nanti."}
	}
	if !baru {
		return HasilKirim{ID: x.ID, Status: "sudah", Rujuk: c.Rujuk(), Hasil: "/rme/posyandu/hasil/" + c.ID}
	}
	// Catatan dari hari sebelumnya ditandai di audit log (AGENTS 3.5 BACKDATE_ENTRY).
	if awalHari(c.Waktu).Before(awalHari(d.Now)) && h.s.Audit != nil {
		h.s.Audit(oleh, "BACKDATE_ENTRY catatan posyandu "+TglID(c.Waktu), c.ID)
	}
	return HasilKirim{ID: x.ID, Status: "tersimpan", Rujuk: c.Rujuk(), Hasil: "/rme/posyandu/hasil/" + c.ID}
}

// sw melayani service worker e-Posyandu dari jalur /rme/posyandu/ agar cakupannya halaman e-Posyandu saja.
func (h *Handler) sw(w http.ResponseWriter, r *http.Request) {
	if h.Aset == nil {
		http.NotFound(w, r)
		return
	}
	b, err := fs.ReadFile(h.Aset, "static/js/posyandu-sw.js")
	if err != nil {
		log.Printf("service worker e-Posyandu: %v", err)
		http.Error(w, "Terjadi gangguan pada server.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if _, err := w.Write(b); err != nil {
		log.Printf("tulis service worker e-Posyandu: %v", err)
	}
}
