package satusehat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type kredUji map[string]map[string]string

func (k kredUji) Baca(unit, jenis string) (map[string]string, error) {
	if c, ok := k[unit+"|"+jenis]; ok {
		return c, nil
	}
	return map[string]string{}, nil
}

var kredSah = kredUji{"pkm-a|satusehat": {"organization_id": "ORG-123", "client_id": "cid", "client_secret": "rahasia", "lingkungan": "Sandbox"}}

type tiruan struct {
	srv                       *httptest.Server
	token, kirim              atomic.Int32
	statusToken, statusKirim  atomic.Int32 // 0 = normal
	badan                     atomic.Value // payload terakhir
	otorisasi                 atomic.Value
	statusKirimPertamaSaja401 atomic.Bool
}

func baruTiruan(t *testing.T) *tiruan {
	t.Helper()
	x := &tiruan{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth2/v1/accesstoken", func(w http.ResponseWriter, r *http.Request) {
		x.token.Add(1)
		_ = r.ParseForm()
		if st := int(x.statusToken.Load()); st != 0 {
			w.WriteHeader(st)
			return
		}
		if r.URL.Query().Get("grant_type") != "client_credentials" || r.PostFormValue("client_id") != "cid" || r.PostFormValue("client_secret") != "rahasia" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"tok-` + string(rune('0'+x.token.Load())) + `","expires_in":"3599"}`))
	})
	mux.HandleFunc("POST /fhir-r4/v1", func(w http.ResponseWriter, r *http.Request) {
		n := x.kirim.Add(1)
		b, _ := io.ReadAll(r.Body)
		x.badan.Store(string(b))
		x.otorisasi.Store(r.Header.Get("Authorization"))
		if x.statusKirimPertamaSaja401.Load() && n == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if st := int(x.statusKirim.Load()); st != 0 {
			w.WriteHeader(st)
			_, _ = w.Write([]byte(`{"resourceType":"OperationOutcome","issue":[{"severity":"error","diagnostics":"Patient/ABC tidak ditemukan"}]}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"resourceType":"Bundle"}`))
	})
	x.srv = httptest.NewServer(mux)
	t.Cleanup(x.srv.Close)
	return x
}

func klienUji(x *tiruan, kred SumberKredensial, now *time.Time) *Klien {
	k := NewKlien(kred, func() time.Time { return *now })
	k.AuthURL, k.FHIRURL = x.srv.URL+"/oauth2/v1", x.srv.URL+"/fhir-r4/v1"
	return k
}

func TestKlienKirimBerhasilDanTokenDipakaiUlang(t *testing.T) {
	x, now := baruTiruan(t), time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	k := klienUji(x, kredSah, &now)
	p := Pekerjaan{Unit: "pkm-a", Payload: []byte(`{"serviceProvider":"Organization/{{Org_id}}"}`)}
	if err := k.Kirim(context.Background(), p); err != nil {
		t.Fatalf("kirim = %v", err)
	}
	if got := x.badan.Load().(string); !strings.Contains(got, "Organization/ORG-123") || strings.Contains(got, "{{Org_id}}") {
		t.Errorf("ID Organization tidak diisi: %s", got)
	}
	if x.otorisasi.Load().(string) != "Bearer tok-1" {
		t.Errorf("header otorisasi = %v", x.otorisasi.Load())
	}
	if err := k.Kirim(context.Background(), p); err != nil || x.token.Load() != 1 {
		t.Errorf("token harus dipakai ulang: err=%v permintaan token=%d", err, x.token.Load())
	}
	now = now.Add(2 * time.Hour) // lewat masa berlaku token
	if err := k.Kirim(context.Background(), p); err != nil || x.token.Load() != 2 {
		t.Errorf("token kedaluwarsa harus diminta ulang: err=%v permintaan token=%d", err, x.token.Load())
	}
}

func TestKlienKredensialDanLingkungan(t *testing.T) {
	x, now := baruTiruan(t), time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	p := Pekerjaan{Unit: "pkm-a", Payload: []byte(`{}`)}
	if err := klienUji(x, kredUji{}, &now).Kirim(context.Background(), p); !errors.Is(err, ErrBelumDikonfigurasi) {
		t.Errorf("tanpa kredensial = %v, want ErrBelumDikonfigurasi", err)
	}
	if err := klienUji(x, kredUji{"pkm-a|satusehat": {"organization_id": "O", "client_id": "c"}}, &now).Kirim(context.Background(), p); !errors.Is(err, ErrBelumDikonfigurasi) {
		t.Errorf("kredensial tidak lengkap = %v", err)
	}
	prod := kredUji{"pkm-a|satusehat": {"organization_id": "O", "client_id": "cid", "client_secret": "rahasia", "lingkungan": "Produksi"}}
	k := klienUji(x, prod, &now)
	k.Uji = true
	if err := k.Kirim(context.Background(), p); !errors.Is(err, ErrLingkunganUji) {
		t.Errorf("Produksi dari lingkungan uji = %v, want ErrLingkunganUji", err)
	}
	if x.kirim.Load() != 0 || x.token.Load() != 0 {
		t.Error("tidak boleh ada permintaan keluar bila lingkungan uji memilih Produksi")
	}
}

func TestKlienPemetaanGalat(t *testing.T) {
	x, now := baruTiruan(t), time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	k := klienUji(x, kredSah, &now)
	p := Pekerjaan{Unit: "pkm-a", Payload: []byte(`{}`)}
	x.statusKirim.Store(400)
	var ditolak *ErrDitolak
	if err := k.Kirim(context.Background(), p); !errors.As(err, &ditolak) || !strings.Contains(ditolak.Rincian, "Patient/ABC tidak ditemukan") {
		t.Errorf("400 = %v, want ErrDitolak dengan diagnostik", err)
	}
	for _, st := range []int32{429, 500, 503} {
		x.statusKirim.Store(st)
		if err := k.Kirim(context.Background(), p); err == nil || errors.As(err, &ditolak) {
			t.Errorf("status %d = %v, harus galat sementara (bukan ErrDitolak)", st, err)
		}
	}
	x.statusKirim.Store(0)
	x.statusToken.Store(401)
	k2 := klienUji(x, kredSah, &now)
	if err := k2.Kirim(context.Background(), p); !errors.Is(err, ErrTokenDitolak) {
		t.Errorf("token ditolak = %v, want ErrTokenDitolak", err)
	}
	if err := k2.UjiKoneksi(context.Background(), "pkm-a"); !errors.Is(err, ErrTokenDitolak) {
		t.Errorf("uji koneksi dengan kredensial salah = %v", err)
	}
	x.statusToken.Store(0)
	if err := k2.UjiKoneksi(context.Background(), "pkm-a"); err != nil {
		t.Errorf("uji koneksi = %v", err)
	}
}

func TestKlien401MintaTokenBaruSekali(t *testing.T) {
	x, now := baruTiruan(t), time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	k := klienUji(x, kredSah, &now)
	x.statusKirimPertamaSaja401.Store(true)
	if err := k.Kirim(context.Background(), Pekerjaan{Unit: "pkm-a", Payload: []byte(`{}`)}); err != nil {
		t.Fatalf("kirim setelah 401 = %v", err)
	}
	if x.token.Load() != 2 || x.kirim.Load() != 2 || x.otorisasi.Load().(string) != "Bearer tok-2" {
		t.Errorf("token=%d kirim=%d otorisasi=%v, want token baru sekali lalu kirim ulang", x.token.Load(), x.kirim.Load(), x.otorisasi.Load())
	}
}

// Klien terpasang sebagai Pengirim antrean: BERHASIL, dan penolakan 4xx berulang menjadi DEAD_LETTER.
func TestKlienDenganAntrean(t *testing.T) {
	x, now := baruTiruan(t), time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	s := NewStore(func() time.Time { return now })
	s.Jeda = func(int) time.Duration { return 0 }
	s.Pengirim = klienUji(x, kredSah, &now)
	ctx := context.Background()
	ok, _, err := s.Enqueue(ctx, "pkm-a", JenisEncounterRanap, "k1", "R-1", []byte(`{"a":1}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Proses(ctx)
	if p, _ := s.Ambil(ok.ID); p.Status != StatusBerhasil {
		t.Errorf("status = %s (%s), want BERHASIL", p.Status, p.Galat)
	}
	x.statusKirim.Store(422)
	tolak, _, _ := s.Enqueue(ctx, "pkm-a", JenisEncounterRanap, "k2", "R-2", []byte(`{"a":2}`), nil)
	for i := 0; i < BatasPenolakan; i++ {
		s.Proses(ctx)
	}
	if p, _ := s.Ambil(tolak.ID); p.Status != StatusDeadLetter || !strings.Contains(p.Galat, "Patient/ABC") {
		t.Errorf("status = %s (%s), want DEAD_LETTER dengan diagnostik", p.Status, p.Galat)
	}
	var j map[string]any
	if json.Unmarshal([]byte(x.badan.Load().(string)), &j) != nil {
		t.Error("payload terkirim harus JSON")
	}
}
