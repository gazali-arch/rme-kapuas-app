package rajal_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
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
	isiAdd []rajal.Addendum
	gagal  bool
}

func (m *memAddendum) TambahAddendum(_ context.Context, a rajal.Addendum, _ time.Time) (int64, error) {
	if m.gagal {
		return 0, errors.New("database mati (uji)")
	}
	a.ID = int64(len(m.isiAdd)) + 100
	m.isiAdd = append(m.isiAdd, a)
	return a.ID, nil
}

func (m *memAddendum) MuatAddendum(context.Context, time.Time) ([]rajal.Addendum, error) {
	return append([]rajal.Addendum(nil), m.isiAdd...), nil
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
		"BEFORE TRUNCATE ON medical_record_amendments", "visited_at", "char_length(btrim(alasan)) BETWEEN 1 AND 500"} {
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
	bad := a
	bad.Alasan = "  "
	if _, err := pg.TambahAddendum(ctx, bad, time.Now()); err == nil {
		t.Error("database harus menolak alasan kosong")
	}
	bad = a
	bad.Bagian = "fisik"
	if _, err := pg.TambahAddendum(ctx, bad, time.Now()); err == nil {
		t.Error("database harus menolak bagian tidak baku")
	}
	if n := len(s2.Addenda(vid)); n != 1 {
		t.Errorf("jumlah addendum = %d, want 1", n)
	}
}
