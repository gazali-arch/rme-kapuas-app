// Command server menjalankan prototipe portal publik SIKDA-RME Kab. Kapuas.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/kredensial"
	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/satusehat"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/brankas"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dinkes"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/gfk"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kinerja"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/klaimjkn"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kop"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kualitas"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/labkesda"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pengaturan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/posyandu"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pustu"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/sinkron"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/housekeeping"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/notifikasi"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/typst"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pekerjaLatar menampung pekerja latar yang dibuat newHandler; run menjalankannya sampai server berhenti. Uji yang
// memanggil newHandler langsung tidak menjalankan pekerja.
var (
	pekerjaMu    sync.Mutex
	pekerjaLatar []func(context.Context)
)

func daftarkanPekerja(f func(context.Context)) {
	pekerjaMu.Lock()
	defer pekerjaMu.Unlock()
	pekerjaLatar = append(pekerjaLatar, f)
}

// version diisi saat build (-ldflags "-X main.version=..."); "dev" bila dibangun lokal.
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrasi" {
		if err := jalankanMigrasi(); err != nil {
			log.Fatalf("migrasi gagal: %v", err)
		}
		return
	}
	if err := run(); err != nil {
		log.Fatalf("server berhenti: %v", err)
	}
}

// migrasiSaatStart memilih jalur migrasi. APP_MIGRASI=mati: dilewati (compose menjalankan layanan `migrasi` lebih dulu
// dengan peran pemilik, sehingga aplikasi cukup memakai peran rme_app tanpa hak DDL). DATABASE_URL_PEMILIK terisi:
// migrasi lewat koneksi pemilik sementara yang langsung ditutup. Selain itu: lewat pool aplikasi (pengembangan lokal).
func migrasiSaatStart(ctx context.Context, pool *pgxpool.Pool) error {
	if os.Getenv("APP_MIGRASI") == "mati" {
		log.Printf("APP_MIGRASI=mati: migrasi tidak dijalankan oleh aplikasi")
		return nil
	}
	if url := os.Getenv("DATABASE_URL_PEMILIK"); url != "" {
		return migrasiPemilik(ctx, url)
	}
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		return fmt.Errorf("migrasi lewat koneksi aplikasi: %w", err)
	}
	return nil
}

// migrasiPemilik menjalankan migrasi dengan koneksi pemilik tabel lalu menutupnya.
func migrasiPemilik(ctx context.Context, url string) error {
	pemilik, err := db.Buka(ctx, url)
	if err != nil {
		return fmt.Errorf("koneksi pemilik: %w", err)
	}
	defer pemilik.Close()
	if err := db.Migrasi(ctx, pemilik, rmekapuas.Assets); err != nil {
		return fmt.Errorf("migrasi lewat koneksi pemilik: %w", err)
	}
	return nil
}

