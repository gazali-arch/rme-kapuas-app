package rajal

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Rekam Medis Pasien: riwayat kunjungan satu pasien seperti map rekam medis kertas. Rincian kunjungan di Puskesmas
// aktif tampil langsung. Rincian kunjungan di Puskesmas lain hanya tampil setelah petugas memilih dasar baku
// pembukaan (persetujuan pasien, persetujuan keluarga terdekat, atau gawat darurat; lihat dasar_lintas.go), dan
// pembukaan itu dicatat sebagai VIEW_CROSS_FACILITY_RECORD (AGENTS 3.5).

// Pita adalah warna map rekam medis (AGENTS 4: selalu disertai ikon dan label agar ramah buta warna).
type Pita struct{ Label, Kelas, Ikon string }

var (
	pitaDewasa = Pita{"Dewasa", "pita-dewasa", "user-round"}
	pitaAnak   = Pita{"Anak", "pita-anak", "hand-heart"}
	pitaLansia = Pita{"Lansia", "pita-lansia", "heart-pulse"}
	pitaKIA    = Pita{"KIA dan KB", "pita-kia", "baby"}
	pitaGigi   = Pita{"Gigi", "pita-gigi", "tooth"}
	pitaIGD    = Pita{"IGD", "pita-igd", "ambulance"}
	pitaP2M    = Pita{"P2M", "pita-p2m", "bug"}
)

// PitaPasien menentukan warna map menurut umur: anak (<18 tahun), lansia (≥60 tahun), selain itu dewasa.
func PitaPasien(umur int) Pita {
	switch {
	case umur >= 0 && umur < 18:
		return pitaAnak
	case umur >= 60:
		return pitaLansia
	}
	return pitaDewasa
}

// PitaKunjungan menentukan warna satu kunjungan menurut poli; poli umum mengikuti umur pasien.
func PitaKunjungan(poli string, umur int) Pita {
	switch poli {
	case "KIA":
		return pitaKIA
	case "GIGI":
		return pitaGigi
	case "UGD":
		return pitaIGD
	case "TB":
		return pitaP2M
	case "ANAK":
		return pitaAnak
	}
	return PitaPasien(umur)
}

// EntriRM adalah satu kunjungan pada rekam medis pasien.
type EntriRM struct {
	B                   loket.Baris
	UnitNama            string
	DiUnit              bool // kunjungan di Puskesmas aktif
	Rinci               bool // rincian boleh ditampilkan
	LuarDesa            bool // ditutup untuk peran Pustu karena di luar desa penugasan
	Pita                Pita
	Jenis               string
	Keluhan             string
	TTV                 string
	Asesmen             string
	Rencana             string
	Tindakan            string
	Vaksin              string
	Dx                  []Dx
	Resep               []Resep
	TindakanTerstruktur []Tindakan
	Hasil               []HasilCKG
	Lab                 []HasilLabRingkas
	ResepSamar          bool // obat disembunyikan (kunjungan memuat data HIV, sesi tak berhak)
	TampilHIV           bool // data HIV tampil apa adanya kepada yang berhak (untuk audit)
	TampilLabSens       bool // hasil lab sensitif tampil apa adanya kepada yang berhak (untuk audit)
	LabOleh             string
	Selesai             bool
	Waktu               time.Time
	TTD                 *TandaTangan
	TTDSah              bool
	Addenda             []Addendum // addendum pemeriksaan, berurutan waktu
	AddTerbatas         int        // addendum yang disembunyikan (kunjungan memuat data HIV, sesi tak berhak)
}

