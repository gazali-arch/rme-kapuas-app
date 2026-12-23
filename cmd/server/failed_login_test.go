package main

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var barisJejak = regexp.MustCompile(`(?s)<tr>.*?</tr>`)

// barisFailedLogin mengambil baris tabel jejak yang aksinya FAILED_LOGIN (sel Aksi), bukan sembarang kemunculan teks.
// Jejak admin dibatasi 30 entri terbaru, sehingga jumlah baris diperiksa agar asersi negatif tidak lolos karena
// entri terpotong.
func barisFailedLogin(t *testing.T, body string) []string {
	t.Helper()
	semua := barisJejak.FindAllString(body, -1)
	if len(semua) == 0 || len(semua) >= 30 {
		t.Fatalf("jumlah baris jejak = %d; harus 1..29 agar tidak terpaginasi", len(semua))
	}
	var out []string
	for _, b := range semua {
		if strings.Contains(b, `<td class="small">FAILED_LOGIN</td>`) {
			out = append(out, b)
		}
	}
	return out
}

func TestFailedLoginUsernameTakDikenalTidakMuncul(t *testing.T) {
	srv := testServer(t)
	mirip := "KataSandiKetikSalah77"
	code, _, _ := tamu(t, srv).masukCoba(t, mirip, "apa-saja")
	if code != http.StatusUnauthorized {
		t.Fatalf("username tak dikenal: %d, want 401", code)
	}
	code2, _, _ := tamu(t, srv).masukCoba(t, "loket1", "salah")
	if code2 != code {
		t.Errorf("status username dikenal %d beda dari tak dikenal %d", code2, code)
	}
	_, body, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	baris := barisFailedLogin(t, body)
	if len(baris) != 2 {
		t.Fatalf("baris FAILED_LOGIN = %d, want 2:\n%s", len(baris), strings.Join(baris, "\n"))
	}
	var dikenal, takDikenal bool
	for _, b := range baris {
		if strings.Contains(strings.ToLower(b), strings.ToLower(mirip)) {
			t.Errorf("teks yang diketik muncul di baris FAILED_LOGIN: %s", b)
		}
		dikenal = dikenal || strings.Contains(b, `<td class="mono small">loket1</td>`)
		takDikenal = takDikenal || strings.Contains(b, `<td class="mono small">username-tidak-dikenal</td>`)
	}
	if !dikenal || !takDikenal {
		t.Errorf("target loket1=%v username-tidak-dikenal=%v:\n%s", dikenal, takDikenal, strings.Join(baris, "\n"))
	}
}
