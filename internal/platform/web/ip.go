package web

import (
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
)

var peringatanProxyKosong sync.Once

// IPKlien mengembalikan alamat klien untuk pembatas percobaan dan pembatas laju.
//
// percayaProxy false: hanya alamat sambungan (RemoteAddr); X-Forwarded-For diabaikan karena klien dapat mengisinya sesuka hati.
//
// percayaProxy true (aplikasi hanya terjangkau lewat reverse proxy tepercaya seperti Caddy, yang menambahkan alamat peer
// yang dilihatnya di ujung KANAN X-Forwarded-For): dipakai entri paling kanan. Entri di kirinya buatan klien dan diabaikan,
// jadi header palsu tidak dapat mengganti kunci pembatas. Bila header kosong atau entri kanannya bukan alamat IP (proxy
// tidak mengisi header, salah konfigurasi), dipakai RemoteAddr dan satu peringatan dicatat di log, sebab semua klien
// lalu berbagi satu jatah (alamat proxy).
//
// Hasil dinormalkan: IPv4 yang dipetakan ke IPv6 dijadikan IPv4, dan IPv6 dikelompokkan per /64 (satu pelanggan lazimnya
// mendapat seluruh /64, jadi berganti alamat di dalamnya tidak menghindari batas).
func IPKlien(r *http.Request, percayaProxy bool) string {
	if percayaProxy {
		// Header bisa tampil sebagai beberapa baris; proxy menambahkan alamat peer di akhir baris terakhir.
		if baris := r.Header.Values("X-Forwarded-For"); len(baris) > 0 {
			bagian := strings.Split(baris[len(baris)-1], ",")
			if ip, err := netip.ParseAddr(strings.TrimSpace(bagian[len(bagian)-1])); err == nil {
				return normalIP(ip)
			}
		}
		peringatanProxyKosong.Do(func() {
			log.Printf("PERINGATAN: APP_TRUST_PROXY aktif tetapi X-Forwarded-For kosong atau tidak valid; semua klien berbagi satu alamat (%q) pada pembatas percobaan. Periksa reverse proxy.", r.RemoteAddr) // #nosec G706 -- nilai dikutip (%q)
		})
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return normalIP(ip)
	}
	return host
}

// normalIP menyeragamkan alamat: buang zona, IPv4-mapped menjadi IPv4, IPv6 menjadi prefiks /64.
func normalIP(ip netip.Addr) string {
	ip = ip.WithZone("").Unmap()
	if ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			return p.Addr().String()
		}
	}
	return ip.String()
}
