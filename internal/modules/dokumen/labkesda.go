package dokumen

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kop"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/qrsvg"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/typst"
)

// JenisLabkesda adalah kode jenis dokumen Hasil Laboratorium Labkesda pada kode verifikasi QR.
const JenisLabkesda = "LKD"

// NamaLabkesda dan AlamatLabkesda dipakai sebagai kop cetak PDF resmi Labkesda (tanpa kode Puskesmas).
const (
	NamaLabkesda   = "UPT Laboratorium Kesehatan Daerah Kabupaten Kapuas"
	AlamatLabkesda = "Dinas Kesehatan Kabupaten Kapuas"
)

const (
	unitLabkesda          = "labkesda-kapuas"
	peranLabkesda         = "lab_analyst"
	statusSelesaiLabkesda = "SELESAI"
)

// catatanSensitifLabkesda adalah peringatan Pasal 33 UU PDP pada PDF dan verifikasi QR publik.
const catatanSensitifLabkesda = "Hasil sensitif (Pasal 33 UU PDP): serahkan langsung dengan konseling oleh petugas/dokter berwenang; hasil sensitif ditahan dari verifikasi QR publik."

// LangkahLabkesda adalah ringkasan satu perubahan status spesimen untuk pencetakan PDF dan QR.
type LangkahLabkesda struct {
	Status string
	Waktu  time.Time
	Oleh   string
}

// SpesimenLabkesda adalah salinan data spesimen Labkesda tanpa dependensi paket (menghindari import cycle tes).
type SpesimenLabkesda struct {
	Kode      string
	UnitAsal  string
	NamaSamar string
	JK        string
	Umur      string
	Tes       []string
	Status    string
	Hasil     map[string]string
	Catatan   string
	Riwayat   []LangkahLabkesda
	Dibuat    time.Time
	Mandiri   bool
	NoRM      string
	Pengirim  string
	Rujukan   map[string]string
}

// TarifLabkesda adalah metadata parameter pasien mandiri yang diperlukan untuk cetak PDF dan filter Pasal 33.
type TarifLabkesda struct {
	Kode     string
	Uraian   string
	Sensitif bool
}

// SumberLabkesda memasok data spesimen tervalidasi dan katalog tarif Labkesda ke modul dokumen.
type SumberLabkesda interface {
	Ambil(kode string) (SpesimenLabkesda, bool)
	DaftarSelesai() []SpesimenLabkesda
	DaftarTarif() []TarifLabkesda
}

func validatorLabkesda(sp SpesimenLabkesda) (string, time.Time) {
	for i := len(sp.Riwayat) - 1; i >= 0; i-- {
		if sp.Riwayat[i].Status == statusSelesaiLabkesda {
			return sp.Riwayat[i].Oleh, sp.Riwayat[i].Waktu
		}
	}
	return "", time.Time{}
}

func labelJKLabkesda(jk string) string {
	switch jk {
	case "L":
		return "Laki-laki"
	case "P":
		return "Perempuan"
	default:
		return atauStrip(jk)
	}
}

func namaAsalLabkesda(lk *loket.Store, sp SpesimenLabkesda) string {
	if sp.Mandiri {
		return "Pasien mandiri"
	}
	if lk != nil {
		for _, u := range lk.Units {
			if u.ID == sp.UnitAsal {
				return u.Nama
			}
		}
	}
	return atauStrip(sp.UnitAsal)
}

