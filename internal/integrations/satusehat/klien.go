package satusehat

// Klien HTTP SATUSEHAT: pengirim antrean (Pengirim) yang memakai kredensial milik masing-masing Puskesmas (AGENTS 14).
// Alur: ambil token OAuth2 (client_credentials) per Puskesmas, simpan di memori sampai mendekati kedaluwarsa, lalu kirim
// Bundle FHIR ke URL dasar. Alamat Sandbox dan Produksi mengikuti templat lingkungan Postman di repo referensi.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Alamat resmi SATUSEHAT (referensi: satusehat/postman/lingkungan/*.templat.json).
const (
	AuthSandbox  = "https://api-satusehat-stg.dto.kemkes.go.id/oauth2/v1"
	FHIRSandbox  = "https://api-satusehat-stg.dto.kemkes.go.id/fhir-r4/v1"
	AuthProduksi = "https://api-satusehat.kemkes.go.id/oauth2/v1"
	FHIRProduksi = "https://api-satusehat.kemkes.go.id/fhir-r4/v1"
)

// Jenis kredensial dan lingkungan yang dibaca dari penyimpan kredensial.
const (
	JenisKredensial  = "satusehat"
	LingkunganProduk = "Produksi"
)

// penampungOrg adalah penanda ID Organization pada payload yang disusun tanpa ID (lihat encounter.go).
const penampungOrg = "{{Org_id}}"

// Galat klien yang bukan penolakan data.
var (
	// ErrLingkunganUji: aplikasi berjalan di lingkungan uji (data contoh) tetapi kredensial memilih Produksi.
	ErrLingkunganUji = errors.New("lingkungan uji tidak boleh mengirim data contoh ke SATUSEHAT Produksi")
	// ErrTokenDitolak: SATUSEHAT menolak client ID atau client secret.
	ErrTokenDitolak = errors.New("client ID atau client secret ditolak SATUSEHAT")
)

// SumberKredensial membaca kredensial bridging satu Puskesmas (kredensial.Store memenuhi antarmuka ini).
type SumberKredensial interface {
	Baca(unit, jenis string) (map[string]string, error)
}

// Klien mengirim Bundle FHIR ke SATUSEHAT atas nama Puskesmas.
type Klien struct {
	Kredensial SumberKredensial
	HTTP       *http.Client
	Now        func() time.Time
	// Uji menyatakan aplikasi berjalan di lingkungan uji (data contoh): kredensial Produksi ditolak.
	Uji bool
	// AuthURL dan FHIRURL, bila diisi, menggantikan alamat resmi untuk semua lingkungan (server tiruan, proksi).
	AuthURL, FHIRURL string

	mu    sync.Mutex
	token map[string]tokenUnit
}

type tokenUnit struct {
	nilai, kunci string // kunci = client_id|lingkungan, agar token ikut berganti bila kredensial diganti
	habis        time.Time
}

// NewKlien membuat klien dengan batas waktu 20 detik per permintaan.
func NewKlien(k SumberKredensial, now func() time.Time) *Klien {
	return &Klien{Kredensial: k, HTTP: &http.Client{Timeout: 20 * time.Second}, Now: now, token: map[string]tokenUnit{}}
}

type konfigUnit struct{ org, id, rahasia, lingkungan, auth, fhir string }

func (k *Klien) konfig(unit string) (konfigUnit, error) {
	if k.Kredensial == nil {
		return konfigUnit{}, ErrBelumDikonfigurasi
	}
	c, err := k.Kredensial.Baca(unit, JenisKredensial)
	if err != nil {
		return konfigUnit{}, fmt.Errorf("baca kredensial SATUSEHAT: %w", err)
	}
	x := konfigUnit{org: strings.TrimSpace(c["organization_id"]), id: strings.TrimSpace(c["client_id"]), rahasia: c["client_secret"], lingkungan: c["lingkungan"]}
	if x.org == "" || x.id == "" || x.rahasia == "" {
		return konfigUnit{}, ErrBelumDikonfigurasi
	}
	if x.lingkungan == LingkunganProduk {
		if k.Uji {
			return konfigUnit{}, ErrLingkunganUji
		}
		x.auth, x.fhir = AuthProduksi, FHIRProduksi
	} else {
		x.auth, x.fhir = AuthSandbox, FHIRSandbox
	}
	if k.AuthURL != "" {
		x.auth = k.AuthURL
	}
	if k.FHIRURL != "" {
		x.fhir = k.FHIRURL
	}
	return x, nil
}

