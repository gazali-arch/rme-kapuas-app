package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

var penggunaUji = User{ID: "u-1", Username: "dinkes.uji", Nama: "Uji", Penugasan: []Penugasan{{Peran: "dinkes_bidang", Bidang: "logistik"}}}

// aktifHingga memajukan jam sambil membuka sesi tiap 20 menit (aktivitas), berhenti pada waktu tujuan.
func aktifHingga(t *testing.T, now *time.Time, s *Sessions, id string, tujuan time.Time) {
	t.Helper()
	for now.Add(20 * time.Minute).Before(tujuan) {
		*now = now.Add(20 * time.Minute)
		if _, ok := s.Get(id); !ok {
			t.Fatalf("sesi aktif harus hidup pada %v", *now)
		}
	}
	*now = tujuan
}

func sesiUji(now *time.Time) *Sessions {
	s := NewSessions(30 * time.Minute)
	s.now = func() time.Time { return *now }
	return s
}

// Batas umur absolut: >= 12 jam sejak dibuat kedaluwarsa; di bawahnya masih valid.
func TestSesiUmurAbsolut(t *testing.T) {
	if UmurMaksimumSesi != 12*time.Hour {
		t.Fatalf("UmurMaksimumSesi = %v, want 12 jam", UmurMaksimumSesi)
	}
	cases := []struct {
		nama  string
		umur  time.Duration
		valid bool
	}{
		{"1 detik di bawah batas", UmurMaksimumSesi - time.Second, true},
		{"tepat di batas", UmurMaksimumSesi, false},
		{"di atas batas", UmurMaksimumSesi + time.Second, false},
	}
	for _, tc := range cases {
		t.Run(tc.nama, func(t *testing.T) {
			now := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
			s := sesiUji(&now)
			ss, err := s.Create(penggunaUji)
			if err != nil {
				t.Fatal(err)
			}
			// Aktivitas tiap 20 menit menjaga batas diam tetap hidup; hanya umur absolut yang menentukan.
			aktifHingga(t, &now, s, ss.ID, ss.Dibuat.Add(min(tc.umur, UmurMaksimumSesi-time.Second)))
			now = ss.Dibuat.Add(tc.umur)
			if _, ok := s.Get(ss.ID); ok != tc.valid {
				t.Errorf("umur %v: valid = %v, want %v", tc.umur, ok, tc.valid)
			}
			if !tc.valid && s.Jumlah() != 0 {
				t.Errorf("sesi kedaluwarsa harus terhapus, tersisa %d", s.Jumlah())
			}
		})
	}
}

// Umur absolut berlaku juga untuk sesi yang dimuat dari database setelah aplikasi dinyalakan ulang, dan baris
// database ikut dihapus.
func TestSesiUmurAbsolutDariDatabase(t *testing.T) {
	now := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	db := &memSesi{m: map[string]Session{}}
	baru := func() *Sessions { s := sesiUji(&now); s.PakaiPenyimpan(db); return s }
	s1 := baru()
	ss, _ := s1.Create(penggunaUji)
	aktifHingga(t, &now, s1, ss.ID, ss.Dibuat.Add(UmurMaksimumSesi-time.Minute))
	if _, ok := baru().Get(ss.ID); !ok {
		t.Fatal("sesi 1 menit sebelum batas harus dipulihkan")
	}
	now = now.Add(time.Minute)
	if _, ok := baru().Get(ss.ID); ok {
		t.Error("sesi tepat 12 jam tidak boleh dipulihkan dari database")
	}
	if len(db.m) != 0 {
		t.Error("baris sesi kedaluwarsa harus dihapus dari database")
	}
}

