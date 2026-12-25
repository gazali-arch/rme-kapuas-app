package rajal_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

var dokterUji = audit.Pelaku{UserID: "u-dokter", Username: "dokter1", Peran: "dokter", FacilityID: "pkm-mantangai"}

// kunjunganSelesai mendaftarkan kunjungan baru P-0008, mengisinya, dan menyelesaikannya dengan tanda tangan.
func kunjunganSelesai(t *testing.T, lk *loket.Store, s *rajal.Store, dx string) string {
	t.Helper()
	u := lk.UnitByID("pkm-mantangai")
	k, err := lk.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", dokterUji)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Simpan(k.ID, "anamnesis", map[string]string{"keluhan_utama": "batuk 3 hari"}, nil, dokterUji); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahDx(k.ID, dx, "", dokterUji); err != nil {
		t.Fatal(err)
	}
	if err := lk.UbahStatus(k.ID, "DIPERIKSA", dokterUji); err != nil {
		t.Fatal(err)
	}
	ttd := &rajal.TandaTangan{UserID: dokterUji.UserID, Nama: "dr. Contoh A", Peran: "dokter", PasienID: "P-0008", Metode: "PIN"}
	if err := s.SelesaiTTD(k.ID, nil, dokterUji, ttd); err != nil {
		t.Fatal(err)
	}
	return k.ID
}

func addendumUji(vid string) rajal.Addendum {
	return rajal.Addendum{VID: vid, UserID: "u-dokter", Nama: "dr. Contoh A", Peran: "dokter", Metode: "PIN",
		Alasan: "Salah ketik dosis", Bagian: "resep", Isi: "Dosis yang benar 3 x 500 mg."}
}

func TestAddendumDitambahPemeriksaanAsliUtuh(t *testing.T) {
	lk, s := stores(t)
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	sebelum := s.Get(vid)

	a, err := s.TambahAddendum(addendumUji(vid), dokterUji, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == 0 || a.Unit != "pkm-mantangai" || a.PasienID != "P-0008" || a.Waktu.IsZero() || !a.Sah() {
		t.Errorf("addendum tersimpan = %+v", a)
	}
	if got := s.Get(vid); !reflect.DeepEqual(got, sebelum) {
		t.Errorf("isi pemeriksaan asli berubah:\nsebelum %+v\nsesudah %+v", sebelum, got)
	}
	if !rajal.TTDSah(s.Get(vid)) {
		t.Error("tanda tangan pemeriksaan tidak sah setelah addendum")
	}
	// Pemeriksaan tetap terkunci.
	if err := s.Simpan(vid, "anamnesis", map[string]string{"keluhan_utama": "diubah"}, nil, dokterUji); !errors.Is(err, rajal.ErrTerkunci) {
		t.Errorf("simpan setelah selesai = %v, want ErrTerkunci", err)
	}
	if msg := rajal.ErrTerkunci.Error(); strings.Contains(msg, "belum tersedia") || !strings.Contains(msg, "Addendum") {
		t.Errorf("pesan ErrTerkunci = %q", msg)
	}

	// Urutan waktu dan ID; salinan yang dikembalikan tidak mengubah isi Store.
	b2 := addendumUji(vid)
	b2.Isi = "Catatan kedua."
	if _, err := s.TambahAddendum(b2, dokterUji, nil); err != nil {
		t.Fatal(err)
	}
	daftar := s.Addenda(vid)
	if len(daftar) != 2 || daftar[0].Isi != "Dosis yang benar 3 x 500 mg." || daftar[1].Isi != "Catatan kedua." || daftar[0].ID >= daftar[1].ID {
		t.Fatalf("daftar addendum = %+v", daftar)
	}
	daftar[0].Isi = "DIUBAH"
	if got := s.Addenda(vid); len(got) != 2 || got[0].Isi == "DIUBAH" {
		t.Errorf("addendum berubah lewat salinan: %+v", got)
	}
}

func TestAddendumBelumSelesaiDitolak(t *testing.T) {
	lk, s := stores(t)
	u := lk.UnitByID("pkm-mantangai")
	k, err := lk.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", dokterUji)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.TambahAddendum(addendumUji(k.ID), dokterUji, nil); !errors.Is(err, rajal.ErrAddendumBelumSelesai) {
		t.Errorf("addendum pada pemeriksaan terbuka = %v, want ErrAddendumBelumSelesai", err)
	}
	if _, err := s.TambahAddendum(addendumUji("V-TIDAK-ADA"), dokterUji, nil); !errors.Is(err, rajal.ErrAddendumTanpaKunjungan) {
		t.Errorf("addendum pada kunjungan tak dikenal = %v", err)
	}
	if n := len(s.Addenda(k.ID)); n != 0 {
		t.Errorf("tersimpan %d addendum", n)
	}
}

