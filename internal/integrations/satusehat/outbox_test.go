package satusehat_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/satusehat"
)

type pengirimUji struct {
	hasil []error
	n     int
}

func (p *pengirimUji) Kirim(context.Context, satusehat.Pekerjaan) error {
	i := p.n
	p.n++
	if i < len(p.hasil) {
		return p.hasil[i]
	}
	return nil
}

func storeUji(t *testing.T) (*satusehat.Store, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	s := satusehat.NewStore(func() time.Time { return now })
	return s, &now
}

// TestOutboxIdempoten: kunci yang sama tidak membuat pekerjaan kedua.
func TestOutboxIdempoten(t *testing.T) {
	s, _ := storeUji(t)
	ctx := context.Background()
	a, baru, err := s.Enqueue(ctx, "pkm-a", satusehat.JenisEncounterRanap, "ranap:R-1:pulang", "R-1", []byte(`{}`), nil)
	if err != nil || !baru || a.Status != satusehat.StatusMenunggu || a.Terminologi != satusehat.VersiTerminologi {
		t.Fatalf("enqueue pertama = %+v baru %v err %v", a, baru, err)
	}
	b, baru, err := s.Enqueue(ctx, "pkm-a", satusehat.JenisEncounterRanap, "ranap:R-1:pulang", "R-1", []byte(`{"x":1}`), nil)
	if err != nil || baru || b.ID != a.ID {
		t.Errorf("enqueue kedua harus mengembalikan pekerjaan lama: %+v baru %v", b, baru)
	}
	if len(s.Daftar("pkm-a")) != 1 || len(s.Daftar("pkm-b")) != 0 {
		t.Error("daftar harus terpisah per unit")
	}
}

// TestOutboxTanpaPengirim: tanpa kredensial pekerjaan menunggu konfigurasi, tidak dihitung gagal, dan diperiksa ulang
// setelah jeda.
func TestOutboxTanpaPengirim(t *testing.T) {
	s, now := storeUji(t)
	ctx := context.Background()
	p, _, _ := s.Enqueue(ctx, "pkm-a", "J", "k1", "R-1", []byte(`{}`), nil)
	if n := s.Proses(ctx); n != 1 {
		t.Fatalf("diproses = %d", n)
	}
	x, _ := s.Ambil(p.ID)
	if x.Status != satusehat.StatusMenungguKonfigurasi || x.Percobaan != 0 {
		t.Errorf("status = %s percobaan %d", x.Status, x.Percobaan)
	}
	if n := s.Proses(ctx); n != 0 {
		t.Errorf("sebelum jeda tidak boleh diproses lagi, dapat %d", n)
	}
	*now = now.Add(6 * time.Minute)
	if n := s.Proses(ctx); n != 1 {
		t.Errorf("setelah jeda harus diperiksa lagi, dapat %d", n)
	}
}

// TestOutboxCobaUlang: galat sementara dicoba ulang dengan jeda bertambah dan akhirnya berhasil; penolakan data tiga kali
// menjadi DEAD_LETTER dan dapat dikirim ulang manual hanya untuk unit pemilik.
func TestOutboxCobaUlang(t *testing.T) {
	s, now := storeUji(t)
	ctx := context.Background()
	pu := &pengirimUji{hasil: []error{errors.New("timeout"), errors.New("HTTP 503"), nil}}
	s.Pengirim = pu
	p, _, _ := s.Enqueue(ctx, "pkm-a", "J", "k1", "R-1", []byte(`{}`), nil)
	s.Proses(ctx)
	x, _ := s.Ambil(p.ID)
	if x.Status != satusehat.StatusGagalSementara || x.Percobaan != 1 || !x.Berikut.Equal(now.Add(time.Minute)) {
		t.Fatalf("setelah gagal pertama = %s percobaan %d berikut %v", x.Status, x.Percobaan, x.Berikut)
	}
	*now = now.Add(time.Minute)
	s.Proses(ctx)
	x, _ = s.Ambil(p.ID)
	if x.Percobaan != 2 || !x.Berikut.Equal(now.Add(2*time.Minute)) {
		t.Errorf("jeda kedua harus 2 menit: percobaan %d berikut %v", x.Percobaan, x.Berikut)
	}
	*now = now.Add(2 * time.Minute)
	s.Proses(ctx)
	if x, _ = s.Ambil(p.ID); x.Status != satusehat.StatusBerhasil || x.Galat != "" {
		t.Errorf("setelah berhasil = %s galat %q", x.Status, x.Galat)
	}

	s.Pengirim = &pengirimUji{hasil: []error{&satusehat.ErrDitolak{Rincian: "NIK tidak valid"}, &satusehat.ErrDitolak{Rincian: "NIK tidak valid"}, &satusehat.ErrDitolak{Rincian: "NIK tidak valid"}}}
	d, _, _ := s.Enqueue(ctx, "pkm-a", "J", "k2", "R-2", []byte(`{}`), nil)
	for i := 0; i < 3; i++ {
		*now = now.Add(time.Hour)
		s.Proses(ctx)
	}
	x, _ = s.Ambil(d.ID)
	if x.Status != satusehat.StatusDeadLetter || x.Percobaan != satusehat.BatasPenolakan || !strings.Contains(x.Galat, "NIK tidak valid") {
		t.Fatalf("setelah tiga penolakan = %s percobaan %d galat %q", x.Status, x.Percobaan, x.Galat)
	}
	*now = now.Add(24 * time.Hour)
	if n := s.Proses(ctx); n != 0 {
		t.Errorf("DEAD_LETTER tidak boleh diproses otomatis, dapat %d", n)
	}
	if err := s.Ulang(ctx, d.ID, "pkm-lain"); !errors.Is(err, satusehat.ErrTidakAda) {
		t.Errorf("kirim ulang unit lain = %v", err)
	}
	if err := s.Ulang(ctx, p.ID, "pkm-a"); !errors.Is(err, satusehat.ErrBukanDeadLetter) {
		t.Errorf("kirim ulang pekerjaan berhasil = %v", err)
	}
	if err := s.Ulang(ctx, d.ID, "pkm-a"); err != nil {
		t.Fatal(err)
	}
	if x, _ = s.Ambil(d.ID); x.Status != satusehat.StatusMenunggu || x.Percobaan != 0 || x.Galat != "" {
		t.Errorf("setelah kirim ulang = %+v", x)
	}
	if r := s.Ringkas("pkm-a"); r[satusehat.StatusBerhasil] != 1 || r[satusehat.StatusMenunggu] != 1 {
		t.Errorf("ringkasan = %v", r)
	}
}