// Perubahan bidang menghapus baris sesi di database (HapusSesiAkun); server yang berjalan menolak sesi itu paling
// lama SelaSentuh kemudian, dan sesi akun lain tetap valid. Request berikutnya dialihkan (303) ke halaman masuk.
func TestSesiDicabutSaatBidangBerubah(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	db := &memSesi{m: map[string]Session{}}
	s := sesiUji(&now)
	s.PakaiPenyimpan(db)
	svc := &Service{Sessions: s}
	h := svc.Wajib(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }), "/dinkes", nil)
	akses := func(id string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/dinkes/brankas", nil)
		r.AddCookie(&http.Cookie{Name: CookieSesi, Value: id})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	target, _ := s.Create(penggunaUji)
	lain, _ := s.Create(User{ID: "u-2", Username: "dinkes.lain", Nama: "Lain", Penugasan: penggunaUji.Penugasan})
	if w := akses(target.ID); w.Code != http.StatusOK {
		t.Fatalf("sebelum perubahan = %d, want 200", w.Code)
	}

	if err := db.HapusSesiAkun(context.Background(), "u-1"); err != nil { // yang dilakukan TetapkanBidang lewat hapusSesiNama
		t.Fatal(err)
	}
	now = now.Add(SelaSentuh)
	w := akses(target.ID)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") == "" {
		t.Errorf("setelah bidang berubah = %d %q, want 303 ke login", w.Code, w.Header().Get("Location"))
	}
	if w := akses(lain.ID); w.Code != http.StatusOK {
		t.Errorf("sesi akun lain = %d, want 200", w.Code)
	}
	if _, ok := s.Get(target.ID); ok {
		t.Error("sesi akun yang bidangnya berubah harus hilang")
	}
}

// Sesi 12 jam lewat: request berikutnya 303 ke login, seperti batas diam.
func TestSesiUmurAbsolutMengalihkanKeLogin(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	s := sesiUji(&now)
	h := (&Service{Sessions: s}).Wajib(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}), "/dinkes", nil)
	ss, _ := s.Create(penggunaUji)
	kode := func() int {
		r := httptest.NewRequest(http.MethodGet, "/dinkes/brankas", nil)
		r.AddCookie(&http.Cookie{Name: CookieSesi, Value: ss.ID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	aktifHingga(t, &now, s, ss.ID, ss.Dibuat.Add(UmurMaksimumSesi-time.Minute))
	if c := kode(); c != http.StatusOK {
		t.Fatalf("11 jam 59 menit = %d, want 200", c)
	}
	now = now.Add(time.Minute)
	if c := kode(); c != http.StatusSeeOther {
		t.Errorf("12 jam = %d, want 303", c)
	}
}

// Dengan PostgreSQL sungguhan: TetapkanBidang dan TambahPeran menghapus sesi akun itu saja.
func TestPostgresPencabutanSesiSaatPenugasanBerubah(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM sesi; DELETE FROM user_roles; DELETE FROM users`)
		_ = db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets)
	})
	h := Argon2id{}
	for _, u := range []string{"bidang.satu", "bidang.dua"} {
		if err := BuatAkun(ctx, pool, h, u, "Uji "+u, "sandi-uji-12345", "dinkes_bidang", ""); err != nil {
			t.Fatal(err)
		}
	}
	pg := &PgUsers{Pool: pool}
	s := NewSessions(30 * time.Minute)
	s.PakaiPenyimpan(&PgSesi{Pool: pool})
	buat := func(username string) Session {
		u, ok, err := pg.Cari(username)
		if err != nil || !ok {
			t.Fatalf("cari %s: %v %v", username, ok, err)
		}
		ss, err := s.Create(u)
		if err != nil {
			t.Fatal(err)
		}
		return ss
	}
	a, b := buat("bidang.satu"), buat("bidang.dua")
	if err := TetapkanBidang(ctx, pool, "bidang.satu", "logistik"); err != nil {
		t.Fatal(err)
	}
	segar := func() *Sessions { n := NewSessions(30 * time.Minute); n.PakaiPenyimpan(&PgSesi{Pool: pool}); return n }
	if _, ok := segar().Get(a.ID); ok {
		t.Error("sesi akun yang bidangnya berubah harus hilang dari database")
	}
	if _, ok := segar().Get(b.ID); !ok {
		t.Error("sesi akun lain harus tetap ada")
	}
}