func TestAddendumValidasiPerKolom(t *testing.T) {
	lk, s := stores(t)
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	kasus := []struct {
		nama, kolom string
		ubah        func(*rajal.Addendum)
	}{
		{"alasan kosong", "alasan", func(a *rajal.Addendum) { a.Alasan = "" }},
		{"alasan spasi", "alasan", func(a *rajal.Addendum) { a.Alasan = "   \n " }},
		{"alasan 501 karakter", "alasan", func(a *rajal.Addendum) { a.Alasan = strings.Repeat("é", 501) }},
		{"isi kosong", "isi", func(a *rajal.Addendum) { a.Isi = "" }},
		{"isi 4001 karakter", "isi", func(a *rajal.Addendum) { a.Isi = strings.Repeat("x", 4001) }},
		{"isi memuat NUL", "isi", func(a *rajal.Addendum) { a.Isi = "a\x00b" }},
		{"bagian tidak baku", "bagian", func(a *rajal.Addendum) { a.Bagian = "fisik" }},
	}
	for _, k := range kasus {
		a := addendumUji(vid)
		k.ubah(&a)
		_, err := s.TambahAddendum(a, dokterUji, nil)
		var galat *rajal.GalatBagian
		if !errors.As(err, &galat) || galat.Err[k.kolom] == "" {
			t.Errorf("%s: err = %v, want galat kolom %s", k.nama, err, k.kolom)
		}
	}
	// Batas tepat diterima, bagian kosong diizinkan.
	a := addendumUji(vid)
	a.Alasan, a.Isi, a.Bagian = strings.Repeat("é", 500), strings.Repeat("x", 4000), ""
	if _, err := s.TambahAddendum(a, dokterUji, nil); err != nil {
		t.Errorf("batas tepat ditolak: %v", err)
	}
	if n := len(s.Addenda(vid)); n != 1 {
		t.Errorf("addendum tersimpan = %d, want 1 (hanya batas tepat)", n)
	}
}

func TestAddendumKunjunganHIVTakBerhak(t *testing.T) {
	lk, s := stores(t)
	vid := kunjunganSelesai(t, lk, s, "B20")
	tolak := func(rajal.Encounter) bool { return false }
	if _, err := s.TambahAddendum(addendumUji(vid), dokterUji, tolak); !errors.Is(err, rajal.ErrAddendumTidakBerhak) {
		t.Fatalf("tak berhak = %v, want ErrAddendumTidakBerhak", err)
	}
	if strings.Contains(strings.ToLower(rajal.ErrAddendumTidakBerhak.Error()), "hiv") {
		t.Error("pesan penolakan menyebut HIV")
	}
	if n := len(s.Addenda(vid)); n != 0 {
		t.Fatalf("tersimpan %d addendum", n)
	}
	if _, err := s.TambahAddendum(addendumUji(vid), dokterUji, func(rajal.Encounter) bool { return true }); err != nil {
		t.Errorf("berhak ditolak: %v", err)
	}
	// Kunjungan non-HIV: penjaga tidak berlaku.
	v2 := kunjunganSelesai(t, lk, s, "J06.9")
	if _, err := s.TambahAddendum(addendumUji(v2), dokterUji, tolak); err != nil {
		t.Errorf("kunjungan non-HIV ditolak: %v", err)
	}
}

