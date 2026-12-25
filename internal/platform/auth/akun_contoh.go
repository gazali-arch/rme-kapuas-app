package auth

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// sandiContohStaging adalah kata sandi akun contoh bila APP_DEMO_PASSWORD tidak diisi di staging (lihat cmd/server).
const sandiContohStaging = "demo"

// hasherTiruan menghasilkan hash tetap tanpa Argon2; hanya untuk membaca daftar nama dari DemoUsers.
type hasherTiruan struct{}

func (hasherTiruan) Hash(string) (string, error)         { return "-", nil }
func (hasherTiruan) Verify(string, string) (bool, error) { return false, nil }

// NamaAkunContoh mengembalikan semua nama pengguna akun contoh dari DemoUsers (satu-satunya daftar), terurut. Akun
// contoh yang nonaktif di data contoh (nonaktif1) ikut diperiksa, karena di database bisa saja diaktifkan kembali.
func NamaAkunContoh() ([]string, error) {
	m, err := DemoUsers(hasherTiruan{}, sandiContohStaging)
	if err != nil {
		return nil, fmt.Errorf("daftar akun contoh: %w", err)
	}
	var out []string
	for _, u := range m.Semua() {
		out = append(out, u.Username)
	}
	sort.Strings(out)
	return out, nil
}

// PencariAkun adalah bagian *kueri.Queries yang dipakai pemeriksaan akun contoh (dapat diganti penyimpan palsu di uji).
type PencariAkun interface {
	CariAkun(ctx context.Context, username string) (kueri.CariAkunRow, error)
	HashPINTTD(ctx context.Context, id string) (string, error)
}

// AkunContohAktif mengembalikan nama akun contoh yang masih AKTIF di database. Sebuah akun dianggap akun contoh bila
// namanya ada di daftar DemoUsers, statusnya aktif, dan kredensialnya masih bawaan contoh: PIN tanda tangan sama
// dengan DemoPIN atau kata sandinya "demo". Pemeriksaan kredensial mencegah akun sungguhan yang kebetulan bernama
// sama (mis. admin1 yang dibuat Tim IT) ikut dituduh sebagai akun contoh.
func AkunContohAktif(ctx context.Context, q PencariAkun, h Hasher) ([]string, error) {
	nama, err := NamaAkunContoh()
	if err != nil {
		return nil, err
	}
	var ketemu []string
	for _, n := range nama {
		a, err := q.CariAkun(ctx, n)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cari akun %s: %w", n, err)
		}
		if a.Status != "active" || !strings.EqualFold(a.Username, n) {
			continue
		}
		bawaan, err := kredensialContoh(ctx, q, h, a)
		if err != nil {
			return nil, err
		}
		if bawaan {
			ketemu = append(ketemu, a.Username)
		}
	}
	return ketemu, nil
}

func kredensialContoh(ctx context.Context, q PencariAkun, h Hasher, a kueri.CariAkunRow) (bool, error) {
	pin, err := q.HashPINTTD(ctx, a.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("baca PIN %s: %w", a.Username, err)
	}
	if err == nil {
		ok, err := h.Verify(DemoPIN, pin)
		if err != nil {
			return false, fmt.Errorf("periksa PIN %s: %w", a.Username, err)
		}
		if ok {
			return true, nil
		}
	}
	ok, err := h.Verify(sandiContohStaging, a.PasswordHash)
	if err != nil {
		return false, fmt.Errorf("periksa sandi %s: %w", a.Username, err)
	}
	return ok, nil
}

// PesanAkunContohDiProduksi membentuk galat start produksi yang menyebut akun dan cara menonaktifkannya.
func PesanAkunContohDiProduksi(nama []string) error {
	var perintah strings.Builder
	for _, n := range nama {
		perintah.WriteString("\n  akun nonaktif -u " + n)
	}
	return fmt.Errorf("database produksi berisi akun contoh aktif (%s) dengan kata sandi atau PIN bawaan repositori; server tidak dijalankan. Nonaktifkan dengan perintah berikut (butuh DATABASE_URL), lalu mulai ulang:%s", strings.Join(nama, ", "), perintah.String())
}

// AkunContohAktifDiDB menjalankan AkunContohAktif terhadap database sungguhan.
func AkunContohAktifDiDB(ctx context.Context, pool *pgxpool.Pool, h Hasher) ([]string, error) {
	return AkunContohAktif(ctx, kueri.New(pool), h)
}