func (k *Klien) ambilToken(ctx context.Context, unit string, c konfigUnit, paksa bool) (string, error) {
	kunci := c.id + "|" + c.lingkungan
	k.mu.Lock()
	t, ada := k.token[unit]
	k.mu.Unlock()
	if ada && !paksa && t.kunci == kunci && k.Now().Add(time.Minute).Before(t.habis) {
		return t.nilai, nil
	}
	form := url.Values{"client_id": {c.id}, "client_secret": {c.rahasia}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.auth, "/")+"/accesstoken?grant_type=client_credentials", strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("susun permintaan token: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := k.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("minta token SATUSEHAT: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusBadRequest:
		return "", ErrTokenDitolak
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("token SATUSEHAT: status %d", resp.StatusCode)
	}
	var j struct {
		AccessToken string          `json:"access_token"`
		ExpiresIn   json.RawMessage `json:"expires_in"`
	}
	if err := json.Unmarshal(b, &j); err != nil || j.AccessToken == "" {
		return "", errors.New("jawaban token SATUSEHAT tidak terbaca")
	}
	detik := 3000 // bila tidak dinyatakan, anggap kurang dari satu jam
	if s := strings.Trim(string(j.ExpiresIn), `"`); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			detik = n
		}
	}
	k.mu.Lock()
	k.token[unit] = tokenUnit{nilai: j.AccessToken, kunci: kunci, habis: k.Now().Add(time.Duration(detik) * time.Second)}
	k.mu.Unlock()
	return j.AccessToken, nil
}

// UjiKoneksi memeriksa kredensial dengan meminta token. Tidak ada data pasien yang dikirim.
func (k *Klien) UjiKoneksi(ctx context.Context, unit string) error {
	c, err := k.konfig(unit)
	if err != nil {
		return err
	}
	_, err = k.ambilToken(ctx, unit, c, true)
	return err
}

// Kirim memenuhi Pengirim: mengirim Bundle ke URL dasar SATUSEHAT. 4xx (selain 401, 408, 429) menjadi *ErrDitolak;
// 401, 408, 429, 5xx, dan galat jaringan dicoba lagi dengan jeda.
func (k *Klien) Kirim(ctx context.Context, p Pekerjaan) error {
	c, err := k.konfig(p.Unit)
	if err != nil {
		return err
	}
	isi := bytes.ReplaceAll(p.Payload, []byte(penampungOrg), []byte(c.org))
	for percobaan := 0; ; percobaan++ {
		token, err := k.ambilToken(ctx, p.Unit, c, percobaan > 0)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.fhir, "/"), bytes.NewReader(isi))
		if err != nil {
			return fmt.Errorf("susun permintaan SATUSEHAT: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := k.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("kirim ke SATUSEHAT: %w", err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
		switch {
		case resp.StatusCode/100 == 2:
			return nil
		case resp.StatusCode == http.StatusUnauthorized && percobaan == 0:
			continue // token kedaluwarsa lebih awal: minta token baru sekali, lalu kirim ulang
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			return fmt.Errorf("SATUSEHAT sementara tidak menerima: status %d", resp.StatusCode)
		default:
			return &ErrDitolak{Rincian: fmt.Sprintf("status %d: %s", resp.StatusCode, ringkasGalat(b))}
		}
	}
}

// ringkasGalat mengambil diagnostik pertama OperationOutcome (dipotong 300 karakter, tanpa karakter kendali).
func ringkasGalat(b []byte) string {
	var oo struct {
		Issue []struct {
			Diagnostics string `json:"diagnostics"`
			Details     struct {
				Text string `json:"text"`
			} `json:"details"`
		} `json:"issue"`
	}
	teks := ""
	if json.Unmarshal(b, &oo) == nil && len(oo.Issue) > 0 {
		teks = oo.Issue[0].Diagnostics
		if teks == "" {
			teks = oo.Issue[0].Details.Text
		}
	}
	if teks == "" {
		teks = "tanpa keterangan"
	}
	teks = strings.Map(func(r rune) rune {
		if r < 32 {
			return ' '
		}
		return r
	}, teks)
	if r := []rune(teks); len(r) > 300 {
		teks = string(r[:300])
	}
	return teks
}