// jalankanMigrasi menjalankan `server migrasi`: hanya migrasi dengan DATABASE_URL_PEMILIK, lalu keluar.
func jalankanMigrasi() error {
	url := os.Getenv("DATABASE_URL_PEMILIK")
	if url == "" {
		return errors.New("DATABASE_URL_PEMILIK kosong")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := migrasiPemilik(ctx, url); err != nil {
		return err
	}
	log.Printf("migrasi selesai")
	return nil
}

func run() error {
	cfg := config.Load()
	cfg.Version = version + " (aset " + assetFingerprint(rmekapuas.Assets) + ")"
	if err := cfg.Validasi(); err != nil {
		return fmt.Errorf("periksa konfigurasi: %w", err)
	}

	var pool *pgxpool.Pool
	if cfg.DatabaseURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		var err error
		pool, err = db.Buka(ctx, cfg.DatabaseURL)
		if err == nil {
			err = migrasiSaatStart(ctx, pool)
		}
		cancel()
		if err != nil {
			return fmt.Errorf("siapkan database: %w", err)
		}
		defer pool.Close()
		log.Printf("akun petugas dan jejak aktivitas disimpan di PostgreSQL")
	} else {
		log.Printf("DATABASE_URL kosong: akun contoh dan jejak aktivitas hanya di memori")
	}

	handler, err := newHandler(cfg, auth.Argon2id{}, pool)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pekerjaMu.Lock()
	for _, f := range pekerjaLatar {
		go f(ctx)
	}
	pekerjaMu.Unlock()
	errc := make(chan error, 1)
	go func() {
		log.Printf("prototipe versi %s berjalan di http://%s (env=%s)", cfg.Version, cfg.Addr, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
		close(errc)
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// bungkusAudit hanya diisi oleh tes untuk menyuntik kegagalan penulisan jejak. Nil di produksi.
var bungkusAudit func(audit.Pencatat) audit.Pencatat

// registriUji hanya diisi oleh tes untuk memasang registri QR palsu tanpa database. Nil di produksi.
var registriUji dokumen.Registri

// newHandler merangkai seluruh modul menjadi satu http.Handler. Dipisah dari run agar dapat diuji.
// pool nil berarti akun contoh dan jejak aktivitas di memori.
func newHandler(cfg config.Config, hasher auth.Hasher, pool *pgxpool.Pool) (http.Handler, error) {
	wil, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		return nil, fmt.Errorf("muat wilayah: %w", err)
	}
	pkmDB, err := publicportal.LoadPuskesmasDB(rmekapuas.Assets)
	if err != nil {
		return nil, fmt.Errorf("muat database Puskesmas: %w", err)
	}
	pkm := publicportal.BuildPuskesmas(wil, pkmDB)

	funcs := publicportal.Funcs(rmekapuas.Assets)
	for k, v := range loket.Funcs() {
		funcs[k] = v
	}
	for k, v := range rajal.Funcs() {
		funcs[k] = v
	}
	for k, v := range ranap.Funcs() {
		funcs[k] = v
	}
	funcs["persen"] = laporan.TeksPersen
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		return nil, fmt.Errorf("siapkan template: %w", err)
	}
	static, err := fs.Sub(rmekapuas.Assets, "static")
	if err != nil {
		return nil, fmt.Errorf("sub static: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", noCache(http.FileServerFS(static))))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeText(w, "ok "+cfg.Version+"\n")
	})
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		if cfg.Staging() && !cfg.AllowPublicIndexing {
			writeText(w, "User-agent: *\nDisallow: /\n")
			return
		}
		writeText(w, "User-agent: *\nAllow: /\n")
	})
	store, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		return nil, fmt.Errorf("siapkan data Loket: %w", err)
	}
	// Satu pencatat dipakai Loket (baca jejak) dan handler laporan, kinerja, klaim JKN (gagal-tertutup).
	var aud audit.Pencatat = audit.NewMemori()
	if pool != nil {
		aud = &audit.Postgres{Pool: pool}
	}
	if bungkusAudit != nil {
		aud = bungkusAudit(aud)
	}
	store.SetAudit(aud)
	if pool != nil {
		// Data contoh hanya disalin ke database kosong di lingkungan uji.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := store.PakaiPenyimpan(ctx, &loket.Postgres{Pool: pool}, cfg.Staging())
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan Loket ke database: %w", err)
		}
	}
	// Akun contoh hanya ada di lingkungan uji, atau bila kata sandi contoh diisi eksplisit (APP_DEMO_PASSWORD).
	sandi := cfg.DemoPassword
	if sandi == "" && cfg.Staging() {
		sandi = "demo"
	}
	if pool != nil && !cfg.Staging() {
		// Database bekas staging yang dipakai ulang di produksi masih membawa akun contoh (PIN dan sandi bawaan repositori).
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		ada, err := auth.AkunContohAktifDiDB(ctx, pool, hasher)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("periksa akun contoh di database: %w", err)
		}
		if len(ada) > 0 {
			return nil, fmt.Errorf("start produksi ditolak: %w", auth.PesanAkunContohDiProduksi(ada))
		}
	}
	auth.IzinkanKlinisTanpaUnit(cfg.Staging())
	mem := auth.NewMemUsers()
	if sandi != "" {
		if mem, err = auth.DemoUsers(hasher, sandi); err != nil {
			return nil, fmt.Errorf("siapkan akun contoh: %w", err)
		}
	}
	var users auth.UserStore = mem
	if pool != nil {
		if sandi != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err := auth.SalinAkunContoh(ctx, pool, mem.Semua())
			cancel()
			if err != nil {
				return nil, fmt.Errorf("salin akun contoh ke database: %w", err)
			}
		}
		users = &auth.PgUsers{Pool: pool}
	}
	var pengaturTOTP *auth.TOTP
	if pool != nil && cfg.TOTPMode == "wajib" {
		kunci, err := auth.KunciDariBase64(cfg.TOTPKey)
		if err != nil {
			return nil, fmt.Errorf("APP_TOTP_KEY: %w", err)
		}
		pengaturTOTP = auth.NewTOTP(kunci, "SIKDA-RME Kapuas")
	}
	if err := auth.PeriksaPenegakanKodePasang(users, pengaturTOTP, pool != nil); err != nil {
		return nil, fmt.Errorf("start ditolak: %w", err)
	}
	authSvc, err := auth.NewService(users, hasher, auth.BatasDiam)
	if err != nil {
		return nil, fmt.Errorf("siapkan autentikasi: %w", err)
	}
	authSvc.Audit = store.Catat
	auth.PaksaSecure(!cfg.Staging())
	authSvc.TOTP = pengaturTOTP
	var percobaanPG *auth.PgPercobaan
	if pool != nil {
		authSvc.Sessions.PakaiPenyimpan(&auth.PgSesi{Pool: pool})
		// Hitungan percobaan gagal di PostgreSQL: tahan restart dan dibagi antar instance.
		percobaan := &auth.PgPercobaan{Pool: pool}
		percobaanPG = percobaan
		if pengaturTOTP != nil {
			percobaan.Kunci = pengaturTOTP.Kunci // kunci hitungan di tabel di-HMAC, bukan SHA-256 polos
		}
		authSvc.PakaiPenyimpanPercobaan(percobaan)
		if pengaturTOTP != nil {
			pengaturTOTP.PakaiPenyimpanPercobaan(percobaan)
		}
	}
	pub := publicportal.New(cfg, rend, wil, pkm)
	pub.SetAuth(authSvc, sandi)
	if percobaanPG != nil {
		pub.PakaiPenyimpanPercobaan(percobaanPG) // login prototipe dan verifikasi QR gagal: hitungan di PostgreSQL
	}
	pub.Routes(mux)
	authSvc.Routes(mux)
	lkh := loket.New(cfg, rend, store)
	lkh.Routes(mux)
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		return nil, fmt.Errorf("siapkan katalog klinis: %w", err)
	}
	periksa := rajal.NewStore(store, cat)
	lkh.Usulan = periksa // Kasir menerima usulan tagihan dari order lab dan resep (tanpa data klinis)
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := periksa.PakaiPenyimpan(ctx, &rajal.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan Rawat Jalan ke database: %w", err)
		}
	}
	rj := rajal.New(cfg, rend, periksa)
	rj.PIN = authSvc // pemeriksaan diselesaikan dengan PIN tanda tangan pemeriksa (AGENTS 8B.E.1)
	if pool != nil {
		rj.Arsip = &rajal.Postgres{Pool: pool} // riwayat rekam medis lama (di luar jendela memori 90 hari)
	}
	rj.Routes(mux)
	farmasi := apotek.NewStore(periksa)
	if farmasi.Param, err = apotek.MuatParameterLPLPO(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("parameter LPLPO: %w", err)
	}
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := farmasi.PakaiPenyimpan(ctx, &apotek.Postgres{Pool: pool}, cfg.Staging())
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan Apotek ke database: %w", err)
		}
	}
	apotekH := apotek.New(cfg, rend, farmasi)
	apotekH.Routes(mux)
	labor := lab.NewStore(periksa)
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := labor.PakaiPenyimpan(ctx, &lab.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan Laboratorium ke database: %w", err)
		}
	}
	rj.Lab = labor  // hasil tervalidasi tampil di layar pemeriksaan dan rekam medis
	rj.PoCT = labor // nakes Pustu mengisi hasil PoCT sendiri
	lh := lab.New(cfg, rend, labor)
	lh.PIN = authSvc // validasi hasil dengan PIN tanda tangan analis
	lh.Routes(mux)
	mRanap, err := ranap.MuatMaster(rmekapuas.Assets)
	if err != nil {
		return nil, fmt.Errorf("data rujukan Rawat Inap: %w", err)
	}
	inap := ranap.NewStore(periksa, mRanap)
	apotekH.SetRanap(inap) // resep rawat inap: antrean dan penyerahan di Apotek
	farmasi.SetRawat(inap) // retur obat rawat inap memeriksa rawat inap dan jendela pasca-pulang
	inap.CekSerah = func(kunci string) bool { _, ok := farmasi.Penyerahan(kunci); return ok }
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := inap.PakaiPenyimpan(ctx, &ranap.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan Rawat Inap ke database: %w", err)
		}
	}
	// PDF resmi ber-QR (Typst) dan verifikasi QR publik dua lapis (AGENTS 5, 8B.E).
	suratSakit := dokumen.NewSuratSakitStore(store.Now)
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := suratSakit.PakaiPenyimpan(ctx, &dokumen.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan Surat Keterangan Sakit ke database: %w", err)
		}
	}
	kopSurat := kop.NewStore(rmekapuas.Assets, store.Now)
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := kopSurat.PakaiPenyimpan(ctx, &kop.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan kop surat ke database: %w", err)
		}
	}
	pemDok := &dokumen.Pemeriksa{Pen: dokumen.NewPenanda(dokumen.Kunci(cfg, kunciAcak)), Lk: store, Inap: inap, Lab: labor, Rj: periksa, Apotek: farmasi, Sakit: suratSakit, Now: store.Now}
	if percobaanPG != nil {
		pemDok.PakaiPenyimpanPercobaan(percobaanPG) // PIN verifikasi dokumen publik: hitungan salah di PostgreSQL
	}
	var reg dokumen.Registri
	if pool != nil {
		reg = &dokumen.Postgres{Pool: pool}
	} else if registriUji != nil {
		reg = registriUji
	}
	if reg != nil {
		// Registri QR permanen: verifikasi tidak lagi bergantung pada jendela memori; dokumen yang dibatalkan atau dikoreksi
		// ditandai di registri. Tanpa database, Reg nil dan verifikasi hanya mencocokkan dokumen di memori.
		pemDok.Reg = reg
		// Alasan di registri adalah teks baku, bukan alasan bebas petugas (yang bisa memuat data pribadi).
		store.SetKuitansiBatal(func(ctx context.Context, nomor, unitID string, waktu time.Time) error {
			if _, err := reg.UbahStatus(ctx, dokumen.JenisKuitansi, nomor, unitID, dokumen.StatusDibatalkan, dokumen.AlasanKuitansiBatal, waktu); err != nil {
				return fmt.Errorf("tandai kuitansi batal di registri QR: %w", err)
			}
			return nil
		})
		farmasi.SetSBBKDikoreksi(func(ctx context.Context, nomorSBBK, unitAsal string, waktu time.Time) error {
			if _, err := reg.UbahStatus(ctx, dokumen.JenisSBBK, nomorSBBK, unitAsal, dokumen.StatusDibatalkan, dokumen.AlasanSBBKDikoreksi, waktu); err != nil {
				return fmt.Errorf("tandai SBBK dikoreksi di registri QR: %w", err)
			}
			return nil
		})
	}
	pub.SetDokumen(pemDok)
	(&dokumen.Handler{Mesin: typst.Baru(rmekapuas.Assets, cfg.TypstBin, cfg.TypstMaks), Pem: pemDok, TrustProxy: cfg.TrustProxy, Kop: kopSurat, Audit: aud}).Routes(mux)
	antrean := satusehat.NewStore(store.Now)
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := antrean.PakaiPenyimpan(ctx, &satusehat.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan antrean SATUSEHAT ke database: %w", err)
		}
	}
	// Pengirim HTTP ke SATUSEHAT dipasang setelah penyimpan kredensial siap (lihat di bawah); tanpa pengirim, pekerjaan
	// menunggu di MENUNGGU_KONFIGURASI.
	daftarkanPekerja(func(ctx context.Context) { antrean.Jalan(ctx, time.Minute) })
	inap.SetelahPulang = func(x ranap.Rawat) {
		if x.Pulang == nil {
			return
		}
		p, _ := store.PasienByID(x.PasienID)
		in := satusehat.MasukanRanap{RawatID: x.ID, NIK: p.NIK, NamaPasien: p.Nama, DPJP: x.DPJP, Masuk: x.Masuk, Pulang: x.Pulang.Waktu,
			Hari: x.HariRawat(x.Pulang.Waktu), Bed: x.Bed, CaraPulang: x.Pulang.Cara, Keterangan: strings.TrimSpace(x.Pulang.Kondisi + ". " + x.Pulang.Kontrol)}
		if t, ok := mRanap.CariTT(x.Unit, x.Bed); ok {
			in.Kelas = t.Kelas
		}
		for _, d := range x.Pulang.Dx {
			in.Dx = append(in.Dx, satusehat.Dx{Kode: d.Kode, Display: d.Display})
		}
		payload, peringatan, err := satusehat.EncounterRanap(in)
		if err != nil {
			log.Printf("susun payload SATUSEHAT %s: %v", x.ID, err)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, _, err := antrean.Enqueue(ctx, x.Unit, satusehat.JenisEncounterRanap, "ranap:"+x.ID+":pulang", x.ID, payload, peringatan); err != nil {
			log.Printf("antrean SATUSEHAT %s: %v", x.ID, err)
		}
	}
	sinkron.New(cfg, rend, store, antrean).Routes(mux)
	// Tagihan rawat inap di Kasir: PostgreSQL bila ada database. Penyimpan memori hanya saat pool nil, yaitu staging/uji
	// lokal tanpa DATABASE_URL (pengecualian tercatat di AGENTS.md). Produksi tanpa DATABASE_URL tidak pernah sampai ke sini:
	// config.Validasi menolak start.
	aturanTagihan, err := tagihan.MuatAturan(rmekapuas.Assets, store.Tarif)
	if err != nil {
		return nil, fmt.Errorf("aturan tagihan rawat inap: %w", err)
	}
	repoMemoriTagihan := tagihan.NewMemori()
	var repoTagihan tagihan.Repositori = repoMemoriTagihan
	if pool != nil {
		repoTagihan = &tagihan.Postgres{Pool: pool}
	} else if reg != nil {
		repoMemoriTagihan.Registri = dokumen.RegistriKuitansiRanap{Reg: reg} // mode tanpa database: registri uji
	}
	layananTagihan := tagihan.NewLayanan(repoTagihan, inap, store, aturanTagihan)
	// Kuitansi Rawat Inap (KWR): data registri QR disusun Layanan di luar transaksi tulis; PostgreSQL mendaftarkan dan membatalkan
	// dokumennya di transaksi yang sama dengan tagihan. Verifikasi publik membaca rincian dari tagihan; rekap kas menerima
	// penerimaan rawat inap lewat antarmuka kecil (loket tidak mengimpor tagihan).
	layananTagihan.Penerbit = dokumen.PenerbitKuitansiRanap(pemDok.Pen)
	pemDok.Tagihan = layananTagihan
	store.SetSumberPenerimaan(layananTagihan)
	log.Printf("tagihan rawat inap: berlaku untuk pasien yang dipulangkan sejak %s (data/tarif/tagihan-ranap.csv, mulai_berlaku)", aturanTagihan.MulaiBerlaku.Format("2006-01-02"))
	tagihan.NewHandler(cfg, rend, layananTagihan).Routes(mux)
	// Tagihan dibuka saat pasien dipulangkan agar penjamin dibekukan pada saat itu; bila gagal, Kasir membukanya kemudian
	// (idempoten). Pemulangan klinis tidak pernah diblokir atau digagalkan tagihan (galat dicatat, panik dipulihkan).
	inap.SetelahPulang = layananTagihan.SetelahPulang(inap.SetelahPulang)
	rh := ranap.New(cfg, rend, inap)
	rh.PIN = authSvc // verifikasi instruksi lisan dan resume pulang dengan PIN tanda tangan
	rh.Routes(mux)
	lap := laporan.New(cfg, rend, periksa)
	lap.Audit = aud
	if lap.F11, err = reporting.MuatFormulir11(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("daftar Formulir 11: %w", err)
	}
	if lap.F13, err = reporting.MuatDaftar(rmekapuas.Assets, "data/laporan/formulir-13.csv"); err != nil {
		return nil, fmt.Errorf("daftar Formulir 13: %w", err)
	}
	if lap.F5, err = laporan.MuatFormulir5(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("kolom Formulir 5: %w", err)
	}
	if lap.Sasaran, err = laporan.MuatSasaran(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("tabel sasaran: %w", err)
	}
	if lap.Sarana, err = laporan.MuatSarana(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("master sarana: %w", err)
	}
	if lap.F10, err = laporan.MuatFormulir10(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("daftar Formulir 10: %w", err)
	}
	lap.HitungLab = func(vids []string) map[string]int {
		out := map[string]int{}
		for _, v := range vids {
			h, ok := labor.Hasil(v)
			if !ok || !h.Valid {
				continue
			}
			for _, x := range h.Item {
				if d, ok := cat.LabByKode(x.Kode); ok && d.Kelompok != "" {
					out[d.Kelompok]++
				}
			}
		}
		return out
	}
	lap.DataRanap = func(unitID string, dari, sampai time.Time) []laporan.RanapF10 {
		var out []laporan.RanapF10
		for _, x := range inap.Periode(unitID, dari, sampai) {
			r := laporan.RanapF10{PasienID: x.PasienID, Masuk: x.Masuk, Kebidanan: x.Kebidanan}
			for _, d := range x.DxMasuk {
				r.Dx = append(r.Dx, d.Kode)
			}
			if x.Pulang != nil {
				r.Keluar, r.CaraKode, r.HariRawat = x.Pulang.Waktu, x.Pulang.Cara, x.HariRawat(x.Pulang.Waktu)
				for _, d := range x.Pulang.Dx {
					r.Dx = append(r.Dx, d.Kode)
				}
			}
			out = append(out, r)
		}
		return out
	}
	lap.DataKelahiran = func(unitID string, dari, sampai time.Time) []laporan.KelahiranF19 {
		var out []laporan.KelahiranF19
		for _, x := range inap.Daftar(unitID, nil) {
			if x.Persalinan == nil {
				continue
			}
			dirujuk := strings.HasPrefix(x.Persalinan.Isian["rujuk"], "Rujuk")
			for _, b := range x.Persalinan.Bayi {
				if !b.Hidup() || b.Lahir.Before(dari) || !b.Lahir.Before(sampai) {
					continue
				}
				out = append(out, laporan.KelahiranF19{IbuID: x.PasienID, NamaBayi: b.Isian["nama_bayi"], NamaAyah: b.Isian["nama_ayah"], JK: b.JK,
					Lahir: b.Lahir, Gestasi: b.Gestasi, BB: b.BB, PB: b.PB, Dirujuk: dirujuk})
			}
		}
		return out
	}
	lap.Isian = laporan.NewStoreIsian()
	lap.Isian.Catat = store.Catat
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := lap.Isian.PakaiPenyimpan(ctx, &laporan.PostgresIsian{Pool: pool}, store.Now())
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan isian laporan ke database: %w", err)
		}
	}
	if lap.FormIsian, err = laporan.FormIsianBaku(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("formulir isian: %w", err)
	}
	lap.Tutup = laporan.NewStoreTutup()
	lap.Tutup.Catat = store.Catat
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := lap.Tutup.PakaiPenyimpan(ctx, &laporan.PostgresTutup{Pool: pool}, store.Now())
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan tutup buku ke database: %w", err)
		}
	}
	lap.Buka = laporan.NewStorePembukaan()
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := lap.Buka.PakaiPenyimpan(ctx, &laporan.PostgresPembukaan{Pool: pool}, store.Now())
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan pembukaan tutup buku ke database: %w", err)
		}
	}
	if lap.Katalog, err = laporan.MuatKatalog(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("katalog laporan: %w", err)
	}
	lap.Stok = func(ctx context.Context, unit string) (int, int, int, error) {
		p, err := farmasi.RingkasanPeringatan(ctx, unit, store.Now())
		if err != nil {
			return 0, 0, 0, fmt.Errorf("ringkasan stok: %w", err)
		}
		return len(p.Kedaluwarsa), len(p.Kritis), len(p.StokMenipis), nil
	}
	lap.Retribusi = func(u loket.Unit, tanggal time.Time) (int, int, bool) {
		// Rekap kas gabungan (rawat jalan + rawat inap), sama dengan halaman rekap Kasir. Sumber gagal = "belum tersedia",
		// bukan total rawat jalan yang tampak lengkap.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		r, err := store.RekapLengkap(ctx, u, tanggal)
		if err != nil {
			log.Printf("dasbor retribusi %s: %v", u.ID, err)
			return 0, 0, false
		}
		return r.TotalLunas, len(r.Kuitansi), true
	}
	lap.Routes(mux)
	gfk.New(cfg, rend, farmasi, store).Routes(mux)
	spesimen := labkesda.NewStore(periksa)
	tarifLab, err := labkesda.MuatTarif(rmekapuas.Assets)
	if err != nil {
		return nil, fmt.Errorf("muat tarif Labkesda: %w", err)
	}
	spesimen.PakaiTarif(tarifLab)
	spesimen.Lab = labor // hasil yang divalidasi PJ Labkesda masuk ke RME Puskesmas pengirim
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := spesimen.PakaiPenyimpan(ctx, &labkesda.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan Labkesda ke database: %w", err)
		}
	}
	pemDok.Labkesda = sumberLabkesdaDok{s: spesimen}
	lkd := labkesda.New(cfg, rend, spesimen, store)
	lkd.PIN = authSvc // validasi hasil dengan PIN tanda tangan PJ Laboratorium
	lkd.Audit = aud   // cetak operasional & ekspor rekap gagal-tertutup (PR #319)
	lkd.Routes(mux)
	// Kredensial bridging milik tiap Puskesmas (AGENTS 14): diisi Admin Puskesmas, A-Dinkes hanya membaca status.
	kunciKred, kunciKredUji, err := kredensial.KunciDari(cfg)
	if err != nil {
		return nil, fmt.Errorf("kunci kredensial bridging: %w", err)
	}
	if kunciKred == nil {
		log.Printf("PERINGATAN: APP_BRIDGING_KEY dan APP_TOTP_KEY kosong; kredensial bridging tidak dapat disimpan")
	}
	kred := kredensial.NewStore(kunciKred)
	kred.KunciUji = kunciKredUji
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := kred.PakaiPenyimpan(ctx, &kredensial.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan kredensial bridging ke database: %w", err)
		}
	}
	var ujiSatuSehat func(ctx context.Context, unit string) error
	if cfg.SatuSehat != "mati" {
		kl := satusehat.NewKlien(kred, store.Now)
		kl.Uji, kl.AuthURL, kl.FHIRURL = cfg.Staging(), cfg.SatuSehatAuthURL, cfg.SatuSehatFHIRURL
		ujiSatuSehat = kl.UjiKoneksi
		antrean.Pengirim = kl // kredensial milik tiap Puskesmas (AGENTS 14); tanpa kredensial pekerjaan tetap menunggu
	}
	dk := dinkes.New(cfg, rend, store)
	dk.Tutup, dk.Antrean = lap, antrean
	dk.Kredensial = kred
	dk.Radar = farmasi.RadarED
	if dk.Aturan, err = dinkes.MuatAturanSKDR(rmekapuas.Assets); err != nil {
		return nil, fmt.Errorf("aturan SKDR: %w", err)
	}
	dk.PengirimTerpasang = func() bool { return antrean.Pengirim != nil }
	konf := konfigurasi.NewStore(store.Now)
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := konf.PakaiPenyimpan(ctx, &konfigurasi.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan konfigurasi berversi ke database: %w", err)
		}
	} else if err := konf.IsiBawaan(context.Background()); err != nil {
		return nil, fmt.Errorf("konfigurasi bawaan: %w", err)
	}
	dk.Konfig = konf
	dk.Jejak = aud
	dk.Pantauan, dk.Peta, dk.Buka = lap, wil, lap.Buka
	// Brankas Arsip: isi berkas di luar static/. Di lingkungan uji tanpa APP_BRANKAS_DIR dipakai folder sementara; di produksi
	// unggah ditolak sampai direktori dikonfigurasi.
	var disk brankas.Berkas
	switch dir := cfg.BrankasDir; {
	case dir != "":
		disk = brankas.DirBerkas{Dir: dir}
	case cfg.Staging():
		disk = brankas.DirBerkas{Dir: filepath.Join(os.TempDir(), "rme-kapuas-brankas")}
	}
	arsip := brankas.NewStore(disk, store.Now)
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := arsip.PakaiPenyimpan(ctx, &brankas.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan brankas arsip ke database: %w", err)
		}
	}
	dk.Brankas = arsip
	dk.Sistem = &dinkes.SistemMemori{}
	if pool != nil {
		// Pekerja housekeeping (sesi kedaluwarsa dan partisi bulanan) dijalankan bersama pekerja latar lain; statusnya
		// dibaca Panel Kesehatan Sistem A-Dinkes.
		hk := housekeeping.New(pool)
		daftarkanPekerja(hk.Run)
		dk.Housekeeping = hk.Status
		dk.Sistem = &dinkes.SistemPostgres{Pool: pool}
	}
	dk.EntriStore = func() []dinkes.EntriMemori {
		pas, kun := store.JumlahEntri()
		enc, add := periksa.JumlahEntri()
		serah, batch, dist, sbbk := farmasi.JumlahEntri()
		hasilLab := labor.JumlahEntri()
		spes := spesimen.JumlahEntri()
		rwt, tr, klm := inap.JumlahEntri()
		return []dinkes.EntriMemori{
			{Modul: "Loket — Pasien", Jumlah: pas},
			{Modul: "Loket — Kunjungan", Jumlah: kun},
			{Modul: "Rawat Jalan — Pemeriksaan", Jumlah: enc},
			{Modul: "Rawat Jalan — Kunjungan ber-addendum", Jumlah: add},
			{Modul: "Apotek — Penyerahan", Jumlah: serah},
			{Modul: "Apotek — Batch stok", Jumlah: batch},
			{Modul: "Apotek — Distribusi Pustu", Jumlah: dist},
			{Modul: "Apotek — SBBK", Jumlah: sbbk},
			{Modul: "Lab — Hasil", Jumlah: hasilLab},
			{Modul: "Labkesda — Spesimen", Jumlah: spes},
			{Modul: "Rawat Inap — Episode", Jumlah: rwt},
			{Modul: "Rawat Inap — Triase UGD", Jumlah: tr},
			{Modul: "Rawat Inap — Klaim", Jumlah: klm},
		}
	}
	dk.Routes(mux)
	klaim := klaimjkn.New(cfg, rend, periksa)
	klaim.Audit = aud
	klaim.Routes(mux)
	jejak := kinerja.New(cfg, rend, periksa, farmasi, labor)
	jejak.Audit = aud
	jejak.Tambahan = func(unitID, userID string, dari, sampai time.Time) []kinerja.Butir {
		var out []kinerja.Butir
		for _, x := range inap.LayananOleh(unitID, userID, dari, sampai) {
			out = append(out, kinerja.Butir{Waktu: x.Waktu, Jenis: x.Jenis})
		}
		return out
	}
	jejak.Routes(mux)
	ph := pustu.New(cfg, rend, store)
	ph.Rj, ph.Farmasi, ph.Inap = periksa, farmasi, inap // resep dan sub-stok obat desa
	ph.Sasaran = func(tahun int, kodeDesa, kelompok string) (int, bool) {
		_, _, jml, ok := lap.Sasaran.Nilai(tahun, kodeDesa, kelompok)
		return jml, ok
	}
	lap.PWS = ph.Sasaran
	dk.PWSHitung = func(u loket.Unit, desa []loket.DesaOpsi, awal time.Time) pws.Hasil {
		return pws.Hitung(store, periksa, u, desa, awal, ph.Sasaran)
	}
	posMaster, err := posyandu.MuatMaster(rmekapuas.Assets, cat)
	if err != nil {
		return nil, fmt.Errorf("data e-Posyandu: %w", err)
	}
	posCatat := posyandu.NewStore(posMaster, store.Now)
	posCatat.Audit = store.Catat
	if pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := posCatat.PakaiPenyimpan(ctx, &posyandu.Postgres{Pool: pool})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("sambungkan e-Posyandu ke database: %w", err)
		}
	}
	posCatat.Pantau = posyandu.SumberPantau(store, periksa) // pemantauan lanjutan dari Pustu masuk daftar kader
	ph.Posyandu = posCatat
	ph.Aset = rmekapuas.Assets // service worker mode tanpa sinyal Pustu
	ph.Routes(mux)
	posH := posyandu.New(cfg, rend, store, posCatat)
	posH.Aset = rmekapuas.Assets // service worker mode tanpa sinyal
	posH.Routes(mux)
	ambKD, err := kualitas.MuatAmbang(rmekapuas.Assets)
	if err != nil {
		return nil, fmt.Errorf("ambang kualitas data: %w", err)
	}
	kq := kualitas.New(cfg, rend, store, posCatat, ambKD)
	kq.Audit = aud
	kq.Routes(mux) // /rme/laporan/kualitas-data (izin laporan)
	lonceng := notifikasi.Baru()
	sumberNotifikasi(lonceng, store, periksa, labor, farmasi, inap, antrean)
	lonceng.Routes(mux)
	peng := pengaturan.New(cfg, rend, store, cat, wil)
	peng.SetAuth(authSvc)
	peng.SetKredensial(kred)
	peng.SetKop(kopSurat)
	if ujiSatuSehat != nil {
		peng.SetUji(kredensial.SatuSehat, ujiSatuSehat)
	}
	if pool != nil {
		peng.SetPengelola(&auth.Pengelola{Pool: pool, Hasher: hasher, Audit: store.Catat, Sesi: authSvc.Sessions})
	}
	peng.Routes(mux)

	// Seluruh /rme/ wajib masuk. Izin diperiksa menurut peran aktif; awalan terpanjang menang (AGENTS 3.2).
	handler := authSvc.Wajib(galatRamah(mux, rend), "/rme/", []auth.Aturan{
		{Awalan: "/rme/unit", Izin: auth.IzinPengaturan},
		{Awalan: auth.JalurSandi, Izin: ""}, // setiap akun yang masuk boleh mengganti kata sandinya
		{Awalan: auth.JalurTOTP, Izin: ""},
		{Awalan: auth.JalurSesi, Izin: ""},
		{Awalan: auth.JalurNotifikasi, Izin: ""}, // lonceng: setiap akun yang masuk; isi disaring menurut peran aktif
		{Awalan: "/rme/peran", Izin: auth.IzinPengaturan},
		{Awalan: "/rme/pengaturan", Izin: auth.IzinPengaturan},
		{Awalan: "/rme/admin", Izin: auth.IzinAdmin},
		{Awalan: "/rme/admin/akun/", Izin: auth.IzinKelolaAkun},      // tindakan ubah akun: hanya admin_puskesmas
		{Awalan: "/rme/admin/kop/", Izin: auth.IzinKopSurat},         // simpan kop surat: hanya admin_puskesmas (Kapus hanya melihat)
		{Awalan: "/rme/admin/kredensial", Izin: auth.IzinKredensial}, // kredensial bridging: hanya admin_puskesmas (AGENTS 14)
		{Awalan: "/rme/loket", Izin: auth.IzinLoket},
		{Awalan: "/rme/loket/kasir", Izin: auth.IzinKasir},
		{Awalan: "/rme/loket/kuitansi", Izin: auth.IzinKasir},
		{Awalan: "/rme/loket/pasien/", Izin: auth.IzinIdentitas},
		{Awalan: "/rme/poli", Izin: auth.IzinAntreanPoli},
		{Awalan: "/rme/poli/saran", Izin: auth.IzinPeriksa},
		{Awalan: "/rme/poli/periksa", Izin: auth.IzinPeriksa},
		{Awalan: "/rme/poli/V-", Izin: auth.IzinPeriksa},
		{Awalan: "/rme/poli/tb", Izin: auth.IzinPeriksa}, // daftar pasien TB (data sensitif): hanya tenaga kesehatan pemeriksa
		{Awalan: "/rme/apotek", Izin: auth.IzinApotek},
		{Awalan: "/rme/lab", Izin: auth.IzinLab},
		{Awalan: "/rme/ranap", Izin: auth.IzinIGD},           // rawat inap: dokter, perawat, bidan
		{Awalan: "/rme/ranap/R-", Izin: auth.IzinPersalinan}, // catatan per episode; nakes Pustu hanya persalinan di titik layanannya (ranap.BolehAkses)
		{Awalan: "/rme/igd", Izin: auth.IzinIGD},             // UGD, Rawat Inap, dan PONED
		{Awalan: "/rme/pustu", Izin: auth.IzinPustu},         // titik layanan jejaring desa: hanya nakes Pustu
		{Awalan: "/rme/posyandu", Izin: auth.IzinPosyandu},   // e-Posyandu: hanya kader di Posyandu penugasannya
		{Awalan: "/rme/laporan", Izin: auth.IzinLaporan},
		{Awalan: "/rme/dasbor", Izin: auth.IzinLaporan},
		// Daftar per orang (nama/NIK/alamat): bukan untuk Dinkes (angka agregat saja). Pencocokan awalan polos:
		// "formulir-15" dan "formulir-19" tidak menutup formulir-1x lain; ".xlsx" ikut tertutup.
		{Awalan: "/rme/laporan/formulir-15", Izin: auth.IzinLaporanOrang},
		{Awalan: "/rme/laporan/formulir-19", Izin: auth.IzinLaporanOrang},
		{Awalan: "/rme/laporan/kunjungan-rumah", Izin: auth.IzinLaporanOrang},
		{Awalan: "/rme/kinerja", Izin: auth.IzinKinerja},
		{Awalan: "/rme/klaim", Izin: auth.IzinKlaimJKN},  // klaim non-kapitasi JKN rawat jalan: Admin Puskesmas dan Kapus
		{Awalan: "/rme/poli/rm", Izin: auth.IzinPeriksa}, // rekam medis pasien (/rm/{pid} dan /rm-lintas): hanya tenaga kesehatan pemeriksa
	})
	// Ruang kerja A-Dinkes memakai awalan sendiri (/dinkes) dan izin sendiri; hanya peran Dinkes yang memegangnya.
	handler = authSvc.Wajib(handler, dinkes.Awalan, []auth.Aturan{{Awalan: dinkes.Awalan, Izin: auth.IzinDinkes}})
	handler = authSvc.Wajib(handler, labkesda.Awalan, []auth.Aturan{{Awalan: labkesda.Awalan, Izin: auth.IzinLabkesda}})
	// GFK Kabupaten (logistik obat, tanpa data pasien) memakai awalan sendiri.
	// Ringkasan agregat pengajuan obat (/gfk/rekap-pengajuan) bersifat baca-saja untuk GFK dan Dinkes berbidang;
	// pencocokan tepat (tanpa prefix collision, path traversal, maupun metode mutasi) mencegah pelebaran akses.
	gfkWajib := authSvc.Wajib(handler, gfk.Awalan, []auth.Aturan{{Awalan: gfk.Awalan, Izin: auth.IzinGFK}})
	gfkRekapWajib := authSvc.Wajib(handler, gfk.Awalan, []auth.Aturan{{Awalan: gfk.Awalan, Izin: auth.IzinGFKRekap}})
	handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jalur := r.URL.Path
		bacaSaja := r.Method == http.MethodGet || r.Method == http.MethodHead
		if bacaSaja && (jalur == gfk.Awalan+"/rekap-pengajuan" || jalur == gfk.Awalan+"/rekap-pengajuan/ekspor.xlsx") {
			gfkRekapWajib.ServeHTTP(w, r)
			return
		}
		gfkWajib.ServeHTTP(w, r)
	})
	if cfg.Staging() {
		handler = web.SimulateLatency(handler)
		if !cfg.AllowPublicIndexing {
			handler = web.NoIndex(handler)
		}
	}
	handler = web.SecurityHeaders(web.Recover(web.Gzip(web.TolakLintasOrigin(handler))))

	return handler, nil
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func writeText(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if _, err := io.WriteString(w, body); err != nil {
		log.Printf("tulis respons: %v", err)
	}
}

// assetFingerprint menghitung sidik singkat seluruh aset tersemat (template, CSS, JS, data).
// Berbeda untuk tiap isi aset, sehingga mudah memastikan versi yang sedang berjalan.
func assetFingerprint(fsys fs.FS) string {
	h := sha256.New()
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("telusuri %s: %w", path, err)
		}
		if d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(fsys, path)
		if err != nil {
			return fmt.Errorf("baca %s: %w", path, err)
		}
		_, _ = io.WriteString(h, path)
		_, _ = h.Write(b)
		return nil
	})
	if err != nil {
		return "?"
	}
	return hex.EncodeToString(h.Sum(nil))[:6]
}

// kunciAcak membuat kunci dokumen sementara (produksi tanpa APP_DOKUMEN_KEY dan APP_TOTP_KEY).
func kunciAcak() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Printf("kunci dokumen acak: %v", err)
	}
	return b
}
