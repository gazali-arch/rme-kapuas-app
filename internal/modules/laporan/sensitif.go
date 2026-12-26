package laporan

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Penyamaran data sensitif (HIV, TB, jiwa berat) pada laporan per orang. Keputusan pemilik: peran non-klinis (Kapus,
// Admin, Dinkes) hanya melihat 2-3 karakter awal NIK, nama, dan alamat. Peran pemeriksa (izin periksa) tetap lengkap.
// Lihat docs/catatan-penyamaran-sensitif.md.

// teksDiagnosisSensitif menggantikan diagnosis pada baris sensitif di tampilan yang disamarkan.
const teksDiagnosisSensitif = "Diagnosis sensitif"

// DxHIV menyatakan ada diagnosis HIV. PERLU KONFIRMASI PEMILIK: repo belum punya daftar kode HIV, sehingga dipakai
// kategori ICD-10 B20 sampai B24 dan Z21.
func DxHIV(dx []rajal.Dx) bool {
	for _, d := range dx {
		switch rajal.KategoriICD(d.Kode) {
		case "B20", "B21", "B22", "B23", "B24", "Z21":
			return true
		}
	}
	return false
}

// berkasJiwaBerat adalah daftar kode ODGJ berat yang bersumber dari regulasi (kolom status "sumber").
const berkasJiwaBerat = "data/klinis/jiwa-berat-kode.csv"

// statusKodeJiwaBeratSumber menandai baris yang kodenya tertulis di sumber. Baris berstatus lain tidak aktif.
const statusKodeJiwaBeratSumber = "sumber"

// kodeJiwaBeratCadangan dipakai bila berkas tertanam gagal dibaca, agar penyamaran tidak terbuka diam-diam.
var kodeJiwaBeratCadangan = []string{"F20", "F21", "F22", "F23", "F24", "F25", "F28", "F29", "F31", "F30.2", "F32.3", "F33.3"}

var (
	jiwaBeratSekali sync.Once
	jiwaBeratKode   []string
)

// MuatKodeJiwaBerat membaca kode aktif (status "sumber") dari data/klinis/jiwa-berat-kode.csv. Baris berstatus
// lain dilewati. Berkas kosong atau tanpa kode aktif dianggap galat.
func MuatKodeJiwaBerat(fsys fs.FS) ([]string, error) {
	f, err := fsys.Open(berkasJiwaBerat)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", berkasJiwaBerat, err)
	}
	defer func() { _ = f.Close() }()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	var kode []string
	for i := 0; ; i++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("baca %s: %w", berkasJiwaBerat, err)
		}
		if i == 0 {
			continue // judul kolom
		}
		if len(rec) < 5 {
			return nil, fmt.Errorf("%s: baris %d kurang kolom", berkasJiwaBerat, i+1)
		}
		if strings.TrimSpace(rec[4]) != statusKodeJiwaBeratSumber {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(rec[1]))
		if k == "" {
			return nil, fmt.Errorf("%s: baris %d tanpa kode", berkasJiwaBerat, i+1)
		}
		kode = append(kode, k)
	}
	if len(kode) == 0 {
		return nil, fmt.Errorf("%s: tidak ada kode aktif", berkasJiwaBerat)
	}
	return kode, nil
}

func kodeJiwaBerat() []string {
	jiwaBeratSekali.Do(func() {
		k, err := MuatKodeJiwaBerat(rmekapuas.Assets)
		if err != nil {
			// Daftar kode gagal dimuat: pakai cadangan (F20 sampai F25, F28, F29, F31, F30.2, F32.3, F33.3) agar penyamaran tidak terbuka diam-diam, dan beri tanda di log.
			log.Printf("laporan: daftar kode jiwa berat gagal dimuat, memakai cadangan: %v", err)
			k = kodeJiwaBeratCadangan
		}
		jiwaBeratKode = k
	})
	return jiwaBeratKode
}

// cocokAwalanKode menyatakan kode diagnosis sama dengan awalan, atau turunannya dengan titik (F20 mencakup F20.0).
// Kode tanpa titik yang lebih panjang (F200) tidak cocok, sama seperti DxHIV yang memakai rajal.KategoriICD.
func cocokAwalanKode(kode, awalan string) bool {
	kode = strings.ToUpper(strings.TrimSpace(kode))
	return kode == awalan || strings.HasPrefix(kode, awalan+".")
}

// DxJiwaBerat menyatakan ada diagnosis jiwa berat (ODGJ berat) menurut data/klinis/jiwa-berat-kode.csv: kelompok
// psikotik F20-F29 menurut PMK 31/2019 Formulir 11 no. 7 (skizofrenia F20, skizotipal F21, waham menetap F22,
// psikotik akut dan sementara F23, waham terinduksi F24, skizoafektif F25, psikotik non-organik lainnya F28 dan YTT F29).
// Kode induk mencakup turunannya (F20 mencakup F20.x). PERLU KONFIRMASI dokter pemilik: F31 (bipolar) dan depresi
// berat dengan gejala psikotik tidak tercakup; lihat docs/catatan-penyamaran-jiwa-berat.md.
func DxJiwaBerat(dx []rajal.Dx) bool {
	daftar := kodeJiwaBerat()
	for _, d := range dx {
		for _, a := range daftar {
			if cocokAwalanKode(d.Kode, a) {
				return true
			}
		}
	}
	return false
}

// DxSensitif menyatakan diagnosis TB (rajal.DxTB), HIV, atau jiwa berat (DxJiwaBerat).
func DxSensitif(dx []rajal.Dx) bool { return rajal.DxTB(dx) || DxHIV(dx) || DxJiwaBerat(dx) }

// samarkanSensitif menyatakan peran aktif harus melihat baris sensitif secara tersamar: semua peran tanpa izin
// periksa. Tanpa sesi (uji unit) dianggap non-klinis.
func samarkanSensitif(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	return !ok || !auth.Boleh(sess.Aktif.Peran, auth.IzinPeriksa)
}

// kunjunganSensitif menyatakan kunjungan ini sensitif: diagnosis TB/HIV/jiwa berat atau berobat di poli sensitif.
func (h *Handler) kunjunganSensitif(b loket.Baris) bool {
	return b.Poli.Sensitif || DxSensitif(h.rj.Get(b.K.ID).Dx)
}

// riwayatSensitif menyatakan pasien pernah punya kunjungan sensitif di Puskesmas mana pun (kunjungan batal tidak
// dihitung). cache dipakai bersama agar riwayat tiap pasien hanya ditelusuri sekali; penelusuran berhenti pada
// riwayat sensitif pertama. Hanya boolean yang dikembalikan, tidak ada isi kunjungan unit lain.
func (h *Handler) riwayatSensitif(pasienID string, cache map[string]bool) bool {
	if pasienID == "" {
		return false
	}
	if v, ok := cache[pasienID]; ok {
		return v
	}
	sens := false
	for _, x := range h.rj.Lk.RiwayatPasien(pasienID) {
		if h.kunjunganSensitif(x.Baris) {
			sens = true
			break
		}
	}
	cache[pasienID] = sens
	return sens
}

// pasienSensitif mengumpulkan ID pasien yang pernah punya kunjungan sensitif pada unit lingkup sebelum batas waktu.
func (h *Handler) pasienSensitif(l Lingkup, sampai time.Time) map[string]bool {
	out := map[string]bool{}
	for _, u := range l.Units {
		for _, b := range h.rj.Lk.KunjunganPeriode(u, time.Time{}, sampai) {
			if !out[b.K.PasienID] && h.kunjunganSensitif(b) {
				out[b.K.PasienID] = true
			}
		}
	}
	return out
}
