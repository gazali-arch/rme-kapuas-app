package main

import (
	"net/http"
	"net/url"
	"testing"
)

// TestGFKSBBKKoreksiAksesNonGFK memastikan peran non-GFK ditolak 403 pada POST /gfk/sbbk/koreksi.
func TestGFKSBBKKoreksiAksesNonGFK(t *testing.T) {
	srv := testServer(t)
	for _, user := range []string{"apoteker1", "pustu1", "admin1", "dinkes1", "admindinkes1", "dokter1", "kapus1"} {
		k := masuk(t, srv, user)
		if code, _ := k.post(t, "/gfk/sbbk/koreksi", url.Values{"nomor": {"SBBK/GFK/2026/0001"}, "alasan": {"uji tolak akses"}}, nil); code != http.StatusForbidden {
			t.Errorf("%s POST /gfk/sbbk/koreksi = %d, want 403", user, code)
		}
	}
}
