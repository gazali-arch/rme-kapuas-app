package rajal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Tanda tangan elektronik pemeriksa (AGENTS 8B.E.1). Saat pemeriksaan diselesaikan, pemeriksa memasukkan PIN 6
// digit. Pemeriksaan lalu terkunci bersama catatan penanda tangan dan sidik SHA-256 dari isinya. Sidik dihitung ulang
// setiap kali ditampilkan; bila isi berubah setelah ditandatangani, tanda tangan dinyatakan tidak sah.
// Ini tanda tangan elektronik tidak tersertifikasi (PP 71/2019) untuk rekam medis internal; dokumen resmi keluar
// (surat, rujukan) nantinya memakai sertifikat elektronik BSrE.

// Kode Provenance.signature FHIR untuk tanda tangan penulis (ASTM E1762-95).
const (
	SistemTTD = "urn:iso-astm:E1762-95:2013"
	KodeTTD   = "1.2.840.10065.1.12.1.1"
)

// TandaTangan adalah catatan penanda tangan satu pemeriksaan.
type TandaTangan struct {
	UserID   string    `json:"user_id"`
	Nama     string    `json:"nama"`
	Peran    string    `json:"peran"`
	Unit     string    `json:"facility_id"`
	Waktu    time.Time `json:"waktu"`
	Sidik    string    `json:"sha256"`
	Sistem   string    `json:"sistem"`
	Kode     string    `json:"kode"`
	Metode   string    `json:"metode"`
	PasienID string    `json:"patient_id"`
}

// SidikIsi menghitung SHA-256 dari isi klinis pemeriksaan beserta identitas kunjungan, pasien, dan waktu selesai.
// json.Marshal mengurutkan kunci map sehingga hasilnya tetap untuk isi yang sama. Map dan slice kosong disamakan
// dengan nil, karena setelah dimuat dari database (omitempty) keduanya tidak bisa dibedakan.
func SidikIsi(e Encounter, pasienID string) string {
	if len(e.Fields) == 0 {
		e.Fields = nil
	}
	if len(e.Multi) == 0 {
		e.Multi = nil
	}
	if len(e.Dx) == 0 {
		e.Dx = nil
	}
	if len(e.Resep) == 0 {
		e.Resep = nil
	}
	// Tindakan omitempty: sidik pemeriksaan lama (sebelum ada tindakan terstruktur) tidak berubah.
	b, _ := json.Marshal(struct {
		VID, Pasien, Selesai string
		Fields               map[string]string
		Multi                map[string][]string
		Dx                   []Dx
		Resep                []Resep
		Tindakan             []Tindakan `json:",omitempty"`
	}{e.VID, pasienID, e.SelesaiAt.UTC().Format(time.RFC3339Nano), e.Fields, e.Multi, e.Dx, e.Resep, e.Tindakan})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// TTDSah menyatakan apakah tanda tangan ada dan sidik isi masih cocok.
func TTDSah(e Encounter) bool {
	return e.TTD != nil && e.TTD.Sidik == SidikIsi(e, e.TTD.PasienID)
}

// SidikPendek menampilkan 12 karakter awal sidik untuk layar.
func (t TandaTangan) SidikPendek() string {
	if len(t.Sidik) < 12 {
		return t.Sidik
	}
	return t.Sidik[:12]
}

// PemeriksaPIN memeriksa PIN tanda tangan pemilik sesi (dipenuhi *auth.Service).
type PemeriksaPIN interface {
	CekPIN(sess auth.Session, oleh audit.Pelaku, pin string) error
}

// ErrTanpaSesi dikembalikan bila tanda tangan diminta tanpa sesi petugas.
var ErrTanpaSesi = errors.New("sesi petugas tidak ditemukan; masuk ulang")

// tandaTangan memeriksa PIN pemilik sesi dan menyiapkan catatan penanda tangan. Bila pemeriksa PIN tidak dipasang
// (uji unit tanpa layanan akun), pemeriksaan diselesaikan tanpa tanda tangan.
func (h *Handler) tandaTangan(r *http.Request, unitID, pasienID string) (*TandaTangan, error) {
	if h.PIN == nil {
		return nil, nil
	}
	sess, ok := auth.FromContext(r.Context())
	if !ok {
		return nil, ErrTanpaSesi
	}
	if err := h.PIN.CekPIN(sess, h.oleh(r), r.PostFormValue("pin")); err != nil {
		return nil, fmt.Errorf("tanda tangan: %w", err)
	}
	return &TandaTangan{UserID: sess.UserID, Nama: sess.Nama, Peran: sess.Aktif.Peran, Unit: unitID, PasienID: pasienID,
		Sistem: SistemTTD, Kode: KodeTTD, Metode: "PIN"}, nil
}

// pesanTTD mengubah galat tanda tangan menjadi pesan layar.
func pesanTTD(err error) string {
	for _, aman := range []error{auth.ErrPINBelumAda, auth.ErrPINSalah, auth.ErrPINDiblokir, ErrTanpaSesi} {
		if errors.Is(err, aman) {
			return aman.Error() + "."
		}
	}
	return "Tanda tangan belum dapat diperiksa karena gangguan. Coba lagi."
}

// TandaTanganSah dipakai template: tanda tangan ada dan isi tidak berubah sejak ditandatangani.
func (e Encounter) TandaTanganSah() bool { return TTDSah(e) }
