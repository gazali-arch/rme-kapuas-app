// Command akun dipakai Tim IT Dinkes untuk mengelola akun petugas di database (sebelum ada layar pengelolaan akun).
//
//	akun tambah   -u <nama.pengguna> -nama "<Nama Lengkap>" -peran <kode> -puskesmas <id>   (-puskesmas wajib kecuali gfk, dinkes_bidang, superadmin_it)
//	akun peran    -u <nama.pengguna> -peran <kode> -puskesmas <id>   (aturan -puskesmas sama)
//	akun nonaktif -u <nama.pengguna>
//	akun sandi    -u <nama.pengguna>
//	akun reset-totp -u <nama.pengguna>   (HP hilang: cabut aplikasi autentikator; sekaligus menerbitkan kode pasang)
//	akun totp-kode -u <nama.pengguna>    (terbitkan kode pasang TOTP 8 digit, sekali pakai, berlaku 24 jam; kode lama dicabut)
//	akun bidang   -u <nama.pengguna> -bidang <kepegawaian|perencanaan|logistik|admin>   (ruang lingkup petugas Dinkes; kosong = cabut)
//	akun daftar-peran
//
// Kata sandi sementara dan kode pasang TOTP dibuat acak dan ditampilkan sekali; serahkan langsung kepada petugas, kode
// pasang lewat kanal terpisah dari kata sandi (tatap muka atau telepon). Kode tidak pernah masuk log atau jejak audit.
// Butuh DATABASE_URL; perintah yang menerbitkan kode pasang juga butuh APP_TOTP_KEY (kunci yang sama dengan server).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

func main() {
	if err := jalan(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "galat:", err)
		os.Exit(1)
	}
}

// perluKodeSetelahPeran benar bila peran yang baru ditambahkan wajib TOTP dan akun belum punya TOTP aktif, sehingga
// akun memerlukan kode pasang agar tidak terkunci.
func perluKodeSetelahPeran(peran string, punyaTOTP bool) bool {
	return auth.PeranWajibTOTP[peran] && !punyaTOTP
}

