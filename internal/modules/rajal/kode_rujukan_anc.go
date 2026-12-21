package rajal

import (
	"fmt"
	"io/fs"
	"strings"
)

// Kode SATUSEHAT untuk rujukan pasien (Lampiran Terminologi Rujukan, Tabel 1–4) dan pemetaan perubahan kode modul ANC
// (Lampiran Terminologi ANC, Tabel 3, versi 1.0 ke 1.1), dari data/klinis/rujukan-kode-satusehat.csv dan
// data/klinis/anc-pemetaan-kode-v11.csv. Dipakai pada bridging (belum aktif); layar tidak berubah.

// KodeRujukan adalah satu kode pada lampiran rujukan. KunciApp (boleh kosong) menghubungkan kode ke pilihan di aplikasi
// dengan bentuk "<isian>=<pilihan>"; daftar dipisah ";". Saat ini hanya transportasi rujukan pada catatan persalinan.
type KodeRujukan struct {
	Kelompok, Sistem, Kode, Padanan, Keterangan string
	KunciApp                                    []string
	Tabel                                       int
}

// KodeANC adalah satu baris pemetaan kode ANC. Versi 1.0 memakai kode Kemenkes (OC dan OV); versi 1.1 memakai SNOMED CT.
// Kode versi 1.0 disimpan apa adanya (termasuk salah ketik di lampiran) hanya untuk membaca data lama; kirim kode versi 1.1.
type KodeANC struct {
	Variabel, Nilai, Elemen               string
	Sistem10, Kode10, Padanan10           string
	Sistem11, Kode11, Padanan11, KunciApp string
}

var kelompokRujukan = map[string]bool{"jenis_permintaan_rujukan": true, "transportasi_rujukan": true, "kategori_rencana_rujukan": true, "kelompok_layanan": true, "prioritas_rujukan": true}

func loadKodeRujukan(fsys fs.FS) ([]KodeRujukan, error) {
	const nama = "rujukan-kode-satusehat.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]KodeRujukan, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		x := KodeRujukan{Kelompok: r["kelompok"], Sistem: r["sistem_satusehat"], Kode: r["kode_satusehat"], Padanan: r["padanan_satusehat"], Keterangan: r["keterangan"]}
		if _, err := fmt.Sscanf(r["tabel_lampiran"], "%d", &x.Tabel); err != nil {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Kode)
		}
		if r["kunci_app"] != "" {
			x.KunciApp = strings.Split(r["kunci_app"], ";")
		}
		kunci := x.Kelompok + "|" + x.Kode
		if !kelompokRujukan[x.Kelompok] || x.Sistem == "" || x.Kode == "" || x.Padanan == "" || ada[kunci] {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Kode)
		}
		for _, k := range x.KunciApp {
			if !strings.Contains(k, "=") {
				return nil, fmt.Errorf("%s: kunci_app %q harus berbentuk isian=pilihan", nama, k)
			}
		}
		ada[kunci] = true
		out = append(out, x)
	}
	return out, nil
}

func loadKodeANC(fsys fs.FS) ([]KodeANC, error) {
	const nama = "anc-pemetaan-kode-v11.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]KodeANC, 0, len(rows))
	ada := map[string]bool{}
	for _, r := range rows {
		x := KodeANC{Variabel: r["variabel"], Nilai: r["nilai"], Elemen: r["elemen_fhir"], Sistem10: r["sistem_v10"], Kode10: r["kode_v10"],
			Padanan10: r["padanan_v10"], Sistem11: r["sistem_v11"], Kode11: r["kode_v11"], Padanan11: r["padanan_v11"], KunciApp: r["kunci_app"]}
		kunci := x.Variabel + "|" + x.Nilai
		if x.Variabel == "" || x.Nilai == "" || x.Elemen == "" || x.Sistem10 == "" || x.Kode10 == "" || x.Sistem11 == "" || x.Kode11 == "" ||
			x.Padanan11 == "" || ada[kunci] {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Variabel)
		}
		ada[kunci] = true
		out = append(out, x)
	}
	return out, nil
}

