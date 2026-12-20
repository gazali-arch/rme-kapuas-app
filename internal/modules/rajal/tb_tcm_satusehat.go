package rajal

import (
	"fmt"
	"io/fs"
	"strconv"
)

// Padanan hasil TCM (tes cepat molekuler) ke terminologi SATUSEHAT, dari data/klinis/tb-tcm-satusehat.csv. Sumbernya
// contoh payload resmi pada koleksi Postman "34. Use Case - Tuberkulosis" (request "Observation - TCM - ..."), karena
// Tabel 11 lampiran terminologi TB tidak tersimpan di PDF. Satu hasil TCM dikirim sebagai satu atau dua Observation:
// deteksi MTB (LOINC 88874-3), lalu bila MTB terdeteksi, mutasi rpoB (LOINC 89372-7) dengan interpretasi rifampisin.
// Tiga keadaan tanpa hasil (invalid, error, tidak ada hasil) dikirim sebagai alasan kosong (dataAbsentReason). Layar TB
// memakai satu pilihan "Tidak ada hasil, error, atau invalid" untuk ketiganya, sehingga pilihan itu belum dapat dipetakan
// ke satu kode. Dipakai pada bridging (belum aktif); layar tidak berubah.

// LangkahTCM adalah satu Observation dalam pengiriman satu hasil TCM.
type LangkahTCM struct {
	Skenario, HasilApp                                        string
	Urut                                                      int
	KodePengamatan, PadananPengamatan                         string
	AlasanKosong                                              bool // true: nilai dikirim sebagai dataAbsentReason
	SistemNilai, KodeNilai, PadananNilai                      string
	SistemInterpretasi, KodeInterpretasi, PadananInterpretasi string
}

func loadTCM(fsys fs.FS) ([]LangkahTCM, error) {
	const nama = "tb-tcm-satusehat.csv"
	rows, err := readCSV(fsys, "data/klinis/"+nama)
	if err != nil {
		return nil, err
	}
	out := make([]LangkahTCM, 0, len(rows))
	ada := map[string]bool{}
	hasilApp := map[string]string{} // skenario -> hasil_app (konsisten)
	for _, r := range rows {
		urut, errUrut := strconv.Atoi(r["urut"])
		x := LangkahTCM{Skenario: r["skenario"], HasilApp: r["hasil_app"], Urut: urut, KodePengamatan: r["kode_pengamatan"],
			PadananPengamatan: r["padanan_pengamatan"], AlasanKosong: r["jenis_nilai"] == "alasan_kosong", SistemNilai: r["sistem_nilai"],
			KodeNilai: r["kode_nilai"], PadananNilai: r["padanan_nilai"], SistemInterpretasi: r["sistem_interpretasi"],
			KodeInterpretasi: r["kode_interpretasi"], PadananInterpretasi: r["padanan_interpretasi"]}
		kunci := x.Skenario + "|" + r["urut"]
		if x.Skenario == "" || errUrut != nil || x.KodePengamatan == "" || x.SistemNilai == "" || x.KodeNilai == "" ||
			(r["jenis_nilai"] != "nilai" && r["jenis_nilai"] != "alasan_kosong") || ada[kunci] ||
			(x.SistemInterpretasi == "") != (x.KodeInterpretasi == "") {
			return nil, fmt.Errorf("%s: baris %q tidak valid", nama, x.Skenario)
		}
		if h, ada := hasilApp[x.Skenario]; ada && h != x.HasilApp {
			return nil, fmt.Errorf("%s: skenario %q punya hasil_app berbeda", nama, x.Skenario)
		}
		if x.HasilApp != "" && !contains(OpsiHasilTCM, x.HasilApp) {
			return nil, fmt.Errorf("%s: hasil_app %q tidak ada di pilihan layar TB", nama, x.HasilApp)
		}
		hasilApp[x.Skenario] = x.HasilApp
		ada[kunci] = true
		out = append(out, x)
	}
	return out, nil
}

// TCMSatusehat mengembalikan urutan Observation SATUSEHAT untuk satu hasil TCM di layar TB (isi OpsiHasilTCM).
// ok=false untuk pilihan yang tidak punya padanan satu lawan satu.
func (c *Catalog) TCMSatusehat(hasilApp string) ([]LangkahTCM, bool) {
	var out []LangkahTCM
	for _, x := range c.TBTCM {
		if x.HasilApp != "" && x.HasilApp == hasilApp {
			out = append(out, x)
		}
	}
	return out, len(out) > 0
}