func TestAddendumJejakTanpaIsi(t *testing.T) {
	lk, s := stores(t)
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	a := addendumUji(vid)
	a.Alasan, a.Isi = "RAHASIA-ALASAN-J06.9", "RAHASIA-ISI-92000892 RM-100008"
	if _, err := s.TambahAddendum(a, dokterUji, nil); err != nil {
		t.Fatal(err)
	}
	var ada bool
	for _, e := range lk.Jejak("pkm-mantangai", 200) {
		if strings.Contains(e.Aksi+e.Target, "RAHASIA") || audit.Samarkan(e.Aksi) != e.Aksi || audit.Samarkan(e.Target) != e.Target {
			t.Errorf("entri jejak memuat isi: aksi=%q target=%q", e.Aksi, e.Target)
		}
		if e.Aksi == "CREATE addendum" {
			ada = true
			if e.Target != vid {
				t.Errorf("target = %q, want %q", e.Target, vid)
			}
		}
	}
	if !ada {
		t.Error("tidak ada entri CREATE addendum")
	}
}

// memAddendum adalah penyimpan uji untuk pemeriksaan sekaligus addendum. Antarmuka PenyimpanAddendum hanya punya
// operasi tambah dan baca, jadi tidak ada jalan mengubah atau menghapus lewat Store.
type memAddendum struct {
	memPeriksa
	mu           sync.Mutex
	isiAdd       []rajal.Addendum
	gagal        bool
	gagalSetelah bool
}

func (m *memAddendum) TambahAddendum(_ context.Context, a rajal.Addendum, _ time.Time) (rajal.Addendum, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gagal {
		return rajal.Addendum{}, false, errors.New("database mati (uji)")
	}
	for _, x := range m.isiAdd { // UNIQUE (encounter_id, token_formulir) + ON CONFLICT DO NOTHING
		if x.VID == a.VID && x.Token == a.Token {
			return x, false, nil
		}
	}
	a.ID = int64(len(m.isiAdd)) + 100
	m.isiAdd = append(m.isiAdd, a)
	if m.gagalSetelah { // baris sudah tersimpan tetapi jawabannya hilang (timeout): Store melihat galat
		return rajal.Addendum{}, false, errors.New("timeout setelah tersimpan (uji)")
	}
	return a, true, nil
}

func (m *memAddendum) baris() []rajal.Addendum {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]rajal.Addendum(nil), m.isiAdd...)
}

func (m *memAddendum) MuatAddendum(context.Context, time.Time) ([]rajal.Addendum, error) {
	return m.baris(), nil
}

