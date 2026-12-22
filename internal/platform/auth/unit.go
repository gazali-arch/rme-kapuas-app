package auth

import (
	"net/http"
	"sync/atomic"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// CookieUnit menyimpan pilihan Puskesmas. Nilainya hanya dipakai bila akun memang ditugaskan di Puskesmas itu.
const CookieUnit = "rme-unit"

// PasangUnit menulis cookie pilihan Puskesmas: HttpOnly, SameSite=Strict, dan Secure menurut Aman.
func PasangUnit(w http.ResponseWriter, r *http.Request, unitID string) {
	http.SetCookie(w, &http.Cookie{Name: CookieUnit, Value: unitID, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: Aman(r), MaxAge: 86400 * 30}) // #nosec G124 -- Secure mengikuti Aman
}

// klinisTanpaUnit mengizinkan peran klinis tanpa Puskesmas (akun contoh staging dibuat tanpa Puskesmas). Diatur sekali
// saat server mulai lewat IzinkanKlinisTanpaUnit; bawaan false (produksi menolak).
var klinisTanpaUnit atomic.Bool

// IzinkanKlinisTanpaUnit diatur true hanya di lingkungan uji (APP_ENV=staging). Akun contoh yang disalin ke database
// memakai ID baru, sehingga penanda harus berasal dari lingkungan, bukan dari ID akun.
func IzinkanKlinisTanpaUnit(boleh bool) { klinisTanpaUnit.Store(boleh) }

// BolehUnit menyatakan apakah peran AKTIF boleh bekerja di Puskesmas id (AGENTS 3.6: izin hanya dari peran aktif).
// Penugasan peran lain milik akun yang sama tidak dihitung.
//   - Hanya penugasan dengan kode peran yang sama dengan peran aktif yang dihitung; satu akun boleh memegang peran yang
//     sama di beberapa Puskesmas (akun contoh di PostgreSQL ditugaskan di semua Puskesmas).
//   - Penugasan aktif tanpa Puskesmas (lingkup kabupaten): tidak dibatasi untuk peran non-klinis. Peran dengan
//     IzinPeriksa tanpa Puskesmas ditolak, kecuali akun contoh staging yang memang dibuat tanpa Puskesmas.
func (s Session) BolehUnit(id string) bool {
	for _, p := range s.Penugasan {
		if p.Peran != s.Aktif.Peran {
			continue // penugasan peran lain milik akun yang sama tidak dihitung (AGENTS 3.6)
		}
		if p.FacilityID == id {
			return true
		}
		if p.FacilityID == "" && (!Boleh(p.Peran, IzinPeriksa) || klinisTanpaUnit.Load()) {
			return true
		}
	}
	return false
}

// unitUtama mengembalikan Puskesmas penugasan aktif, atau kosong bila peran aktif tidak dibatasi.
func (s Session) unitUtama() string { return s.Aktif.FacilityID }

// UnitID mengembalikan ID Puskesmas yang sedang dipakai permintaan ini. Pilihan di cookie diabaikan bila akun tidak
// ditugaskan di sana, sehingga petugas tidak bisa membuka data Puskesmas lain dengan mengubah cookie.
func UnitID(r *http.Request) string {
	pilihan := ""
	if c, err := r.Cookie(CookieUnit); err == nil {
		pilihan = c.Value
	}
	sess, ok := FromContext(r.Context())
	if !ok {
		return pilihan
	}
	if pilihan != "" && sess.BolehUnit(pilihan) {
		return pilihan
	}
	if u := sess.unitUtama(); u != "" {
		return u
	}
	return pilihan
}

// Pelaku membentuk identitas pencatat jejak dari sesi pada Puskesmas tertentu.
func (s Session) Pelaku(facilityID string) audit.Pelaku {
	return audit.Pelaku{UserID: s.UserID, Username: s.Username, Peran: s.Aktif.Peran, FacilityID: facilityID}
}

// PelakuDari mengembalikan pelaku untuk permintaan ini: akun, peran aktif, dan Puskesmas yang sedang dipakai.
// Tanpa sesi (mis. uji unit) hanya berisi peran cadangan.
func PelakuDari(r *http.Request, cadangan string) audit.Pelaku {
	sess, ok := FromContext(r.Context())
	if !ok {
		return audit.Sebagai(cadangan)
	}
	return sess.Pelaku(UnitID(r))
}
