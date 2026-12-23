package rajal

import (
	"fmt"
	"io/fs"
	"strings"
	"time"
	"unicode/utf8"
)

// Antraks (anthrax) pada layar pemeriksaan, menurut Postman SATUSEHAT 47 (Use Case Anthrax). Isian dimuat dari
// data/klinis/anthrax-isian.csv, pilihan berkode dari data/klinis/anthrax-kode.csv.
//
// Aplikasi hanya mencatat. Aplikasi tidak menetapkan diagnosis, definisi kasus, atau kriteria klinis: sumber tidak
// memuatnya. Pilihan tanpa kode resmi di sumber dibiarkan kosong kodenya dan ditandai "perlu konfirmasi" pada
// kolom sumber. Bagian ini berisi data zoonosis, bukan HIV atau TB, jadi tidak diperlakukan sebagai data sensitif
// khusus; setiap simpan tetap tercatat di jejak audit oleh Store.edit seperti bagian lain.

// prefiksAnthrax adalah awalan nama isian antraks pada formulir (anthrax_<kode>).
const prefiksAnthrax = "anthrax_"

const batasTeksAnthrax = 200

// KodeAnthrax adalah satu pilihan berkode antraks. Sistem dan Kode kosong bila sumber tidak memuat kode.
type KodeAnthrax struct {
	Kelompok, Sistem, Kode, Padanan, Label, Sumber string
}

// IsianAnthrax adalah satu isian antraks. Jenis: pilihan, multi, tanggal, tanggaljam, teks.
type IsianAnthrax struct {
	Bagian, BagianLabel, Kode, Label, Jenis, Kelompok, KodeObs string
	Pilihan                                                    []string
}

// Isian mengembalikan nama isian formulir.
func (x IsianAnthrax) Isian() string { return prefiksAnthrax + x.Kode }

// KatalogAnthrax memuat isian dan pilihan berkode antraks.
type KatalogAnthrax struct {
	Isian []IsianAnthrax
	Kode  []KodeAnthrax
}

func loadAnthrax(fsys fs.FS) (KatalogAnthrax, error) {
	var k KatalogAnthrax
	rows, err := readCSV(fsys, "data/klinis/anthrax-kode.csv")
	if err != nil {
		return k, fmt.Errorf("memuat anthrax-kode.csv: %w", err)
	}
	kelompok := map[string][]string{}
	ada := map[string]bool{}
	for _, r := range rows {
		x := KodeAnthrax{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Label: r["label"], Sumber: r["sumber"]}
		kunci := x.Kelompok + "|" + x.Label
		tanpaKode := x.Sistem == "" && x.Kode == ""
		sah := x.Kelompok != "" && x.Label != "" && x.Sumber != "" && !ada[kunci] && (x.Sistem == "") == (x.Kode == "")
		// Pilihan tanpa kode harus dinyatakan: padanan di sumber (mis. nilai boolean) atau penanda "perlu konfirmasi".
		if tanpaKode && x.Padanan == "" && !strings.Contains(x.Sumber, ketPerluKonfirm) {
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("anthrax-kode.csv: baris %q tidak valid", kunci)
		}
		ada[kunci] = true
		kelompok[x.Kelompok] = append(kelompok[x.Kelompok], x.Label)
		k.Kode = append(k.Kode, x)
	}
	if rows, err = readCSV(fsys, "data/klinis/anthrax-isian.csv"); err != nil {
		return k, fmt.Errorf("memuat anthrax-isian.csv: %w", err)
	}
	adaIsian := map[string]bool{}
	for _, r := range rows {
		x := IsianAnthrax{Bagian: r["bagian"], BagianLabel: r["bagian_label"], Kode: r["kode"], Label: r["label"], Jenis: r["jenis"], Kelompok: r["pilihan"], KodeObs: r["kode_observasi"]}
		x.Pilihan = kelompok[x.Kelompok]
		sah := x.Bagian != "" && x.Kode != "" && x.Label != "" && !adaIsian[x.Kode]
		switch x.Jenis {
		case "pilihan", "multi":
			sah = sah && len(x.Pilihan) > 0
		case "tanggal", "tanggaljam", "teks":
			sah = sah && x.Kelompok == ""
		default:
			sah = false
		}
		if !sah {
			return k, fmt.Errorf("anthrax-isian.csv: baris %q tidak valid", x.Kode)
		}
		adaIsian[x.Kode] = true
		k.Isian = append(k.Isian, x)
	}
	wajib := []string{"fr_hewan", "fr_hewan_jenis", "fr_hewan_kontak", "fr_produk", "fr_produk_jenis", "fr_produk_kontak", "fr_pupuk", "fr_tanah", "fr_daerah",
		"abx_obat", "abx_tgl", "abx_dosis", "fisik_eskar", "fisik_eskar_lokasi", "fisik_ascites", "fisik_limfa_aksila", "fisik_edema_skrotum",
		"fisik_napas_vesikuler", "fisik_ronki_mengi", "fisik_ekspirasi_panjang", "onset_eskar", "waktu_kematian"}
	for _, kode := range wajib {
		if !adaIsian[kode] {
			return k, fmt.Errorf("anthrax-isian.csv: isian %q wajib ada untuk validasi dan peringatan", kode)
		}
	}
	return k, nil
}

