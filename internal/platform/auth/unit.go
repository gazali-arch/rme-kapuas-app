package auth

import "net/http"

// CookieUnit menyimpan pilihan Puskesmas. Nilainya hanya dipakai bila akun memang ditugaskan di Puskesmas itu.
const CookieUnit = "rme-unit"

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
