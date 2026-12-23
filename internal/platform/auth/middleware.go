package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

type ctxKey struct{}

// WithSession menyimpan sesi pada konteks permintaan.
func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

// FromContext mengambil sesi dari konteks.
func FromContext(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(ctxKey{}).(Session)
	return s, ok
}

// PeranAktif mengembalikan kode peran aktif, atau cadangan bila tidak ada sesi (mis. pada uji unit).
func PeranAktif(ctx context.Context, cadangan string) string {
	if s, ok := FromContext(ctx); ok {
		return s.Aktif.Peran
	}
	return cadangan
}

// IsiBase mengisi keterangan pengguna pada web.Base agar layout dapat menampilkannya.
func IsiBase(ctx context.Context, b *web.Base) {
	if s, ok := FromContext(ctx); ok {
		b.Pengguna, b.PeranAktif, b.PeranTersedia = s.Nama, s.Aktif.Peran, s.Peran()
		b.IdleMS = BatasDiam.Milliseconds()
	}
}

// Aturan menetapkan izin untuk satu awalan jalur. Izin kosong berarti cukup sudah masuk.
type Aturan struct {
	Awalan string
	Izin   Izin
}

// Wajib mewajibkan sesi untuk jalur berawalan awalan, dan memeriksa izin peran aktif menurut aturan
// (awalan terpanjang yang cocok). Jalur di luar awalan diteruskan tanpa pemeriksaan.
func (s *Service) Wajib(next http.Handler, awalan string, aturan []Aturan) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, awalan) {
			next.ServeHTTP(w, r)
			return
		}
		var sess Session
		var ok bool
		intip := strings.HasPrefix(r.URL.Path, JalurNotifikasi)
		if c, err := r.Cookie(CookieSesi); err == nil {
			if intip {
				sess, ok = s.Sessions.Intip(c.Value)
			} else {
				sess, ok = s.Sessions.Get(c.Value)
			}
		}
		if !ok {
			if r.Header.Get("X-Autosave") == "1" {
				tulisJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "pesan": "Sesi berakhir. Masuk kembali; isian yang belum tersimpan masih ada di layar."})
				return
			}
			if r.Header.Get("X-Fragment") == "1" {
				http.Error(w, "Sesi berakhir. Muat ulang halaman dan masuk kembali.", http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, MasukRuang(r.URL.Path)+"?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		// TOTP belum dipasang atau kodenya belum dimasukkan: hanya halaman TOTP dan keluar.
		if sess.Tahap != "" && r.URL.Path != JalurTOTP && r.URL.Path != "/rme/keluar" {
			if r.Header.Get("X-Autosave") == "1" || r.Header.Get("X-Fragment") == "1" {
				tulisJSON(w, http.StatusForbidden, map[string]any{"ok": false, "pesan": "Masukkan kode autentikator lebih dulu."})
				return
			}
			http.Redirect(w, r, JalurTOTP, http.StatusSeeOther)
			return
		}
		// Kata sandi sementara: hanya halaman ganti kata sandi yang boleh dibuka (keluar ada di luar /rme/).
		if sess.Tahap == "" && sess.WajibGantiSandi && r.URL.Path != JalurSandi && r.URL.Path != "/rme/keluar" {
			if r.Header.Get("X-Autosave") == "1" || r.Header.Get("X-Fragment") == "1" {
				tulisJSON(w, http.StatusForbidden, map[string]any{"ok": false, "pesan": "Ganti kata sandi sementara lebih dulu."})
				return
			}
			http.Redirect(w, r, JalurSandi, http.StatusSeeOther)
			return
		}
		// Petugas fasilitas kabupaten (mis. Labkesda) bukan petugas Puskesmas: layar RME Puskesmas tidak untuk mereka,
		// walau perannya (lab_analyst) juga dipakai di Puskesmas. Mereka diarahkan ke ruang kerjanya.
		if rumah, ok := FasilitasRuang[sess.Aktif.FacilityID]; ok && strings.HasPrefix(r.URL.Path, "/rme/") && !jalurUmum(r.URL.Path) {
			if r.Header.Get("X-Autosave") == "1" || r.Header.Get("X-Fragment") == "1" || r.Method != http.MethodGet {
				s.audit(sess.Pelaku(sess.Aktif.FacilityID), "DENIED", r.Method+" "+r.URL.Path)
				tulisJSON(w, http.StatusForbidden, map[string]any{"ok": false, "pesan": "Peran aktif tidak berhak melakukan ini."})
				return
			}
			http.Redirect(w, r, rumah, http.StatusSeeOther)
			return
		}
		var butuh Izin
		panjang := -1
		for _, a := range aturan {
			if strings.HasPrefix(r.URL.Path, a.Awalan) && len(a.Awalan) > panjang {
				butuh, panjang = a.Izin, len(a.Awalan)
			}
		}
		if butuh != "" && !Boleh(sess.Aktif.Peran, butuh) {
			s.audit(sess.Pelaku(UnitID(r.WithContext(WithSession(r.Context(), sess)))), "DENIED", r.Method+" "+r.URL.Path)
			if r.Header.Get("X-Autosave") == "1" {
				tulisJSON(w, http.StatusForbidden, map[string]any{"ok": false, "pesan": "Peran aktif tidak berhak melakukan ini."})
				return
			}
			tolak(w, sess)
			return
		}
		// Petugas Dinkes yang belum punya bidang (ditetapkan Tim IT lewat `akun bidang`) tidak punya ruang lingkup:
		// ditolak di semua rute beraturan izin (/dinkes, laporan Puskesmas). Jalur tanpa izin (ganti sandi, TOTP, sesi,
		// notifikasi) dan jalur umum (pengaturan, keluar) tetap terbuka agar akun masih bisa mengganti sandi dan keluar.
		if butuh != "" && TanpaBidang(sess) && !jalurUmum(r.URL.Path) {
			s.audit(sess.Pelaku(UnitID(r.WithContext(WithSession(r.Context(), sess)))), "DENIED", r.Method+" "+r.URL.Path+" (bidang Dinkes belum ditetapkan)")
			if r.Header.Get("X-Autosave") == "1" || r.Header.Get("X-Fragment") == "1" {
				tulisJSON(w, http.StatusForbidden, map[string]any{"ok": false, "pesan": PesanTanpaBidang})
				return
			}
			tolakTanpaBidang(w)
			return
		}
		ctx := WithSession(r.Context(), sess)
		if intip {
			ctx = context.WithValue(ctx, kunciCek{}, func(id string) bool { _, ada := s.Sessions.Intip(id); return ada })
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// JalurNotifikasi adalah awalan lonceng pemberitahuan. Permintaan di bawahnya tidak memperpanjang batas diam sesi.
const JalurNotifikasi = "/rme/notifikasi"

type kunciCek struct{}

// CekSesi mengembalikan pemeriksa sesi tanpa memperpanjang batas diam (hanya pada jalur pemberitahuan), atau nil.
func CekSesi(r *http.Request) func(id string) bool {
	f, _ := r.Context().Value(kunciCek{}).(func(id string) bool)
	return f
}

func tulisJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("tulis json: %v", err)
	}
}

// tolak menulis halaman 403 sederhana. Tanpa gaya inline karena CSP melarangnya.
func tolak(w http.ResponseWriter, sess Session) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, err := w.Write([]byte(`<!DOCTYPE html><html lang="id"><head><meta charset="utf-8"><title>Tidak berhak</title>` +
		`<link rel="stylesheet" href="/static/css/app.css"></head><body class="app"><main class="container"><div class="card empty" role="alert">` +
		`<h1>Peran aktif tidak berhak membuka halaman ini</h1><p class="muted">Peran aktif Anda saat ini: <strong>` + htmlEscape(sess.Aktif.Peran) + `</strong>. ` +
		`Ganti peran lewat menu akun bila Anda punya peran lain.</p><a class="btn btn-primary" href="` + Landing(sess.Aktif.Peran) + `">Ke halaman awal peran ini</a></div></main></body></html>`))
	if err != nil {
		log.Printf("tulis 403: %v", err)
	}
}

