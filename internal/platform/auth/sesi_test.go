package auth

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type memSesi struct {
	mu sync.Mutex
	m  map[string]Session
}

func (p *memSesi) SimpanSesi(_ context.Context, h string, s Session) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s.ID != "" {
		return errors.New("token sesi tidak boleh ikut disimpan")
	}
	p.m[h] = s
	return nil
}
func (p *memSesi) MuatSesi(_ context.Context, h string) (Session, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.m[h]
	return s, ok, nil
}
func (p *memSesi) SentuhSesi(_ context.Context, h string, t time.Time) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.m[h]
	if ok {
		s.Terakhir = t
		p.m[h] = s
	}
	return ok, nil
}
func (p *memSesi) HapusSesi(_ context.Context, h string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.m, h)
	return nil
}
func (p *memSesi) HapusSesiAkun(_ context.Context, uid string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for h, s := range p.m {
		if s.UserID == uid {
			delete(p.m, h)
		}
	}
	return nil
}
func (p *memSesi) HapusKedaluwarsa(context.Context, time.Time) error { return nil }

func TestSesiBertahanSaatMulaiUlang(t *testing.T) {
	db := &memSesi{m: map[string]Session{}}
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	baru := func() *Sessions {
		s := NewSessions(30 * time.Minute)
		s.now = func() time.Time { return now }
		s.PakaiPenyimpan(db)
		return s
	}
	s1 := baru()
	u := User{ID: "u-1", Username: "kapus.uji", Nama: "Kapus", Penugasan: []Penugasan{{Peran: "kapus"}, {Peran: "dokter"}}}
	sess, err := s1.Create(u)
	if err != nil {
		t.Fatal(err)
	}
	if _, ada := db.m[sess.ID]; ada {
		t.Fatal("kunci database tidak boleh berupa token asli")
	}
	if err := s1.SetPeran(sess.ID, "dokter"); err != nil {
		t.Fatal(err)
	}

	// Aplikasi dinyalakan ulang: salinan memori kosong, sesi dibaca dari database dengan peran aktif terakhir.
	now = now.Add(5 * time.Minute)
	s2 := baru()
	got, ok := s2.Get(sess.ID)
	if !ok || got.Aktif.Peran != "dokter" || got.ID != sess.ID {
		t.Fatalf("setelah mulai ulang: %+v %v", got, ok)
	}

	// Dicabut dari tempat lain (mis. perintah akun): server menyadarinya pada pemeriksaan berikutnya.
	if err := db.HapusSesiAkun(context.Background(), "u-1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s2.Get(sess.ID); !ok {
		t.Error("sebelum SelaSentuh salinan memori masih dipakai")
	}
	now = now.Add(SelaSentuh)
	if _, ok := s2.Get(sess.ID); ok {
		t.Error("setelah SelaSentuh sesi yang dicabut harus berakhir")
	}

	// Batas diam tetap berlaku untuk sesi dari database.
	sess3, _ := s2.Create(u)
	now = now.Add(31 * time.Minute)
	if _, ok := baru().Get(sess3.ID); ok {
		t.Error("sesi yang diam lebih dari 30 menit tidak boleh dipulihkan")
	}

	// HapusAkun mengakhiri semua sesi akun di memori dan database.
	s4 := baru()
	a, _ := s4.Create(u)
	b, _ := s4.Create(u)
	s4.HapusAkun("u-1")
	if _, ok := s4.Get(a.ID); ok {
		t.Error("sesi a harus berakhir")
	}
	if _, ok := baru().Get(b.ID); ok {
		t.Error("sesi b harus hilang juga dari database")
	}
}

// Lonceng pemberitahuan memakai Intip: sesi tidak diperpanjang, sehingga batas diam 30 menit tetap berlaku walau
// lonceng memperbarui diri terus (AGENTS 3.7).
func TestIntipTidakMemperpanjangSesi(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	s := NewSessions(30 * time.Minute)
	s.now = func() time.Time { return now }
	sess, err := s.Create(User{ID: "u-1", Username: "dokter.uji", Nama: "Dokter", Penugasan: []Penugasan{{Peran: "dokter"}}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		now = now.Add(5 * time.Minute)
		if _, ok := s.Intip(sess.ID); !ok {
			t.Fatalf("Intip menit ke-%d harus menemukan sesi", (i+1)*5)
		}
	}
	now = now.Add(6 * time.Minute) // 31 menit tanpa aktivitas pengguna
	if _, ok := s.Intip(sess.ID); ok {
		t.Error("sesi harus berakhir setelah 30 menit walau lonceng terus memeriksa")
	}
	if _, ok := s.Get(sess.ID); ok {
		t.Error("sesi yang berakhir tidak boleh hidup lagi")
	}
}
