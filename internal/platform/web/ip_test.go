package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func permintaan(remote, xff string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	return r
}

func TestIPKlien(t *testing.T) {
	tests := []struct {
		nama    string
		remote  string
		xff     string
		percaya bool
		want    string
	}{
		{"tanpa proxy: RemoteAddr", "203.0.113.7:51000", "", false, "203.0.113.7"},
		{"tanpa proxy: XFF palsu diabaikan", "203.0.113.7:51000", "198.51.100.1", false, "203.0.113.7"},
		{"proxy tepercaya: entri paling kanan", "172.18.0.3:40000", "203.0.113.9", true, "203.0.113.9"},
		{"proxy tepercaya: entri kiri buatan klien diabaikan", "172.18.0.3:40000", "1.2.3.4, 5.6.7.8, 203.0.113.9", true, "203.0.113.9"},
		{"proxy tepercaya: spasi di sekitar entri", "172.18.0.3:40000", "1.2.3.4 ,   203.0.113.9  ", true, "203.0.113.9"},
		{"proxy tepercaya: entri kanan bukan IP memakai RemoteAddr", "172.18.0.3:40000", "203.0.113.9, bukan-ip", true, "172.18.0.3"},
		{"proxy tepercaya: tanpa header memakai RemoteAddr", "172.18.0.3:40000", "", true, "172.18.0.3"},
		{"IPv4 dipetakan ke IPv6 dinormalkan", "[::ffff:203.0.113.7]:51000", "", false, "203.0.113.7"},
		{"IPv6 dikelompokkan per /64", "[2001:db8:abcd:12:1111:2222:3333:4444]:51000", "", false, "2001:db8:abcd:12::"},
		{"IPv6 lain di /64 yang sama sama kuncinya", "[2001:db8:abcd:12:ffff:eeee:dddd:cccc]:51000", "", false, "2001:db8:abcd:12::"},
		{"IPv6 beda /64 beda kunci", "[2001:db8:abcd:13::1]:51000", "", false, "2001:db8:abcd:13::"},
		{"IPv6 lewat proxy", "172.18.0.3:40000", "2001:db8:abcd:12:1::9", true, "2001:db8:abcd:12::"},
		{"RemoteAddr tanpa port", "203.0.113.7", "", false, "203.0.113.7"},
	}
	for _, tc := range tests {
		t.Run(tc.nama, func(t *testing.T) {
			if got := IPKlien(permintaan(tc.remote, tc.xff), tc.percaya); got != tc.want {
				t.Errorf("IPKlien = %q, want %q", got, tc.want)
			}
		})
	}
}

// X-Forwarded-For yang tampil sebagai beberapa baris header: yang dipakai entri terakhir pada baris terakhir (yang
// ditambahkan proxy); baris awal buatan klien diabaikan.
func TestIPKlienBeberapaBarisHeader(t *testing.T) {
	r := permintaan("172.18.0.3:40000", "")
	r.Header.Add("X-Forwarded-For", "198.51.100.77")
	r.Header.Add("X-Forwarded-For", "10.0.0.1, 203.0.113.9")
	if got := IPKlien(r, true); got != "203.0.113.9" {
		t.Errorf("IPKlien = %q, want 203.0.113.9 (entri terakhir baris terakhir)", got)
	}
}

// Dua klien berbeda di belakang proxy yang sama tidak berbagi kunci, dan satu klien tidak dapat meminjam alamat klien lain
// dengan menulis header.
func TestIPKlienKlienBerbedaKunciBerbeda(t *testing.T) {
	a := IPKlien(permintaan("172.18.0.3:1", "203.0.113.1"), true)
	b := IPKlien(permintaan("172.18.0.3:2", "203.0.113.2"), true)
	if a == b {
		t.Fatalf("klien berbeda mendapat kunci sama %q", a)
	}
	palsu := IPKlien(permintaan("172.18.0.3:3", "203.0.113.1, 203.0.113.2"), true)
	if palsu != b {
		t.Errorf("klien yang menulis header palsu mendapat %q, want alamat yang dilihat proxy %q", palsu, b)
	}
}