// KodeRujukanKelompok mengembalikan semua kode satu kelompok lampiran rujukan.
func (c *Catalog) KodeRujukanKelompok(kelompok string) []KodeRujukan {
	var out []KodeRujukan
	for _, x := range c.RujukanKode {
		if x.Kelompok == kelompok {
			out = append(out, x)
		}
	}
	return out
}

// KodeTransportRujukan mengembalikan kode SATUSEHAT untuk satu pilihan transportasi rujukan di aplikasi (isian
// "ambulans" pada catatan persalinan). ok=false bila pilihan itu tidak punya padanan satu lawan satu.
func (c *Catalog) KodeTransportRujukan(pilihan string) (KodeRujukan, bool) {
	kunci := "catatan-persalinan.ambulans=" + pilihan
	for _, x := range c.RujukanKode {
		if x.Kelompok == "transportasi_rujukan" && contains(x.KunciApp, kunci) {
			return x, true
		}
	}
	return KodeRujukan{}, false
}

// PadananANC mencari pemetaan kode ANC menurut nama variabel dan nilai pada lampiran (misalnya "Presentasi", "Letak Lintang").
func (c *Catalog) PadananANC(variabel, nilai string) (KodeANC, bool) {
	for _, x := range c.ANCKode {
		if x.Variabel == variabel && x.Nilai == nilai {
			return x, true
		}
	}
	return KodeANC{}, false
}

// KodePresentasiANC mengembalikan kode versi 1.1 untuk satu pilihan presentasi janin di aplikasi (PresentasiJanin).
// "Belum teraba" tidak ada di lampiran: ok=false.
func (c *Catalog) KodePresentasiANC(pilihan string) (KodeANC, bool) {
	for _, x := range c.ANCKode {
		if x.KunciApp == "anc_presentasi="+pilihan {
			return x, true
		}
	}
	return KodeANC{}, false
}

// OpsiANCKode mengembalikan pilihan satu isian ANC yang pilihannya berasal dari pemetaan kode ANC (kolom kunci_app
// berbentuk "<isian>=<pilihan>"), menurut urutan lampiran. Dipakai untuk kepala terhadap PAP dan letak janin.
func (c *Catalog) OpsiANCKode(isian string) []string {
	var out []string
	for _, x := range c.ANCKode {
		if v, ok := strings.CutPrefix(x.KunciApp, isian+"="); ok {
			out = append(out, v)
		}
	}
	return out
}

// KodeANCDariPilihan mengembalikan pemetaan kode ANC untuk satu pilihan isian ANC (misalnya "anc_pap", "Masuk panggul").
func (c *Catalog) KodeANCDariPilihan(isian, pilihan string) (KodeANC, bool) {
	for _, x := range c.ANCKode {
		if x.KunciApp == isian+"="+pilihan {
			return x, true
		}
	}
	return KodeANC{}, false
}

// validasiANCKode memeriksa isian ANC yang pilihannya berasal dari pemetaan kode (kepala terhadap PAP, letak janin).
func (c *Catalog) validasiANCKode(f map[string]string) map[string]string {
	out := map[string]string{}
	label := map[string]string{"anc_pap": "Kepala terhadap PAP", "anc_letak_janin": "Letak janin (USG)"}
	for _, k := range []string{"anc_pap", "anc_letak_janin"} {
		if v := strings.TrimSpace(f[k]); v != "" && !contains(c.OpsiANCKode(k), v) {
			out[k] = label[k] + ": pilih salah satu dari daftar."
		}
	}
	if strings.TrimSpace(f["anc_letak_janin"]) != "" && f["anc_usg"] == "Tidak" && out["anc_letak_janin"] == "" {
		out["anc_letak_janin"] = "Letak janin diisi, tetapi tindakan USG kehamilan dipilih \"Tidak\"."
	}
	return out
}