// SidikLabkesda menghitung sidik SHA-256 deterministik isi hasil Labkesda yang tercetak.
func SidikLabkesda(sp SpesimenLabkesda) string {
	type pasang struct {
		Kode  string `json:"kode"`
		Nilai string `json:"nilai"`
	}
	items := make([]pasang, 0, len(sp.Tes))
	for _, k := range sp.Tes {
		items = append(items, pasang{Kode: k, Nilai: sp.Hasil[k]})
	}
	valOleh, valAt := validatorLabkesda(sp)
	b, err := json.Marshal(struct {
		Kode      string
		Items     []pasang
		Catatan   string
		ValidOleh string
		ValidAt   string
	}{sp.Kode, items, sp.Catatan, valOleh, valAt.UTC().Format(time.RFC3339Nano)})
	if err != nil {
		return ""
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// DataLabkesda menyusun isi data.json untuk template baku hasil_lab.typ bagi spesimen Labkesda.
// Identitas pasien memakai data tersamar (tanpa NIK). Kode verifikasi dan PIN diisi pemanggil.
func DataLabkesda(sp SpesimenLabkesda, asalNama string, cat *rajal.Catalog, tarif []TarifLabkesda, now time.Time) DataHasilLab {
	valOleh, valAt := validatorLabkesda(sp)
	peminta := atauStrip(asalNama)
	if sp.Mandiri {
		if sp.Pengirim != "" {
			peminta = sp.Pengirim
		} else {
			peminta = "Pasien mandiri"
		}
	}
	d := DataHasilLab{
		Versi:   VersiTemplatLab,
		Dicetak: tglPanjang(now) + " " + now.In(loket.WIB).Format("15.04"),
		KopSurat: KopSurat{Kop: kop.Data{
			Model:      kop.ModelSederhana,
			Pemerintah: kop.BawaanPemerintah,
			Dinas:      kop.BawaanDinas,
			Nama:       NamaLabkesda,
			Alamat:     AlamatLabkesda,
		}},
		Unit:      DataUnit{Nama: NamaLabkesda, Alamat: AlamatLabkesda, Kode: "—"},
		No:        sp.Kode,
		Pasien:    DataPasien{Nama: sp.NamaSamar, NoRM: atauStrip(sp.NoRM), NIK: "—", JK: labelJKLabkesda(sp.JK), Umur: atauStrip(sp.Umur)},
		Kunjungan: tglPanjang(sp.Dibuat) + " " + sp.Dibuat.In(loket.WIB).Format("15.04") + " WIB",
		Peminta:   peminta,
		Catatan:   sp.Catatan,
		Validator: atauStrip(valOleh),
		Sidik:     SidikPendek(SidikLabkesda(sp)),
	}
	if !valAt.IsZero() {
		d.Divalidasi = tglPanjang(valAt) + " " + valAt.In(loket.WIB).Format("15.04") + " WIB"
	}
	adaSensitif := false
	for _, k := range sp.Tes {
		nilai := sp.Hasil[k]
		if sp.Mandiri {
			baris := BarisLab{Nama: k, Hasil: atauStrip(nilai), Rujukan: atauStrip(sp.Rujukan[k]), Sensitif: true}
			for _, t := range tarif {
				if t.Kode == k {
					baris.Nama = t.Uraian
					baris.Sensitif = t.Sensitif
					break
				}
			}
			adaSensitif = adaSensitif || baris.Sensitif
			d.Baris = append(d.Baris, baris)
			continue
		}
		baris := BarisLab{Nama: k, Hasil: atauStrip(nilai), Rujukan: "—", Sensitif: true}
		if cat != nil {
			if def, ok := cat.LabByKode(k); ok {
				baris.Nama = def.Nama
				baris.Satuan = def.Satuan
				baris.Rujukan = def.TeksRujukan(sp.JK)
				baris.LOINC = def.LOINC
				baris.Sensitif = def.Sensitif
				if tanda, sah := def.TandaiHasil(nilai, sp.JK); sah {
					baris.Tanda = TeksTanda(tanda)
					d.Kritis = d.Kritis || rajal.Kritis(tanda)
				}
			}
		}
		adaSensitif = adaSensitif || baris.Sensitif
		d.Baris = append(d.Baris, baris)
	}
	if adaSensitif {
		if d.Catatan != "" {
			d.Catatan += " "
		}
		d.Catatan += catatanSensitifLabkesda
	}
	return d
}

func (p *Pemeriksa) cariLabkesda(kode string) (SpesimenLabkesda, bool) {
	if p.Labkesda == nil || len(kode) != 22 {
		return SpesimenLabkesda{}, false
	}
	for _, sp := range p.Labkesda.DaftarSelesai() {
		if sp.Status != statusSelesaiLabkesda {
			continue
		}
		if p.Pen.Cocok(JenisLabkesda, sp.Kode, kode) {
			return sp, true
		}
	}
	return SpesimenLabkesda{}, false
}

func (p *Pemeriksa) infoLabkesda(sp SpesimenLabkesda, kode string) Info {
	valOleh, valAt := validatorLabkesda(sp)
	return Info{
		Kode:           kode,
		Jenis:          "Hasil Laboratorium Labkesda",
		Nomor:          sp.Kode,
		Faskes:         NamaLabkesda,
		NamaSamar:      sp.NamaSamar,
		Ditandatangani: true,
		SidikSah:       true,
		Penandatangan:  valOleh,
		Peran:          "PJ Laboratorium Labkesda",
		Waktu:          valAt,
	}
}

// rincianLabkesda menyusun isi verifikasi QR lapis kedua setelah PIN cocok.
// Seluruh hasil sensitif ditahan (Pasal 33 UU PDP) dan catatan bebas laboratorium tidak ditampilkan di web publik.
func (p *Pemeriksa) rincianLabkesda(sp SpesimenLabkesda) []Pasangan {
	var cat *rajal.Catalog
	if p.Rj != nil {
		cat = p.Rj.Cat
	}
	asal := namaAsalLabkesda(p.Lk, sp)
	d := DataLabkesda(sp, asal, cat, p.Labkesda.DaftarTarif(), p.Now())
	out := []Pasangan{
		{"Pasien", d.Pasien.Nama},
		{"Asal spesimen", asal},
		{"Tanggal spesimen", d.Kunjungan},
		{"Divalidasi", d.Validator + ", " + d.Divalidasi},
	}
	tahan := false
	for _, x := range d.Baris {
		if x.Sensitif {
			tahan = true
			continue // Pasal 33 UU PDP: hasil sensitif tidak ditampilkan di verifikasi QR publik.
		}
		v := x.Hasil
		if x.Satuan != "" {
			v += " " + x.Satuan
		}
		if x.Tanda != "" {
			v += " (" + x.Tanda + ")"
		}
		out = append(out, Pasangan{x.Nama, v})
	}
	if tahan {
		out = append(out, Pasangan{"Catatan", "Sebagian hasil sensitif tidak ditampilkan di sini; hasil sensitif tidak ditampilkan di verifikasi publik, tanyakan langsung kepada petugas."})
	}
	return out
}

// labkesdaPDF mencetak PDF resmi hasil pemeriksaan Labkesda ber-QR memakai template baku hasil_lab.typ.
// Kop Labkesda tidak melewati berKop/kirimPDF agar tidak tertimpa kop Puskesmas. Audit wajib gagal-tertutup (PR #319).
func (h *Handler) labkesdaPDF(w http.ResponseWriter, r *http.Request) {
	if h.Pem == nil || h.Pem.Labkesda == nil {
		http.NotFound(w, r)
		return
	}
	sess, adaSesi := auth.FromContext(r.Context())
	if adaSesi && sess.Aktif.FacilityID != unitLabkesda {
		if h.Pem.Lk != nil {
			h.Pem.Lk.Catat(sess.Pelaku(auth.UnitID(r)), "DENIED GET /labkesda/spesimen/pdf", "bukan petugas Labkesda")
		}
		http.Error(w, "Ruang kerja ini hanya untuk petugas Labkesda Kabupaten.", http.StatusForbidden)
		return
	}
	sp, ok := h.Pem.Labkesda.Ambil(r.PathValue("kode"))
	if !ok || sp.Status != statusSelesaiLabkesda {
		http.NotFound(w, r)
		return
	}
	var cat *rajal.Catalog
	if h.Pem.Rj != nil {
		cat = h.Pem.Rj.Cat
	}
	d := DataLabkesda(sp, namaAsalLabkesda(h.Pem.Lk, sp), cat, h.Pem.Labkesda.DaftarTarif(), h.Pem.Now())
	d.VerifikasiURL = h.AlamatVerifikasi(r, h.Pem.Pen.Kode(JenisLabkesda, sp.Kode))
	d.PIN = h.Pem.Pen.PIN(JenisLabkesda, sp.Kode)
	if !h.daftarkan(w, r, "/labkesda/spesimen/"+url.PathEscape(sp.Kode), Ringkasan{Jenis: JenisLabkesda, Unit: unitLabkesda,
		Info: h.Pem.infoLabkesda(sp, h.Pem.Pen.Kode(JenisLabkesda, sp.Kode))}) {
		return
	}

	svg, err := qrsvg.SVG(d.VerifikasiURL)
	var pdf []byte
	if err == nil {
		// Oper d by value (bukan &d) agar kop Labkesda tetap utuh dan tidak melewati mutasi berKop.
		pdf, err = h.Mesin.Cetak(r.Context(), "hasil_lab", d, map[string][]byte{"qr.svg": []byte(svg)})
	}
	if err != nil {
		alasan := "gagal"
		if errors.Is(err, typst.ErrTidakTersedia) {
			alasan = "tidak"
		} else {
			log.Printf("PDF hasil_lab labkesda: %v", err)
		}
		http.Redirect(w, r, "/labkesda/spesimen/"+url.PathEscape(sp.Kode)+"?pdf="+alasan, http.StatusSeeOther) // #nosec G710 -- kode dari spesimen yang ditemukan
		return
	}

	pelaku := auth.PelakuDari(r, peranLabkesda)
	const aksiAudit = "PRINT_CERT PDF Hasil Labkesda"
	if h.Audit != nil {
		if err := audit.CatatKeras(context.WithoutCancel(r.Context()), h.Audit, pelaku, aksiAudit, sp.Kode, h.Pem.Now()); err != nil {
			log.Printf("PDF hasil labkesda batal karena gagal catat jejak: %v", err)
			http.Error(w, audit.PesanGagalKeras, http.StatusInternalServerError)
			return
		}
	} else if h.Pem.Lk != nil {
		h.Pem.Lk.Catat(pelaku, aksiAudit, sp.Kode)
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="hasil-labkesda-`+sp.Kode+`.pdf"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(pdf); err != nil { // #nosec G705 -- berkas PDF dari Typst (Content-Type application/pdf, nosniff), bukan HTML
		log.Printf("tulis PDF labkesda: %v", err)
	}
}