type rmPage struct {
	pageBase
	P                                loket.Pasien
	Umur                             int
	Pita                             Pita
	Entri                            []EntriRM
	Lain                             int  // jumlah kunjungan di Puskesmas lain yang rinciannya belum dibuka
	Lintas                           bool // rincian lintas Puskesmas sedang dibuka
	Dasar                            DasarLintas
	ErrDasar                         map[string]string // galat per kolom formulir dasar pembukaan
	PilDasar, PilBentuk, PilHubungan []OpsiLintas
	Jendela                          int  // hari riwayat yang termuat di memori
	Arsip                            bool // riwayat lama dibaca dari database
	Tahun                            int  // rentang riwayat arsip (tahun)
	Tautan                           []TautanTahun
	AksiLintas                       string
	Terpotong                        bool // arsip mencapai batas BatasArsipRM
	Kembali                          string
	Terpilih                         string
}

func (h *Handler) rekamMedis(w http.ResponseWriter, r *http.Request) {
	h.tampilRM(w, r, false, DasarLintas{}, nil)
}

// rekamMedisLintas membuka rincian kunjungan di Puskesmas lain setelah dasar pembukaan baku dipilih.
func (h *Handler) rekamMedisLintas(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		h.kosong(w, r, http.StatusBadRequest, "Formulir tidak dapat dibaca.")
		return
	}
	dasar, gal := BacaDasarLintas(r.PostForm)
	h.tampilRM(w, r, true, dasar, gal)
}

func (h *Handler) tampilRM(w http.ResponseWriter, r *http.Request, lintas bool, dasar DasarLintas, galat map[string]string) {
	b := h.base(r, "Rekam medis pasien")
	b.Tab = "rm"
	pid := r.PathValue("pid")
	if lintas {
		pid = r.PostFormValue("pid")
	}
	p, ok := h.s.Lk.PasienByID(pid)
	if !ok {
		h.kosong(w, r, http.StatusNotFound, "Pasien tidak ditemukan.")
		return
	}
	d := rmPage{pageBase: b, P: p, Umur: UmurTahun(p, b.Now), Jendela: int(loket.JendelaMuat.Hours() / 24), Dasar: dasar,
		PilDasar: PilihanDasarLintas, PilBentuk: PilihanBentukLintas, PilHubungan: PilihanHubunganLintas,
		Terpilih: r.URL.Query().Get("v")}
	d.Pita = PitaPasien(d.Umur)
	d.Tahun = tahunRM(r.URL.Query().Get("tahun"))
	// Tombol kembali ke pemeriksaan asal (?v=V-0001): hanya ID kunjungan yang sah di Puskesmas ini.
	if v := r.URL.Query().Get("v"); v != "" && h.s.Lk.UnitKunjungan(v) == b.Unit.ID {
		d.Kembali = "/rme/poli/periksa/" + v
	}
	status := http.StatusOK
	if lintas {
		if len(galat) > 0 {
			d.ErrDasar = galat
			lintas, status = false, http.StatusUnprocessableEntity
		}
	}
	d.Lintas = lintas
	dibuka := 0 // kunjungan di Puskesmas lain yang rinciannya benar-benar ditampilkan
	nama := map[string]string{}
	for _, u := range h.s.Lk.Units {
		nama[u.ID] = u.Nama
	}
	tambah := func(x loket.BarisUnit, enc Encounter, addenda []Addendum) {
		e := EntriRM{B: x.Baris, UnitNama: nama[x.UnitID], DiUnit: x.UnitID == b.Unit.ID, Jenis: x.K.Jenis, Waktu: x.K.Daftar}
		e.Rinci = e.DiUnit || lintas
		// Nakes Pustu hanya melihat rincian kunjungan di titik layanan desanya, juga pada rekam medis lintas.
		luarDesa := e.Rinci && !h.bolehKunjungan(r, x.K)
		if luarDesa {
			e.Rinci, e.LuarDesa = false, true
		}
		e.Pita = PitaKunjungan(x.K.PoliKode, d.Umur)
		if !e.Rinci {
			if !luarDesa {
				d.Lain++ // kunjungan Pustu di luar desa tidak dapat dibuka dengan alasan, jadi tidak dihitung
			}
			d.Entri = append(d.Entri, e)
			return
		}
		h.isiEntri(&e, x.Baris, enc)
		e.Addenda = addenda
		// Data HIV dan lab sensitif: hanya yang lolos bolehHIV. Kunjungan di Puskesmas lain selalu disamarkan,
		// karena Poli TB dan pemeriksa dinilai pada unit aktif.
		if !e.DiUnit || !h.bolehHIVReq(r, x.Baris, enc) {
			samarkanEntri(&e, enc)
		} else {
			e.TampilHIV = KunjunganHIV(enc)
			e.TampilLabSens = AdaSensitifTampil(e.Lab)
		}
		if !e.DiUnit {
			dibuka++
		}
		d.Entri = append(d.Entri, e)
	}
	dimuat := map[string]bool{}
	for _, x := range h.s.Lk.RiwayatPasien(p.ID) {
		dimuat[x.K.ID] = true
		tambah(x, h.s.Get(x.K.ID), h.s.Addenda(x.K.ID))
	}
	if h.Arsip != nil {
		d.Arsip = true
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		lama, err := h.Arsip.RiwayatLama(ctx, p.ID, b.Now.AddDate(-d.Tahun, 0, 0), b.Now.Add(time.Minute), BatasArsipRM)
		cancel()
		if err != nil {
			log.Printf("arsip rekam medis %s: %v", p.ID, err)
			d.Pesan = "Riwayat lama belum dapat dibaca dari database. Kunjungan 90 hari terakhir tetap tampil."
		}
		d.Terpotong = len(lama) >= BatasArsipRM
		for _, a := range lama {
			if dimuat[a.K.ID] {
				continue
			}
			poli, _ := loket.PoliByKode(a.K.PoliKode)
			tambah(loket.BarisUnit{Baris: loket.Baris{K: a.K, P: p, Poli: poli}, UnitID: a.UnitID}, a.E, a.Addenda)
		}
		sort.SliceStable(d.Entri, func(i, j int) bool { return d.Entri[i].B.K.Daftar.After(d.Entri[j].B.K.Daftar) })
	}
	h.catatAksesRM(r, p.ID, d.Entri)
	if lintas && (dibuka > 0 || !h.peranPustu(r)) {
		h.s.Lk.Catat(h.oleh(r), "VIEW_CROSS_FACILITY_RECORD", dasar.Target(p.ID))
	}
	tautan := func(tahun int) string {
		v := url.Values{"tahun": {strconv.Itoa(tahun)}}
		if d.Kembali != "" {
			v.Set("v", d.Terpilih)
		}
		return v.Encode()
	}
	d.AksiLintas = "/rme/poli/rm-lintas?" + tautan(d.Tahun)
	for _, t := range PilihanTahunRM {
		d.Tautan = append(d.Tautan, TautanTahun{N: t, URL: "/rme/poli/rm/" + p.ID + "?" + tautan(t), Aktif: t == d.Tahun})
	}
	h.render(w, status, "rm_pasien", "layout", d)
}

