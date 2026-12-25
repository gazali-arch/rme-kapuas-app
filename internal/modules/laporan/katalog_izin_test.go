package laporan

import "testing"

func TestPerluIzinOrang(t *testing.T) {
	for href, want := range map[string]bool{
		"/rme/laporan/formulir-15":              true,
		"/rme/laporan/formulir-15.xlsx":         true,
		"/rme/laporan/formulir-15?bulan=2026-1": true,
		"/rme/laporan/formulir-19":              true,
		"/rme/laporan/formulir-19.xlsx":         true,
		"/rme/laporan/kunjungan-rumah":          true,
		"/rme/laporan/formulir-150":             true, // awalan polos, sama dengan middleware
		"/rme/laporan/formulir-1":               false,
		"/rme/laporan/formulir-11":              false,
		"/rme/laporan/formulir-14":              false,
		"/rme/laporan/pws":                      false,
		"":                                      false,
	} {
		if got := PerluIzinOrang(href); got != want {
			t.Errorf("PerluIzinOrang(%q) = %v, want %v", href, got, want)
		}
	}
}

func TestSesuaiIzinTidakMengubahKatalog(t *testing.T) {
	asal := []Subtema{{Nama: "x", Item: []ItemKatalog{
		{Kode: "a", Status: "tersedia", Rute: "/rme/laporan/formulir-15"},
		{Kode: "b", Status: "tersedia", Rute: "/rme/laporan/formulir-11"},
		{Kode: "c", Status: "rencana", Rute: ""},
	}}}
	if got := sesuaiIzin(asal, true); &got[0] != &asal[0] {
		t.Error("peran berizin harus mendapat daftar asli")
	}
	got := sesuaiIzin(asal, false)
	if !got[0].Item[0].HanyaPuskesmas || got[0].Item[1].HanyaPuskesmas || got[0].Item[2].HanyaPuskesmas {
		t.Errorf("penandaan salah: %+v", got[0].Item)
	}
	if asal[0].Item[0].HanyaPuskesmas {
		t.Error("katalog bersama tidak boleh berubah")
	}
}