// PesanTanpaBidang adalah pesan untuk akun dinkes_bidang yang belum ditetapkan bidangnya.
const PesanTanpaBidang = "Akun Anda belum memiliki ruang lingkup bidang. Hubungi Tim IT Dinkes."

// TanpaBidang menyatakan peran aktif sesi adalah dinkes_bidang tetapi bidangnya masih kosong.
func TanpaBidang(sess Session) bool {
	return sess.Aktif.Peran == "dinkes_bidang" && strings.TrimSpace(sess.Aktif.Bidang) == ""
}

// tolakTanpaBidang menulis halaman 403 untuk akun Dinkes tanpa bidang. Tautan ganti sandi dan keluar tetap tersedia.
func tolakTanpaBidang(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, err := w.Write([]byte(`<!DOCTYPE html><html lang="id"><head><meta charset="utf-8"><title>Bidang belum ditetapkan</title>` +
		`<link rel="stylesheet" href="/static/css/app.css"></head><body class="app"><main class="container"><div class="card empty" role="alert">` +
		`<h1>Akses ditolak</h1><p class="muted">` + PesanTanpaBidang + `</p>` +
		`<a class="btn btn-primary" href="` + JalurSandi + `">Ganti kata sandi</a> <a class="btn btn-outline" href="/rme/keluar">Keluar</a></div></main></body></html>`))
	if err != nil {
		log.Printf("tulis 403 tanpa bidang: %v", err)
	}
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return r.Replace(s)
}