// peranPustu menyatakan peran aktif adalah nakes Pustu (dibatasi desa penugasan).
func (h *Handler) peranPustu(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	return ok && auth.Boleh(sess.Aktif.Peran, auth.IzinPustu)
}

// TautanTahun adalah satu pilihan rentang riwayat.
type TautanTahun struct {
	N     int
	URL   string
	Aktif bool
}

// BatasArsipRM adalah jumlah kunjungan arsip terbanyak yang dibaca sekali tampil.
const BatasArsipRM = 200

// PilihanTahunRM adalah rentang riwayat yang dapat dipilih; 25 tahun sesuai masa simpan rekam medis.
var PilihanTahunRM = []int{1, 5, 10, 25}

// tahunRM membaca pilihan rentang tahun; nilai di luar pilihan memakai 5 tahun.
func tahunRM(v string) int {
	n, err := strconv.Atoi(v)
	if err == nil {
		for _, t := range PilihanTahunRM {
			if t == n {
				return n
			}
		}
	}
	return 5
}

// isiEntri mengisi rincian klinis satu kunjungan dari isi pemeriksaannya.
func (h *Handler) isiEntri(e *EntriRM, x loket.Baris, enc Encounter) {
	f := enc.Fields
	e.Keluhan, e.Asesmen, e.Rencana, e.Tindakan = f["keluhan_utama"], f["soap_a"], f["soap_p"], f["tindakan"]
	if f["td_sis"] != "" && f["td_dia"] != "" {
		e.TTV = "TD " + f["td_sis"] + "/" + f["td_dia"] + " mmHg"
	}
	for _, k := range [][2]string{{"suhu", "Suhu %s °C"}, {"nadi", "Nadi %s x/menit"}, {"bb", "BB %s kg"}, {"tb", "TB %s cm"}} {
		if v := f[k[0]]; v != "" {
			if e.TTV != "" {
				e.TTV += " · "
			}
			e.TTV += strings.Replace(k[1], "%s", v, 1)
		}
	}
	if v, ok := h.s.Cat.VaksinByKode(f["imun_vaksin"]); ok {
		e.Vaksin = v.Nama
		if f["imun_batch"] != "" {
			e.Vaksin += " (batch " + f["imun_batch"] + ")"
		}
	}
	e.Dx, e.Resep, e.Selesai, e.TTD, e.TTDSah = enc.Dx, enc.Resep, enc.Selesai, enc.TTD, TTDSah(enc)
	e.Lab, e.LabOleh, _ = h.hasilLab(x.K.ID, enc)
	e.TindakanTerstruktur = enc.Tindakan
	if enc.Selesai {
		e.Waktu = enc.SelesaiAt
	}
	if ModeCKG(x.K) {
		e.Hasil, _ = h.hasilCKG(x, x.K.Daftar, enc)
	}
}