func TestAddendumTulisDuluDanMuatUlang(t *testing.T) {
	lk, s := stores(t)
	m := &memAddendum{memPeriksa: memPeriksa{isi: map[string]rajal.Encounter{}}}
	if err := s.PakaiPenyimpan(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	vid := kunjunganSelesai(t, lk, s, "J06.9")

	m.gagal = true
	if _, err := s.TambahAddendum(addendumUji(vid), dokterUji, nil); err == nil {
		t.Fatal("addendum harus gagal bila penyimpanan gagal")
	}
	if n := len(s.Addenda(vid)); n != 0 {
		t.Errorf("addendum masuk memori padahal tidak tersimpan: %d", n)
	}
	m.gagal = false
	a, err := s.TambahAddendum(addendumUji(vid), dokterUji, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != 100 {
		t.Errorf("ID dari penyimpan = %d, want 100", a.ID)
	}

	s2 := rajal.NewStore(lk, s.Cat)
	if err := s2.PakaiPenyimpan(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	got := s2.Addenda(vid)
	if len(got) != 1 || got[0].Isi != a.Isi || !got[0].Sah() {
		t.Fatalf("addendum termuat ulang = %+v", got)
	}
	// ID berikutnya melanjutkan, tidak menimpa.
	b, err := s2.TambahAddendum(addendumUji(vid), dokterUji, nil)
	if err != nil || b.ID <= got[0].ID {
		t.Errorf("addendum berikutnya = %+v, %v", b, err)
	}
}

// TestPenyimpanAddendumHanyaTambahDanBaca: antarmuka penyimpan tidak punya operasi ubah atau hapus.
func TestPenyimpanAddendumHanyaTambahDanBaca(t *testing.T) {
	typ := reflect.TypeFor[rajal.PenyimpanAddendum]()
	var nama []string
	for i := range typ.NumMethod() {
		nama = append(nama, typ.Method(i).Name)
	}
	if fmt.Sprint(nama) != "[MuatAddendum TambahAddendum]" {
		t.Errorf("metode PenyimpanAddendum = %v", nama)
	}
	st := reflect.TypeFor[*rajal.Store]()
	for i := range st.NumMethod() {
		n := strings.ToLower(st.Method(i).Name)
		if strings.Contains(n, "addend") && (strings.Contains(n, "ubah") || strings.Contains(n, "hapus") || strings.Contains(n, "batal")) {
			t.Errorf("Store punya metode pengubah addendum: %s", st.Method(i).Name)
		}
	}
}

// TestMigrasiAddendumAppendOnly menjaga migrasi tanpa database: trigger menolak UPDATE, DELETE, dan TRUNCATE.
func TestMigrasiAddendumAppendOnly(t *testing.T) {
	b, err := rmekapuas.Assets.ReadFile("db/migrations/00042_addendum_rekam_medis.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	for _, want := range []string{"BEFORE UPDATE ON medical_record_amendments", "BEFORE DELETE ON medical_record_amendments",
		"BEFORE TRUNCATE ON medical_record_amendments", "visited_at", "char_length(btrim(alasan)) BETWEEN 1 AND 500",
		"token_formulir text NOT NULL", "UNIQUE (encounter_id, token_formulir)", "medical_record_amendments_pasien_id_visited_at",
		"medical_record_amendments_visited_at"} {
		if !strings.Contains(sql, want) {
			t.Errorf("migrasi tanpa %q", want)
		}
	}
}

// TestPostgresAddendum: addendum tersimpan dan terbaca utuh; database menolak UPDATE, DELETE, TRUNCATE, dan isian tak sah.
func TestPostgresAddendum(t *testing.T) {
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	lk, s := stores(t)
	if err := lk.PakaiPenyimpan(ctx, &loket.Postgres{Pool: pool}, true); err != nil {
		t.Fatal(err)
	}
	pg := &rajal.Postgres{Pool: pool}
	if err := s.PakaiPenyimpan(ctx, pg); err != nil {
		t.Fatal(err)
	}
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	a, err := s.TambahAddendum(addendumUji(vid), dokterUji, nil)
	if err != nil {
		t.Fatal(err)
	}

	s2 := rajal.NewStore(lk, s.Cat)
	if err := s2.PakaiPenyimpan(ctx, pg); err != nil {
		t.Fatal(err)
	}
	got := s2.Addenda(vid)
	if len(got) != 1 || got[0].ID != a.ID || got[0].Isi != a.Isi || got[0].Peran != "dokter" || !got[0].Sah() {
		t.Fatalf("addendum terbaca = %+v, want %+v", got, a)
	}
	arsip, err := pg.RiwayatLama(ctx, "P-0008", time.Now().AddDate(-1, 0, 0), time.Now().Add(time.Hour), 50)
	if err != nil {
		t.Fatal(err)
	}
	var diArsip bool
	for _, k := range arsip {
		if k.K.ID == vid && len(k.Addenda) == 1 && k.Addenda[0].Isi == a.Isi {
			diArsip = true
		}
	}
	if !diArsip {
		t.Error("addendum tidak ikut dalam arsip rekam medis")
	}

	for nama, q := range map[string]string{
		"UPDATE":   "UPDATE medical_record_amendments SET isi = 'diubah' WHERE encounter_id = '" + vid + "'",
		"DELETE":   "DELETE FROM medical_record_amendments WHERE encounter_id = '" + vid + "'",
		"TRUNCATE": "TRUNCATE medical_record_amendments",
	} {
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Errorf("database harus menolak %s addendum", nama)
		}
	}
	// Token formulir unik: kiriman ulang dengan token sama tidak menambah baris dan mengembalikan baris yang ada.
	ulang := addendumUji(vid)
	ulang.Token = rajal.BaruTokenAddendum()
	b1, err := s.TambahAddendum(ulang, dokterUji, nil)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := s.TambahAddendum(ulang, dokterUji, nil)
	if err != nil || b2.ID != b1.ID {
		t.Fatalf("kiriman ulang token sama = %+v, %v; want ID %d", b2, err, b1.ID)
	}
	sama := b1
	sama.Waktu, sama.Isi = time.Now(), "isi lain, token sama"
	g, baru, err := pg.TambahAddendum(ctx, sama, time.Now())
	if err == nil && (baru || g.ID != b1.ID) {
		t.Errorf("token sama pada penyimpan = %+v baru=%v", g, baru)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM medical_record_amendments WHERE encounter_id = $1", vid).Scan(&n); err != nil || n != 2 {
		t.Errorf("baris addendum = %d (%v), want 2 (satu per token)", n, err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO medical_record_amendments (encounter_id, visited_at, facility_id, pasien_id, dibuat_oleh, nama, peran, waktu, alasan, isi, ttd_metode, ttd_sidik, token_formulir) VALUES ($1, now(), 'u', 'p', 'u', 'n', 'r', now(), 'a', 'i', 'PIN', 's', 'pendek')", vid); err == nil {
		t.Error("database harus menolak token formulir pendek")
	}
	bad := a
	bad.Token = rajal.BaruTokenAddendum()
	bad.Alasan = "  "
	if _, _, err := pg.TambahAddendum(ctx, bad, time.Now()); err == nil {
		t.Error("database harus menolak alasan kosong")
	}
	bad = a
	bad.Token = rajal.BaruTokenAddendum()
	bad.Bagian = "fisik"
	if _, _, err := pg.TambahAddendum(ctx, bad, time.Now()); err == nil {
		t.Error("database harus menolak bagian tidak baku")
	}
	if n := len(s2.Addenda(vid)); n != 1 {
		t.Errorf("jumlah addendum = %d, want 1", n)
	}
}

// TestAddendumKirimUlangTokenSama: kirim ganda (klik ganda, atau coba lagi setelah 503) dengan token yang sama
// menghasilkan satu baris, di memori saja maupun dengan penyimpan; token berbeda menghasilkan baris baru.
func TestAddendumKirimUlangTokenSama(t *testing.T) {
	t.Run("memori", func(t *testing.T) {
		lk, s := stores(t)
		vid := kunjunganSelesai(t, lk, s, "J06.9")
		a := addendumUji(vid)
		a.Token = rajal.BaruTokenAddendum()
		x, err := s.TambahAddendum(a, dokterUji, nil)
		if err != nil {
			t.Fatal(err)
		}
		y, err := s.TambahAddendum(a, dokterUji, nil)
		if err != nil || y.ID != x.ID {
			t.Fatalf("kiriman ulang = %+v, %v; want ID %d", y, err, x.ID)
		}
		if n := len(s.Addenda(vid)); n != 1 {
			t.Errorf("addendum = %d, want 1", n)
		}
		a.Token = rajal.BaruTokenAddendum()
		if _, err := s.TambahAddendum(a, dokterUji, nil); err != nil || len(s.Addenda(vid)) != 2 {
			t.Errorf("token baru harus menambah baris: %v", err)
		}
	})
	t.Run("penyimpan", func(t *testing.T) {
		lk, s := stores(t)
		m := &memAddendum{memPeriksa: memPeriksa{isi: map[string]rajal.Encounter{}}}
		if err := s.PakaiPenyimpan(context.Background(), m); err != nil {
			t.Fatal(err)
		}
		vid := kunjunganSelesai(t, lk, s, "J06.9")
		a := addendumUji(vid)
		a.Token = rajal.BaruTokenAddendum()
		for range 3 {
			if _, err := s.TambahAddendum(a, dokterUji, nil); err != nil {
				t.Fatal(err)
			}
		}
		if n, k := len(m.baris()), len(s.Addenda(vid)); n != 1 || k != 1 {
			t.Errorf("baris database = %d, memori = %d; want 1 dan 1", n, k)
		}
	})
	t.Run("timeout setelah tersimpan", func(t *testing.T) {
		lk, s := stores(t)
		m := &memAddendum{memPeriksa: memPeriksa{isi: map[string]rajal.Encounter{}}}
		if err := s.PakaiPenyimpan(context.Background(), m); err != nil {
			t.Fatal(err)
		}
		vid := kunjunganSelesai(t, lk, s, "J06.9")
		a := addendumUji(vid)
		a.Token = rajal.BaruTokenAddendum()
		m.gagalSetelah = true
		if _, err := s.TambahAddendum(a, dokterUji, nil); err == nil {
			t.Fatal("galat penyimpan harus sampai ke pemanggil")
		}
		if len(s.Addenda(vid)) != 0 || len(m.baris()) != 1 {
			t.Fatalf("setelah timeout: memori %d, database %d; want 0 dan 1", len(s.Addenda(vid)), len(m.baris()))
		}
		m.gagalSetelah = false // petugas menekan Simpan lagi dengan formulir yang sama
		if _, err := s.TambahAddendum(a, dokterUji, nil); err != nil {
			t.Fatal(err)
		}
		if len(m.baris()) != 1 || len(s.Addenda(vid)) != 1 {
			t.Errorf("setelah coba lagi: database %d, memori %d; want 1 dan 1", len(m.baris()), len(s.Addenda(vid)))
		}
		// Jejak CREATE tertulis tepat sekali, walau kiriman pertama tidak sempat mencatatnya.
		hitung := func() int {
			n := 0
			for _, e := range lk.Jejak("pkm-mantangai", 500) {
				if e.Aksi == "CREATE addendum" && e.Target == vid {
					n++
				}
			}
			return n
		}
		if n := hitung(); n != 1 {
			t.Errorf("jejak CREATE addendum = %d setelah coba lagi, want 1", n)
		}
		if _, err := s.TambahAddendum(a, dokterUji, nil); err != nil {
			t.Fatal(err)
		}
		if n := hitung(); n != 1 {
			t.Errorf("jejak CREATE addendum = %d setelah kiriman ketiga, want tetap 1", n)
		}
	})
}

// lambatAddendum menahan penulisan database sampai dilepas, untuk membuktikan Store tidak terkunci selama I/O.
type lambatAddendum struct {
	memAddendum
	masuk chan struct{}
	lepas chan struct{}
}

func (l *lambatAddendum) TambahAddendum(ctx context.Context, a rajal.Addendum, v time.Time) (rajal.Addendum, bool, error) {
	l.masuk <- struct{}{}
	<-l.lepas
	return l.memAddendum.TambahAddendum(ctx, a, v)
}

// TestAddendumKonkurenTanpaKunciSelamaDB: dua addendum bersamaan pada DB yang lambat keduanya tersimpan (ID berbeda,
// urut ID di memori), dan Store tetap melayani baca selagi INSERT berjalan. Dijalankan di bawah -race.
func TestAddendumKonkurenTanpaKunciSelamaDB(t *testing.T) {
	lk, s := stores(t)
	l := &lambatAddendum{memAddendum: memAddendum{memPeriksa: memPeriksa{isi: map[string]rajal.Encounter{}}},
		masuk: make(chan struct{}, 2), lepas: make(chan struct{})}
	if err := s.PakaiPenyimpan(context.Background(), l); err != nil {
		t.Fatal(err)
	}
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	var wg sync.WaitGroup
	hasil := make([]rajal.Addendum, 2)
	galat := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a := addendumUji(vid)
			a.Token = rajal.BaruTokenAddendum()
			a.Isi = fmt.Sprintf("Catatan %d", i)
			hasil[i], galat[i] = s.TambahAddendum(a, dokterUji, nil)
		}()
	}
	<-l.masuk
	<-l.masuk // keduanya sudah di dalam penulisan database
	selesai := make(chan struct{})
	go func() {
		_ = s.Get(vid)
		_ = s.Addenda(vid)
		close(selesai)
	}()
	select {
	case <-selesai:
	case <-time.After(5 * time.Second):
		t.Fatal("Store terkunci selama penulisan database addendum")
	}
	close(l.lepas)
	wg.Wait()
	for i, err := range galat {
		if err != nil {
			t.Fatalf("addendum %d: %v", i, err)
		}
	}
	daftar := s.Addenda(vid)
	if len(daftar) != 2 || daftar[0].ID >= daftar[1].ID || hasil[0].ID == hasil[1].ID {
		t.Fatalf("addendum = %+v", daftar)
	}
	if n := len(l.baris()); n != 2 {
		t.Errorf("baris database = %d, want 2", n)
	}
}

// TestAddendumBatasRuneMultibita: batas 500 dan 4000 dihitung dalam karakter (rune), bukan byte.
func TestAddendumBatasRuneMultibita(t *testing.T) {
	for _, r := range []string{"é", "界", "😀"} { // 2, 3, dan 4 byte
		ok := rajal.FormAddendum{Alasan: strings.Repeat(r, rajal.MaksAlasanAddendum), Isi: strings.Repeat(r, rajal.MaksIsiAddendum)}
		if err := rajal.ValidasiAddendum(ok); len(err) != 0 {
			t.Errorf("%q: tepat di batas harus sah: %v", r, err)
		}
		lebih := rajal.FormAddendum{Alasan: strings.Repeat(r, rajal.MaksAlasanAddendum+1), Isi: strings.Repeat(r, rajal.MaksIsiAddendum+1)}
		err := rajal.ValidasiAddendum(lebih)
		if err["alasan"] == "" || err["isi"] == "" {
			t.Errorf("%q: satu karakter lebih harus ditolak: %v", r, err)
		}
	}
	lk, s := stores(t)
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	a := addendumUji(vid)
	a.Alasan, a.Isi = strings.Repeat("界", rajal.MaksAlasanAddendum), strings.Repeat("😀", rajal.MaksIsiAddendum)
	got, err := s.TambahAddendum(a, dokterUji, nil)
	if err != nil || !got.Sah() || got.Isi != a.Isi {
		t.Errorf("addendum tepat di batas = %v, sah=%v", err, got.Sah())
	}
}

// TestAddendumKarakterBidiDanLebarNol: karakter pengatur arah dan lebar nol ditolak per kolom; sekitarnya masih sah.
func TestAddendumKarakterBidiDanLebarNol(t *testing.T) {
	var kasus []rune
	for r := rune(0x202A); r <= 0x202E; r++ {
		kasus = append(kasus, r)
	}
	for r := rune(0x2066); r <= 0x2069; r++ {
		kasus = append(kasus, r)
	}
	for r := rune(0x200B); r <= 0x200F; r++ {
		kasus = append(kasus, r)
	}
	kasus = append(kasus, 0xFEFF)
	for _, r := range kasus {
		x := "ab" + string(r) + "cd"
		err := rajal.ValidasiAddendum(rajal.FormAddendum{Alasan: x, Isi: "isi sah"})
		if err["alasan"] == "" || err["isi"] != "" {
			t.Errorf("U+%04X di alasan: %v", r, err)
		}
		err = rajal.ValidasiAddendum(rajal.FormAddendum{Alasan: "alasan sah", Isi: x})
		if err["isi"] == "" || err["alasan"] != "" {
			t.Errorf("U+%04X di isi: %v", r, err)
		}
	}
	for _, r := range []rune{0x2029, 0x2010, 0x2070, 0x00AD} { // di luar rentang yang diminta
		if err := rajal.ValidasiAddendum(rajal.FormAddendum{Alasan: "a" + string(r), Isi: "b"}); len(err) != 0 {
			t.Errorf("U+%04X tidak boleh ditolak: %v", r, err)
		}
	}
	lk, s := stores(t)
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	a := addendumUji(vid)
	a.Isi = "normal\u202Eterbalik"
	var g *rajal.GalatBagian
	if _, err := s.TambahAddendum(a, dokterUji, nil); !errors.As(err, &g) || g.Err["isi"] == "" {
		t.Errorf("Store menerima bidi: %v", err)
	}
}

// TestSidikAddendumCakupan: nama, peran, unit, metode tanda tangan, dan isi masuk sidik; perubahan salah satunya membuat Sah() salah.
func TestSidikAddendumCakupan(t *testing.T) {
	lk, s := stores(t)
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	a, err := s.TambahAddendum(addendumUji(vid), dokterUji, nil)
	if err != nil || !a.Sah() {
		t.Fatalf("addendum = %+v, %v", a, err)
	}
	ubah := map[string]func(*rajal.Addendum){
		"nama":   func(x *rajal.Addendum) { x.Nama = "dr. Lain" },
		"peran":  func(x *rajal.Addendum) { x.Peran = "perawat" },
		"unit":   func(x *rajal.Addendum) { x.Unit = "pkm-palingkau" },
		"metode": func(x *rajal.Addendum) { x.Metode = rajal.MetodeTanpaPIN },
		"isi":    func(x *rajal.Addendum) { x.Isi += "!" },
		"user":   func(x *rajal.Addendum) { x.UserID = "u-lain" },
		"waktu":  func(x *rajal.Addendum) { x.Waktu = x.Waktu.Add(time.Second) },
	}
	for nama, f := range ubah {
		x := a
		f(&x)
		if x.Sah() {
			t.Errorf("perubahan %s tidak terdeteksi sidik", nama)
		}
	}
}

// TestPakaiPenyimpanGagalMuatAddendumTanpaPasangSebagian: bila addendum gagal dimuat, PakaiPenyimpan mengembalikan galat
// (main menghentikan start) dan Store tidak terpasang sebagian: tidak ada penyimpan, pemeriksaan tidak termuat.
func TestPakaiPenyimpanGagalMuatAddendumTanpaPasangSebagian(t *testing.T) {
	lk, s := stores(t)
	vid := kunjunganSelesai(t, lk, s, "J06.9")
	enc := s.Get(vid)
	m := &gagalMuatAdd{memAddendum: memAddendum{memPeriksa: memPeriksa{isi: map[string]rajal.Encounter{vid: enc}}}}
	if err := s.PakaiPenyimpan(context.Background(), m); err == nil {
		t.Fatal("PakaiPenyimpan harus gagal bila addendum tidak termuat")
	}
	// Tanpa penyimpan terpasang: tulis pemeriksaan tidak menyentuh m.
	n := len(m.isi)
	_, _ = s.TambahAddendum(addendumUji(vid), dokterUji, nil)
	if len(m.baris()) != 0 || len(m.isi) != n {
		t.Error("Store terpasang sebagian ke penyimpan yang gagal")
	}
}

type gagalMuatAdd struct{ memAddendum }

func (g *gagalMuatAdd) MuatAddendum(context.Context, time.Time) ([]rajal.Addendum, error) {
	return nil, errors.New("tabel addendum tidak terbaca (uji)")
}
