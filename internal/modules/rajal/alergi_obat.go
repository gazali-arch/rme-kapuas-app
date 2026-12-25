package rajal

import (
	"strings"
	"unicode"
)

// Peringatan alergi obat saat meresepkan (lunak, tidak memblokir; AGENTS 9 human-in-the-loop).
//
// Pencocokan hanya sederhana: kata pada teks alergi (minimal 4 huruf, tidak peka huruf besar) yang menjadi bagian dari
// nama obat resep. Aplikasi tidak memuat daftar kelas atau silang alergi obat (mis. golongan penisilin) karena tidak
// ada sumber resmi di repo referensi; penilaian silang alergi tetap di tangan dokter dan apoteker.

const minKataAlergi = 4

// kataUmumAlergi adalah kata pada isian alergi yang bukan nama zat dan tidak boleh dicocokkan.
var kataUmumAlergi = map[string]bool{"obat": true, "alergi": true, "alergi.": true, "tablet": true, "kapsul": true, "sirup": true,
	"injeksi": true, "salep": true, "tidak": true, "ada": true, "dengan": true, "dari": true, "yang": true, "pada": true,
	"gatal": true, "ruam": true, "sesak": true, "bengkak": true, "setelah": true, "minum": true, "riwayat": true, "pernah": true}

// AlergiObatTercatat mengembalikan teks alergi obat dari isian pemeriksaan (anamnesis umum dan anamnesis gigi), atau
// "" bila tidak ada. Bila jenis alergi "Obat" tetapi zatnya belum diisi, hasilnya teks netral ketKosongAlergi.
func AlergiObatTercatat(f map[string]string) string {
	var bagian []string
	if strings.TrimSpace(f["alergi_jenis"]) == "Obat" {
		if k := strings.TrimSpace(f["alergi_ket"]); k != "" {
			bagian = append(bagian, k)
		} else {
			bagian = append(bagian, ketKosongAlergi)
		}
	}
	if g := strings.TrimSpace(f["gigi_alergi_obat"]); g != "" && !alergiTiada(g) {
		bagian = append(bagian, g)
	}
	return strings.Join(bagian, "; ")
}

const ketKosongAlergi = "zat belum dirinci"

func alergiTiada(s string) bool {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(s), ".")) {
	case "tidak ada", "tidak", "tdk ada", "tidak ada alergi", "-", "nihil", "tidak diketahui":
		return true
	}
	return false
}

// kataAlergi memecah teks alergi menjadi kata kunci huruf kecil (minimal minKataAlergi huruf, tanpa kata umum).
func kataAlergi(teks string) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range strings.FieldsFunc(strings.ToLower(teks), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(k)) < minKataAlergi || kataUmumAlergi[k] || seen[k] || k == ketKosongAlergi {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// KataAlergiCocok mengembalikan kata pada teks alergi yang muncul di nama obat (zat aktif ada pada nama KFA).
func KataAlergiCocok(teksAlergi, namaObat string) []string {
	if strings.TrimSpace(teksAlergi) == "" {
		return nil
	}
	n := strings.ToLower(namaObat)
	var out []string
	for _, k := range kataAlergi(teksAlergi) {
		if strings.Contains(n, k) {
			out = append(out, k)
		}
	}
	return out
}

// PeringatanAlergiObat memberi peringatan lunak bila ada catatan alergi obat dan resep tidak kosong. Setiap obat yang
// namanya memuat kata alergi mendapat peringatan tersendiri. Kode peringatan tidak memuat teks alergi, sehingga yang
// tersimpan di audit (daftar peringatan yang diabaikan) hanya kode.
func PeringatanAlergiObat(resep []Resep, alergi string) []Peringatan {
	if alergi == "" || len(resep) == 0 {
		return nil
	}
	w := []Peringatan{{"alergi-obat", "Pasien punya catatan alergi obat: " + alergi + ". Periksa kembali.", "resep"}}
	for _, r := range resep {
		if k := KataAlergiCocok(alergi, r.Nama); len(k) > 0 {
			w = append(w, Peringatan{"alergi-cocok-" + r.Kfa, "PERINGATAN: " + r.Nama + " cocok dengan catatan alergi pasien (" + strings.Join(k, ", ") + "). Periksa kembali sebelum diberikan.", "resep"})
		}
	}
	return w
}

// AlergiObatPasien mengembalikan catatan alergi obat untuk kunjungan vid: dari pemeriksaan ini, dan bila kosong dari
// kunjungan sebelumnya pasien yang terbaru dan memuatnya. Kunjungan yang memuat data HIV tidak dipakai sebagai sumber
// riwayat agar isinya tidak merembes ke kunjungan lain.
func (s *Store) AlergiObatPasien(vid string, e Encounter) string {
	if a := AlergiObatTercatat(e.Fields); a != "" {
		return a
	}
	b, ok := s.Lk.KunjunganByID(vid)
	if !ok {
		return ""
	}
	for _, r := range s.Lk.RiwayatPasien(b.P.ID) { // terbaru lebih dulu
		if r.K.ID == vid {
			continue
		}
		x := s.Get(r.K.ID)
		if KunjunganHIV(x) {
			continue
		}
		if a := AlergiObatTercatat(x.Fields); a != "" {
			return a
		}
	}
	return ""
}