// samarkanEntri mengganti diagnosis HIV, menyembunyikan obat pada kunjungan yang memuat data HIV, dan menyamarkan hasil
// lab sensitif. Hanya tampilan: Encounter tersimpan tidak disentuh. Keterbatasan: katalog obat tidak punya penanda
// ARV, jadi obat disembunyikan seluruhnya hanya pada kunjungan yang memuat data HIV (diagnosis, hiv_*, tb_hiv*). ARV
// pada kunjungan tanpa penanda itu (mis. PEP atau PrEP tanpa diagnosis) tetap tampil. Teks bebas (keluhan, asesmen,
// rencana) tidak disaring.
func samarkanEntri(e *EntriRM, enc Encounter) {
	hiv := KunjunganHIV(enc)
	if hiv { // isi addendum bebas dan bisa menyebut data HIV: hanya jumlahnya yang tampil
		e.AddTerbatas, e.Addenda = len(e.Addenda), nil
	}
	e.Dx = SamarkanDxHIV(e.Dx)
	e.Lab = SamarkanLabSensitif(e.Lab)
	if hiv && len(e.Resep) > 0 {
		e.Resep, e.ResepSamar = nil, true
	}
}

// catatAksesRM mencatat satu entri audit tanpa isi bila rekam medis menampilkan data HIV atau hasil lab sensitif
// apa adanya kepada yang berhak. Peredaman sama dengan VIEW layar periksa (JendelaAuditView).
func (h *Handler) catatAksesRM(r *http.Request, pid string, entri []EntriRM) {
	var jenis []string
	var hiv, lab bool
	for _, e := range entri {
		hiv, lab = hiv || e.TampilHIV, lab || e.TampilLabSens
	}
	if hiv {
		jenis = append(jenis, "HIV")
	}
	if lab {
		jenis = append(jenis, "lab sensitif")
	}
	if len(jenis) == 0 {
		return
	}
	pelaku := h.oleh(r)
	id := pelaku.UserID
	if id == "" {
		id = pelaku.Username
	}
	bagian := strings.Join(jenis, ", ")
	if !h.redamView.perlu("rm|" + id + "|" + pid + "|" + bagian) {
		return
	}
	h.s.Lk.Catat(pelaku, "VIEW rekam medis", pid+" bagian sensitif: "+bagian)
}