// BatasDiam adalah batas diam sesi petugas (AGENTS 3.7: 30 menit, peringatan di menit ke-28).
const BatasDiam = 30 * time.Minute

// JalurSesi memperpanjang sesi tanpa mengubah apa pun (tombol "Tetap masuk" pada peringatan sesi).
const JalurSesi = "/rme/sesi"

// JalurSandi adalah halaman ganti kata sandi petugas.
const JalurSandi = "/rme/sandi"

// ruangKerja memetakan awalan alamat ruang kerja di luar /rme/ ke portal masuknya.
var ruangKerja = map[string]string{"/dinkes": "/login/dinkes", "/gfk": "/login/gfk", "/labkesda": "/login/labkesda"}

// FasilitasRuang memetakan ID fasilitas kabupaten ke halaman ruang kerjanya. Sesi dengan peran aktif yang bertugas di
// fasilitas ini tidak boleh membuka layar RME Puskesmas (/rme/...) selain jalur akun bersama.
var FasilitasRuang = map[string]string{"labkesda-kapuas": "/labkesda"}

// jalurUmum adalah jalur /rme/ yang dipakai setiap akun: ganti kata sandi, TOTP, sesi, pemberitahuan, ganti peran,
// pengaturan pribadi, dan keluar.
func jalurUmum(path string) bool {
	for _, a := range []string{JalurSandi, JalurTOTP, JalurSesi, JalurNotifikasi, "/rme/peran", "/rme/pengaturan", "/rme/keluar"} {
		if path == a || strings.HasPrefix(path, a+"/") {
			return true
		}
	}
	return false
}

// DiRuangKerja menyatakan apakah jalur berada di bawah awalan salah satu ruang kerja di luar /rme/.
func DiRuangKerja(path string) bool {
	for a := range ruangKerja {
		if path == a || strings.HasPrefix(path, a+"/") {
			return true
		}
	}
	return false
}

// MasukRuang mengembalikan portal masuk untuk jalur: portal ruang kerjanya, atau /login/rme.
func MasukRuang(path string) string {
	for a, l := range ruangKerja {
		if path == a || strings.HasPrefix(path, a+"/") {
			return l
		}
	}
	return "/login/rme"
}

// TujuanAman hanya menerima jalur internal di bawah /rme/ atau ruang kerja lain (/dinkes, /gfk) agar tidak menjadi
// open redirect.
func TujuanAman(ke, cadangan string) string {
	if (strings.HasPrefix(ke, "/rme/") || DiRuangKerja(ke)) && !strings.ContainsAny(ke, "\\\r\n") && !strings.HasPrefix(ke, "//") && !strings.Contains(ke, "..") {
		return ke
	}
	return cadangan
}

// Routes mendaftarkan keluar dan ganti peran.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /keluar", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(CookieSesi); err == nil {
			if sess, ok := s.Sessions.Get(c.Value); ok {
				s.audit(sess.Pelaku(UnitID(r.WithContext(WithSession(r.Context(), sess)))), "LOGOUT", sess.Username)
			}
			s.Keluar(c.Value)
		}
		Hapus(w, r)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	// Middleware Wajib sudah memperbarui waktu aktif sesi; di sini cukup menjawab tanpa isi.
	mux.HandleFunc("POST "+JalurSesi, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /rme/peran", func(w http.ResponseWriter, r *http.Request) {
		sess, ok := FromContext(r.Context())
		if !ok {
			http.Error(w, "Sesi tidak ditemukan", http.StatusUnauthorized)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulir tidak dapat dibaca", http.StatusBadRequest)
			return
		}
		peran := r.PostFormValue("peran")
		if err := s.Sessions.SetPeran(sess.ID, peran); err != nil {
			http.Error(w, "Peran tidak tersedia untuk akun ini", http.StatusForbidden)
			return
		}
		oleh := PelakuDari(r, "")
		oleh.Peran = peran
		s.audit(oleh, "SWITCH_ROLE", sess.Aktif.Peran+" ke "+peran)
		http.Redirect(w, r, Landing(peran), http.StatusSeeOther)
	})
}
