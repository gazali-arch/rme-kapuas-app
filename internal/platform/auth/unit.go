package auth

import (
	"net/http"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// CookieUnit menyimpan pilihan Puskesmas. Nilainya hanya dipakai bila akun memang ditugaskan di Puskesmas itu.
const CookieUnit = "rme-unit"

// awalanIDContoh adalah awalan ID akun yang dibuat DemoUsers (hanya APP_ENV=staging). Akun dari database memakai ID lain.
const awalanIDContoh = "demo-"

// akunContoh menyatakan apakah sesi milik akun contoh staging.
func (s Session) akunContoh() bool { return strings.HasPrefix(s.UserID, awalanIDContoh) }

// BolehUnit menyatakan apakah peran AKTIF boleh bekerja di Puskesmas id (AGENTS 3.6: izin hanya dari peran aktif).
// Penugasan peran lain milik akun yang sama tidak dihitung.
//   - Penugasan aktif ber-Puskesmas: hanya Puskesmas itu.
//   - Penugasan aktif tanpa Puskesmas (lingkup kabupaten): tidak dibatasi untuk peran non-klinis. Peran dengan
//     IzinPeriksa tanpa Puskesmas ditolak, kecuali akun contoh staging yang memang dibuat tanpa Puskesmas.
func (s Session) BolehUnit(id string) bool {
	a := s.Aktif
	if a.FacilityID != "" {
		return a.FacilityID == id
	}
	if Boleh(a.Peran, IzinPeriksa) {
		return s.akunContoh()
	}
	return true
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
