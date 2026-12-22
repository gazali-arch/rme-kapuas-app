package auth

import (
	"net/http"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// CookieUnit menyimpan pilihan Puskesmas. Nilainya hanya dipakai bila akun memang ditugaskan di Puskesmas itu.
const CookieUnit = "rme-unit"

// PasangUnit menulis cookie pilihan Puskesmas: HttpOnly, SameSite=Strict, dan Secure menurut Aman.
func PasangUnit(w http.ResponseWriter, r *http.Request, unitID string) {
	http.SetCookie(w, &http.Cookie{Name: CookieUnit, Value: unitID, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: Aman(r), MaxAge: 86400 * 30}) // #nosec G124 -- Secure mengikuti Aman
}

// BolehUnit menyatakan apakah akun ditugaskan di Puskesmas id. Penugasan tanpa Puskesmas (akun contoh, peran
// tingkat kabupaten) tidak dibatasi.
func (s Session) BolehUnit(id string) bool {
	for _, p := range s.Penugasan {
		if p.FacilityID == "" || p.FacilityID == id {
			return true
		}
	}
	return false
}

// unitUtama mengembalikan Puskesmas penugasan pertama, atau kosong bila akun tidak dibatasi.
func (s Session) unitUtama() string {
	for _, p := range s.Penugasan {
		if p.FacilityID == "" {
			return ""
		}
	}
	if len(s.Penugasan) > 0 {
		return s.Penugasan[0].FacilityID
	}
	return ""
}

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