// KodeAnthraxTunggal mengembalikan nama isian antraks bernilai tunggal (daftar putih penyimpanan bagian "anthrax").
func (c *Catalog) KodeAnthraxTunggal() []string {
	var out []string
	for _, x := range c.Anthrax.Isian {
		if x.Jenis != "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeAnthraxGanda mengembalikan nama isian antraks yang boleh berisi beberapa pilihan.
func (c *Catalog) KodeAnthraxGanda() []string {
	var out []string
	for _, x := range c.Anthrax.Isian {
		if x.Jenis == "multi" {
			out = append(out, x.Isian())
		}
	}
	return out
}

// KodeAnthraxDari mengembalikan pilihan berkode antraks menurut kelompok dan label.
func (c *Catalog) KodeAnthraxDari(kelompok, label string) (KodeAnthrax, bool) {
	for _, x := range c.Anthrax.Kode {
		if x.Kelompok == kelompok && x.Label == label {
			return x, true
		}
	}
	return KodeAnthrax{}, false
}

// AnthraxTerisi menyatakan ada isian antraks pada pemeriksaan.
func AnthraxTerisi(e Encounter) bool {
	for k, v := range e.Fields {
		if strings.HasPrefix(k, prefiksAnthrax) && strings.TrimSpace(v) != "" {
			return true
		}
	}
	for k, v := range e.Multi {
		if strings.HasPrefix(k, prefiksAnthrax) && len(v) > 0 {
			return true
		}
	}
	return false
}

// ValidasiAnthrax memeriksa isian antraks (galat per isian).
func (c *Catalog) ValidasiAnthrax(f map[string]string, multi map[string][]string) map[string]string {
	out := map[string]string{}
	for _, x := range c.Anthrax.Isian {
		k := x.Isian()
		v := strings.TrimSpace(f[k])
		switch x.Jenis {
		case "pilihan":
			if v != "" && !contains(x.Pilihan, v) {
				out[k] = x.Label + ": pilih salah satu dari daftar."
			}
		case "multi":
			for _, p := range multi[k] {
				if !contains(x.Pilihan, p) {
					out[k] = x.Label + ": ada pilihan yang tidak ada di daftar."
					break
				}
			}
		case "tanggal":
			if _, err := time.Parse(tataTanggal, v); v != "" && err != nil {
				out[k] = x.Label + ": tanggal tidak valid."
			}
		case "tanggaljam":
			if _, err := time.Parse(tataTanggalJam, v); v != "" && err != nil {
				out[k] = x.Label + ": tanggal dan jam tidak valid."
			}
		case "teks":
			if utf8.RuneCountInString(v) > batasTeksAnthrax {
				out[k] = fmt.Sprintf("%s: paling banyak %d karakter.", x.Label, batasTeksAnthrax)
			}
		}
	}
	if t, e := time.Parse(tataTanggalJam, strings.TrimSpace(f["anthrax_onset_eskar"])); e == nil {
		if m, e := time.Parse(tataTanggalJam, strings.TrimSpace(f["anthrax_waktu_kematian"])); e == nil && m.Before(t) && out["anthrax_waktu_kematian"] == "" {
			out["anthrax_waktu_kematian"] = "Waktu kematian tidak dapat lebih awal dari waktu mulai eskar."
		}
	}
	// Isian rinci hanya bermakna bila pertanyaan induknya dijawab Ya.
	rinci := func(induk, pesan string, anak ...string) {
		if f[prefiksAnthrax+induk] == "Ya" {
			return
		}
		for _, a := range anak {
			k := prefiksAnthrax + a
			if (strings.TrimSpace(f[k]) != "" || len(multi[k]) > 0) && out[k] == "" {
				out[k] = pesan
			}
		}
	}
	rinci("fr_hewan", "Diisi bila kontak dengan hewan sakit atau mati mendadak dijawab Ya.", "fr_hewan_jenis", "fr_hewan_kontak")
	rinci("fr_produk", "Diisi bila kontak dengan produk hewan dijawab Ya.", "fr_produk_jenis", "fr_produk_kontak")
	rinci("fisik_eskar", "Lokasi eskar diisi bila eskar ditemukan (pilih Ya).", "fisik_eskar_lokasi")
	if strings.TrimSpace(f["anthrax_abx_obat"]) == "" {
		for _, a := range []string{"abx_tgl", "abx_dosis"} {
			k := prefiksAnthrax + a
			if strings.TrimSpace(f[k]) != "" && out[k] == "" {
				out[k] = "Diisi bila antibiotik yang pernah diminum dipilih."
			}
		}
	}
	return out
}

// PeringatanAnthrax memberi peringatan lunak bagian antraks sebelum pemeriksaan diselesaikan (hanya bila bagian
// antraks diisi). Peringatan tidak memblokir dan tidak menyarankan diagnosis.
func (c *Catalog) PeringatanAnthrax(e Encounter) []Peringatan {
	if !AnthraxTerisi(e) {
		return nil
	}
	f := e.Fields
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "anthrax"}) }
	for _, k := range []string{"fr_hewan", "fr_produk", "fr_pupuk", "fr_tanah", "fr_daerah"} {
		if f[prefiksAnthrax+k] == "" {
			add("anthrax-fr", "Antraks: ada pertanyaan faktor risiko yang belum dijawab (Ya atau Tidak).")
			break
		}
	}
	if (f["anthrax_fr_hewan"] == "Ya" && (f["anthrax_fr_hewan_jenis"] == "" || f["anthrax_fr_hewan_kontak"] == "")) ||
		(f["anthrax_fr_produk"] == "Ya" && (f["anthrax_fr_produk_jenis"] == "" || f["anthrax_fr_produk_kontak"] == "")) {
		add("anthrax-fr-rinci", "Antraks: kontak dengan hewan atau produk hewan dijawab Ya, tetapi jenis hewan atau jenis kontak belum dipilih.")
	}
	fisik := false
	for _, x := range c.Anthrax.Isian {
		if x.Bagian == "fisik" && x.Jenis == "pilihan" && f[x.Isian()] != "" {
			fisik = true
		}
	}
	if !fisik {
		add("anthrax-fisik", "Antraks: temuan pemeriksaan fisik belum dicatat (Ya atau Tidak pada tiap temuan).")
	}
	if f["anthrax_fisik_eskar"] == "Ya" && len(e.Multi["anthrax_fisik_eskar_lokasi"]) == 0 {
		add("anthrax-eskar-lokasi", "Antraks: eskar ditemukan, tetapi lokasi eskar belum dipilih.")
	}
	adaDx := false
	for _, d := range e.Dx {
		if d.Kode == "A22.0" {
			adaDx = true
		}
	}
	if !adaDx {
		add("anthrax-dx", "Antraks: diagnosis A22.0 (antraks kulit) belum ada; Postman SATUSEHAT 47 memakai kode ini. Diagnosis ditetapkan dokter; aplikasi tidak menyarankannya.")
	}
	return w
}

// halamanAnthrax adalah data bagian antraks pada layar pemeriksaan.
type halamanAnthrax struct {
	Isian []IsianAnthrax
	F     map[string]string
	Multi map[string][]string
	Err   map[string]string
	Aktif bool
}

// Terpilih menyatakan pilihan p tercentang pada isian ganda k. Dipakai templat.
func (h halamanAnthrax) Terpilih(k, p string) bool { return contains(h.Multi[k], p) }

// halamanAnthraxDari menyusun bagian antraks untuk layar pemeriksaan.
func (c *Catalog) halamanAnthraxDari(e Encounter) *halamanAnthrax {
	return &halamanAnthrax{Isian: c.Anthrax.Isian, F: e.Fields, Multi: e.Multi, Err: c.ValidasiAnthrax(e.Fields, e.Multi), Aktif: AnthraxTerisi(e)}
}