// TestEncounterRanap: Bundle transaction memuat Encounter IMP selesai dengan diagnosis pulang DD, durasi hari,
// kelas, disposisi pulang, dan referensi urn:uuid yang konsisten; kekurangan data dicatat sebagai peringatan.
func TestEncounterRanap(t *testing.T) {
	masuk := time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC)
	in := satusehat.MasukanRanap{RawatID: "R-0001", NIK: "9999000000000001", NamaPasien: "Siti Aminah Dummy", DPJP: "dr. Contoh A", Masuk: masuk, Pulang: masuk.Add(72 * time.Hour),
		Hari: 3, Kelas: "3", Bed: "U-1", Dx: []satusehat.Dx{{Kode: "A09", Display: "Diarrhoea and gastroenteritis"}, {Kode: "E86", Display: "Volume depletion"}}, CaraPulang: "SEMBUH", Keterangan: "Baik. Kontrol 3 hari"}
	b, peringatan, err := satusehat.EncounterRanap(in)
	if err != nil {
		t.Fatal(err)
	}
	var bundle struct {
		ResourceType string `json:"resourceType"`
		Type         string `json:"type"`
		Entry        []struct {
			FullURL  string         `json:"fullUrl"`
			Resource map[string]any `json:"resource"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(b, &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.ResourceType != "Bundle" || bundle.Type != "transaction" || len(bundle.Entry) != 3 {
		t.Fatalf("bundle = %s %s entri %d", bundle.ResourceType, bundle.Type, len(bundle.Entry))
	}
	enc := bundle.Entry[0].Resource
	if enc["resourceType"] != "Encounter" || enc["status"] != "finished" {
		t.Errorf("encounter = %v", enc["resourceType"])
	}
	if cls := enc["class"].(map[string]any); cls["code"] != "IMP" {
		t.Errorf("class = %v", cls)
	}
	if ln := enc["length"].(map[string]any); ln["value"].(float64) != 3 || ln["code"] != "d" {
		t.Errorf("length = %v", ln)
	}
	dg := enc["diagnosis"].([]any)
	if len(dg) != 2 {
		t.Fatalf("diagnosis = %d", len(dg))
	}
	for i, x := range dg {
		d := x.(map[string]any)
		ref := d["condition"].(map[string]any)["reference"].(string)
		if ref != bundle.Entry[i+1].FullURL || d["rank"].(float64) != float64(i+1) {
			t.Errorf("diagnosis %d: ref %s rank %v, fullUrl %s", i, ref, d["rank"], bundle.Entry[i+1].FullURL)
		}
		if use := d["use"].(map[string]any)["coding"].([]any)[0].(map[string]any); use["code"] != "DD" {
			t.Errorf("use = %v", use)
		}
	}
	if hp := enc["hospitalization"].(map[string]any)["dischargeDisposition"].(map[string]any); hp["coding"].([]any)[0].(map[string]any)["code"] != "home" || hp["text"] != "Baik. Kontrol 3 hari" {
		t.Errorf("disposisi = %v", hp)
	}
	if !strings.Contains(string(b), `"locationServiceClass-Inpatient"`) || !strings.Contains(string(b), `"Kelas 3"`) {
		t.Error("kelas perawatan harus tercatat sebagai ServiceClass rawat inap")
	}
	semua := strings.Join(peringatan, "|")
	for _, want := range []string{"Organization", "IHS pasien", "IHS dokter", "Location", "ServiceRequest"} {
		if !strings.Contains(semua, want) {
			t.Errorf("peringatan tanpa %q: %v", want, peringatan)
		}
	}
	b2, _, _ := satusehat.EncounterRanap(in)
	if string(b) != string(b2) {
		t.Error("payload harus deterministik untuk masukan yang sama")
	}
	in.OrgID, in.CaraPulang, in.Kelas = "10000001", "MENINGGAL", "VIP"
	b3, w3, _ := satusehat.EncounterRanap(in)
	if strings.Contains(string(b3), "{{Org_id}}") || !strings.Contains(string(b3), `"exp"`) || !strings.Contains(strings.Join(w3, "|"), "kelas perawatan") {
		t.Errorf("org terisi, meninggal = exp, kelas tak dikenal diperingatkan: %v", w3)
	}
}
