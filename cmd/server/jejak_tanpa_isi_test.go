package main

import (
	"html"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var polaBarisJejakIsi = regexp.MustCompile(`(?s)<tr><td class="mono small">[^<]*</td><td class="mono small">([^<]*)</td><td class="small">([^<]*)</td><td class="small">([^<]*)</td><td class="mono small">([^<]*)</td></tr>`)

type barisJejakUji struct{ akun, peran, aksi, target string }

func uraiJejak(t *testing.T, page string) []barisJejakUji {
	t.Helper()
	var out []barisJejakUji
	for _, m := range polaBarisJejakIsi.FindAllStringSubmatch(page, -1) {
		out = append(out, barisJejakUji{html.UnescapeString(m[1]), html.UnescapeString(m[2]), html.UnescapeString(m[3]), html.UnescapeString(m[4])})
	}
	if len(out) == 0 {
		t.Fatal("tidak ada baris jejak yang terbaca; format tabel berubah?")
	}
	return out
}

// TestJejakTanpaIsiBagiPeranNonKlinis: Admin Puskesmas dan Kapus boleh membuka Jejak aktivitas, tetapi baris untuk
// diagnosis HIV, resep ARV, dan pendaftaran kunjungan hanya memuat aksi dan ID teknis. Tidak ada kode ICD-10, KFA, atau
// No. RM; aksinya sendiri tetap tercatat.
func TestJejakTanpaIsiBagiPeranNonKlinis(t *testing.T) {
	srv := testServer(t)
	vid, _ := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A") // dx J06.9 + B20, resep ARV + paracetamol

	for _, peran := range []string{"admin1", "kapus1"} {
		k := masuk(t, srv, peran)
		k.get(t, "/rme/unit?u=pkm-mantangai", nil)
		code, page, _ := k.get(t, "/rme/admin/jejak", nil)
		if code != http.StatusOK {
			t.Fatalf("%s membuka jejak = %d", peran, code)
		}
		baris := uraiJejak(t, page)

		hitung := map[string]int{}
		for _, b := range baris {
			if b.target == vid || strings.HasPrefix(b.target, vid+" ") {
				hitung[b.aksi]++
			}
			// Aturan umum: tak satu pun baris memuat pola isi, apa pun aksinya.
			for _, pola := range []*regexp.Regexp{
				regexp.MustCompile(`\b[A-Z][0-9]{2}(\.[0-9]{1,2})?\b`), // ICD-10
				regexp.MustCompile(`\b[0-9]{8,}\b`),                    // KFA / NIK
				regexp.MustCompile(`RM-[0-9]+`),                        // No. RM
			} {
				if pola.MatchString(b.aksi) || pola.MatchString(b.target) {
					t.Errorf("%s: baris memuat pola isi %v: aksi=%q target=%q", peran, pola, b.aksi, b.target)
				}
			}
		}
		// Aksi tetap tercatat dan terikat ke ID kunjungan: 2 diagnosis (J06.9 dan B20), 2 resep, 1 kunjungan baru.
		for aksi, want := range map[string]int{"CREATE diagnosis": 2, "CREATE resep": 2, "CREATE kunjungan": 1} {
			if hitung[aksi] != want {
				t.Errorf("%s: baris %q untuk %s = %d, want %d", peran, aksi, vid, hitung[aksi], want)
			}
		}
		for _, b := range baris {
			if b.aksi == "CREATE kunjungan" && strings.HasPrefix(b.target, vid+" ") {
				if !regexp.MustCompile(`^V-\d+ U-\d+$`).MatchString(b.target) {
					t.Errorf("%s: target CREATE kunjungan = %q, want %q", peran, b.target, vid+" U-nnn")
				}
			}
		}
		for _, dilarang := range []string{"B20", kfaARVUji, "92001267", "RM-1"} {
			if strings.Contains(page, dilarang) {
				t.Errorf("%s: halaman jejak memuat %q", peran, dilarang)
			}
		}
	}
}
