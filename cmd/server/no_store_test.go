package main

import (
	"strings"
	"testing"
)

// TestNoStoreRantaiPenuh: halaman petugas dan login diberi no-store lewat rantai middleware penuh, aset statis tidak.
func TestNoStoreRantaiPenuh(t *testing.T) {
	srv := testServer(t)
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, _, h := dok.get(t, "/rme/poli", nil)
	if got := h.Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("/rme/poli Cache-Control = %q, harus memuat no-store", got)
	}
	_, _, h = tamu(t, srv).get(t, "/login/rme", nil)
	if got := h.Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("/login/rme Cache-Control = %q, harus memuat no-store", got)
	}
	_, _, h = tamu(t, srv).get(t, "/static/js/app.js", nil)
	if got := h.Get("Cache-Control"); strings.Contains(got, "no-store") {
		t.Errorf("/static/js/app.js Cache-Control = %q, aset statis tidak boleh no-store", got)
	}
}
