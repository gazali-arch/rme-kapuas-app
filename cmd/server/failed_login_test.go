package main

import (
	"net/http"
	"strings"
	"testing"
)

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
	ka := masuk(t, srv, "admin1")
	_, body, _ := ka.get(t, "/rme/admin/jejak", nil)
	if strings.Contains(body, mirip) {
		t.Error("teks username yang diketik tidak boleh tampil di jejak")
	}
	for _, want := range []string{"FAILED_LOGIN", "username-tidak-dikenal", "loket1"} {
		if !strings.Contains(body, want) {
			t.Errorf("jejak tanpa %q", want)
		}
	}
}
