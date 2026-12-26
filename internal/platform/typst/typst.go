// Package typst menyusun PDF resmi dengan Typst CLI (AGENTS 1 dan 5). Template baku berversi ada di templates/typst/
// (satu jenis dokumen satu template), font lokal dari static/fonts (tanpa font sistem). Jumlah proses serentak dibatasi
// semaphore agar cetak massal dari 26 Puskesmas tidak menghabiskan RAM server.
package typst

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrTidakTersedia: program Typst tidak ditemukan di server ini. Pemanggil menampilkan versi cetak HTML.
var ErrTidakTersedia = errors.New("program Typst belum terpasang di server")

// BatasWaktu adalah lama paling lama satu kompilasi.
const BatasWaktu = 30 * time.Second

// Mesin menjalankan Typst dengan batas proses serentak.
type Mesin struct {
	bin  string
	aset fs.FS
	sem  chan struct{}

	fontOnce sync.Once
	fontDir  string
	fontErr  error
}

// Baru membuat Mesin. bin kosong: dicari "typst" di PATH; tidak ditemukan berarti Tersedia() false. maks dibatasi
// 1–8 proses.
func Baru(aset fs.FS, bin string, maks int) *Mesin {
	if bin == "" {
		if p, err := exec.LookPath("typst"); err == nil {
			bin = p
		}
	}
	if maks < 1 {
		maks = 1
	}
	if maks > 8 {
		maks = 8
	}
	return &Mesin{bin: bin, aset: aset, sem: make(chan struct{}, maks)}
}

// Tersedia menyatakan program Typst dapat dipakai.
func (m *Mesin) Tersedia() bool { return m != nil && m.bin != "" }

// fonts menyalin font lokal (static/fonts/*.ttf) satu kali ke direktori sementara untuk --font-path.
func (m *Mesin) fonts() (string, error) {
	m.fontOnce.Do(func() {
		dir, err := os.MkdirTemp("", "rme-typst-font-")
		if err != nil {
			m.fontErr = fmt.Errorf("direktori font Typst: %w", err)
			return
		}
		nama, err := fs.Glob(m.aset, "static/fonts/*.ttf")
		if err != nil {
			m.fontErr = fmt.Errorf("cari font: %w", err)
			return
		}
		for _, n := range nama {
			b, err := fs.ReadFile(m.aset, n)
			if err != nil {
				m.fontErr = fmt.Errorf("baca font %s: %w", n, err)
				return
			}
			if err := os.WriteFile(filepath.Join(dir, path.Base(n)), b, 0o600); err != nil {
				m.fontErr = fmt.Errorf("tulis font %s: %w", n, err)
				return
			}
		}
		m.fontDir = dir
	})
	return m.fontDir, m.fontErr
}

// Cetak menyusun PDF dari templates/typst/<templat>.typ. Data ditulis sebagai data.json (dibaca template dengan
// json("data.json")); lampiran (mis. qr.svg) ditulis di direktori yang sama. Direktori kerja dihapus sesudahnya.
func (m *Mesin) Cetak(ctx context.Context, templat string, data any, lampiran map[string][]byte) ([]byte, error) {
	if !m.Tersedia() {
		return nil, ErrTidakTersedia
	}
	if strings.ContainsAny(templat, `/\.`) || templat == "" {
		return nil, errors.New("nama template Typst tidak sah")
	}
	sumber, err := fs.ReadFile(m.aset, "templates/typst/"+templat+".typ")
	if err != nil {
		return nil, fmt.Errorf("baca template Typst %s: %w", templat, err)
	}
	isi, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("kodekan data Typst: %w", err)
	}
	fontDir, err := m.fonts()
	if err != nil {
		return nil, err
	}
	select {
	case m.sem <- struct{}{}:
		defer func() { <-m.sem }()
	case <-ctx.Done():
		return nil, fmt.Errorf("antre cetak PDF: %w", ctx.Err())
	}
	dir, err := os.MkdirTemp("", "rme-typst-")
	if err != nil {
		return nil, fmt.Errorf("direktori kerja Typst: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	berkas := map[string][]byte{"main.typ": sumber, "data.json": isi}
	// Pustaka bersama (templates/typst/pustaka/*.typ, mis. kop.typ) disalin datar ke direktori kerja agar template dapat
	// #import "kop.typ": kop tanpa membuka jalur di luar direktori itu. Lampiran dengan nama sama tidak menimpanya.
	pustaka, err := fs.Glob(m.aset, "templates/typst/pustaka/*.typ")
	if err != nil {
		return nil, fmt.Errorf("cari pustaka Typst: %w", err)
	}
	for _, n := range pustaka {
		b, err := fs.ReadFile(m.aset, n)
		if err != nil {
			return nil, fmt.Errorf("baca pustaka Typst %s: %w", n, err)
		}
		berkas[path.Base(n)] = b
	}
	for k, v := range lampiran {
		if k != path.Base(k) || strings.HasPrefix(k, ".") || strings.HasSuffix(k, ".typ") {
			return nil, fmt.Errorf("nama lampiran Typst tidak sah: %q", k)
		}
		berkas[k] = v
	}
	for k, v := range berkas {
		if err := os.WriteFile(filepath.Join(dir, k), v, 0o600); err != nil {
			return nil, fmt.Errorf("tulis %s: %w", k, err)
		}
	}
	cctx, cancel := context.WithTimeout(ctx, BatasWaktu)
	defer cancel()
	keluar := filepath.Join(dir, "out.pdf")
	// #nosec G204 -- program dari konfigurasi server atau PATH; argumen tetap, berkas di direktori sementara sendiri.
	cmd := exec.CommandContext(cctx, m.bin, "compile", "--root", dir, "--font-path", fontDir, "--ignore-system-fonts",
		filepath.Join(dir, "main.typ"), keluar)
	var galat bytes.Buffer
	cmd.Stderr = &galat
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		pesan := strings.TrimSpace(galat.String())
		if len(pesan) > 600 {
			pesan = pesan[:600]
		}
		return nil, fmt.Errorf("typst compile %s: %w: %s", templat, err, pesan)
	}
	pdf, err := os.ReadFile(keluar) // #nosec G304 -- berkas keluaran di direktori sementara milik proses ini
	if err != nil {
		return nil, fmt.Errorf("baca PDF Typst: %w", err)
	}
	return pdf, nil
}
