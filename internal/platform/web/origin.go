package web

import "net/http"

// pesanLintasOrigin tampil bila permintaan pengubah data ditolak oleh TolakLintasOrigin.
const pesanLintasOrigin = "Permintaan ditolak: asal permintaan (Origin/Sec-Fetch-Site) tidak sama dengan alamat aplikasi ini. " +
	"Buka aplikasi langsung dari alamat resminya, lalu ulangi."

// TolakLintasOrigin menolak (403) permintaan non-GET/HEAD/OPTIONS yang berasal dari origin lain. Pemeriksaan
// memakai http.CrossOriginProtection: Sec-Fetch-Site selain same-origin/none ditolak, dan bila header itu tidak
// ada, host pada Origin harus sama dengan Host permintaan. Permintaan tanpa kedua header (curl, klien non-browser)
// diteruskan. Ini lapis tambahan di atas cookie SameSite=Strict; tidak ada origin tepercaya atau pengecualian rute.
func TolakLintasOrigin(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(pesanLintasOrigin + "\n"))
	}))
	return cop.Handler(next)
}