func jalan(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("perintah: tambah, peran, nonaktif, sandi, reset-totp, totp-kode, daftar-peran")
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	user := fs.String("u", "", "nama pengguna")
	nama := fs.String("nama", "", "nama lengkap")
	peran := fs.String("peran", "", "kode peran, mis. dokter, perawat, bidan, loket_kasir, admin_puskesmas, kapus")
	pkm := fs.String("puskesmas", "", "ID Puskesmas, mis. pkm-mantangai")
	bidang := fs.String("bidang", "", "ruang lingkup bidang petugas Dinkes: kepegawaian, perencanaan, logistik, atau admin")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("argumen: %w", err)
	}
	if args[0] == "tambah" || args[0] == "peran" {
		if err := auth.ValidasiPenugasan(*peran, *pkm); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL kosong")
	}
	// Kunci TOTP diperiksa sebelum ada perubahan di database, supaya akun tidak terlanjur dibuat atau direset tanpa kode pasang.
	var kunci *auth.Kunci
	if args[0] == "totp-kode" || args[0] == "reset-totp" || ((args[0] == "tambah" || args[0] == "peran") && auth.PeranWajibTOTP[*peran]) {
		var err error
		if kunci, err = auth.KunciDariBase64(os.Getenv("APP_TOTP_KEY")); err != nil {
			return fmt.Errorf("%s: APP_TOTP_KEY wajib diisi dengan kunci yang sama dengan server untuk menerbitkan kode pasang: %w", args[0], err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, url)
	if err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	defer pool.Close()
	// APP_MIGRASI=mati (env kontainer app): rme_app tidak punya hak DDL dan tidak boleh menulis goose_db_version;
	// migrasi dijalankan layanan `migrasi` (rme_pemilik).
	if os.Getenv("APP_MIGRASI") != "mati" {
		if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
			return fmt.Errorf("migrasi: %w", err)
		}
	}
	catat := func(aksi string) {
		if err := (&audit.Postgres{Pool: pool}).Catat(ctx, audit.Entri{Peran: "superadmin_it", Aksi: aksi, Target: *user}); err != nil {
			fmt.Fprintln(os.Stderr, "peringatan: jejak tidak tercatat:", err)
		}
	}
	h := auth.Argon2id{}
	// terbitkanKode mencetak kode pasang sekali ke terminal. Jejak audit hanya mencatat penerbitan, tanpa kode.
	terbitkanKode := func() error {
		kode, sampai, err := auth.TerbitkanKodePasang(ctx, pool, h, kunci, *user, "tim-it", time.Now())
		if err != nil {
			return fmt.Errorf("terbitkan kode pasang (akun sudah berubah; ulangi dengan: akun totp-kode -u %s): %w", *user, err)
		}
		catat("ISSUE totp kode pasang")
		fmt.Printf("Kode pasang TOTP %s: %s\nBerlaku sampai %s dan hanya bisa dipakai sekali. Sampaikan terpisah dari kata sandi (tatap muka atau telepon).\n",
			*user, auth.FormatKodePasang(kode), sampai.In(time.FixedZone("WIB", 7*3600)).Format("02-01-2006 15:04 WIB"))
		return nil
	}
	switch args[0] {
	case "tambah":
		sandi, err := auth.SandiSementara()
		if err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		if err := auth.BuatAkun(ctx, pool, h, *user, *nama, sandi, *peran, *pkm); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		catat("CREATE akun " + *peran + " " + *pkm)
		fmt.Printf("Akun %s dibuat. Kata sandi sementara: %s\n", *user, sandi)
		if kunci != nil {
			if err := terbitkanKode(); err != nil {
				return fmt.Errorf("%s: %w", args[0], err)
			}
		}
	case "peran":
		if err := auth.TambahPeran(ctx, pool, *user, *peran, *pkm); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		catat("ASSIGN peran " + *peran + " " + *pkm)
		fmt.Printf("Peran %s di %s ditambahkan untuk %s.\n", *peran, *pkm, *user)
		// Peran wajib TOTP pada akun yang belum punya autentikator: tanpa kode pasang akun langsung terkunci.
		if kunci != nil {
			punya, err := auth.PunyaTOTP(ctx, pool, *user)
			if err != nil {
				return fmt.Errorf("%s: periksa TOTP (peran sudah ditambahkan; ulangi dengan: akun totp-kode -u %s): %w", args[0], *user, err)
			}
			if perluKodeSetelahPeran(*peran, punya) {
				if err := terbitkanKode(); err != nil {
					return fmt.Errorf("%s: %w", args[0], err)
				}
			}
		}
	case "bidang":
		if err := auth.TetapkanBidang(ctx, pool, *user, *bidang); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		catat("ASSIGN bidang dinkes_bidang " + *bidang)
		fmt.Printf("Bidang %q ditetapkan untuk %s.\n", *bidang, *user)
	case "nonaktif":
		if err := auth.Nonaktifkan(ctx, pool, *user); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		catat("DEACTIVATE akun")
		fmt.Printf("Akun %s dinonaktifkan.\n", *user)
	case "sandi":
		sandi, err := auth.SandiSementara()
		if err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		if err := auth.GantiSandi(ctx, pool, h, *user, sandi); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		catat("RESET sandi")
		fmt.Printf("Kata sandi baru %s: %s\n", *user, sandi)
	case "reset-totp":
		if err := auth.ResetTOTP(ctx, pool, *user); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		catat("RESET totp")
		fmt.Printf("Aplikasi autentikator %s dicabut. Petugas memasang ulang saat masuk berikutnya.\n", *user)
		if err := terbitkanKode(); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
	case "totp-kode":
		if err := terbitkanKode(); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
	case "daftar-peran":
		rows, err := kueri.New(pool).DaftarPeran(ctx)
		if err != nil {
			return fmt.Errorf("baca peran: %w", err)
		}
		for _, r := range rows {
			fmt.Printf("%-18s %s\n", r.Kode, r.Nama)
		}
	default:
		return fmt.Errorf("perintah %q tidak dikenal", args[0])
	}
	return nil
}
