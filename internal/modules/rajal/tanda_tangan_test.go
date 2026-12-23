package rajal

import (
	"encoding/json"
	"testing"
	"time"
)

// Sidik isi tetap sama setelah pemeriksaan disimpan sebagai jsonb lalu dimuat ulang, dan berubah bila isi diubah.
func TestSidikIsiTahanSimpanMuatDanDeteksiUbah(t *testing.T) {
	e := Encounter{VID: "V-0001", Fields: map[string]string{"keluhan_utama": "Batuk", "td_sis": "120"}, Multi: map[string][]string{},
		Dx: []Dx{{Kode: "J06.9", Display: "ISPA"}}, Resep: []Resep{}, Selesai: true,
		SelesaiAt: time.Date(2026, 12, 12, 3, 4, 5, 123456000, time.FixedZone("WIB", 7*3600))}
	ttd := TandaTangan{Nama: "dr. Contoh A", PasienID: "P-0001"}
	ttd.Sidik = SidikIsi(e, ttd.PasienID)
	e.TTD = &ttd
	if !TTDSah(e) {
		t.Fatal("tanda tangan baru harus sah")
	}
	b, err := json.Marshal(isi{e.Fields, e.Multi, e.Dx, e.Resep, nil, nil, e.TTD, e.Tindakan, e.PemeriksaID})
	if err != nil {
		t.Fatal(err)
	}
	var x isi
	if err := json.Unmarshal(b, &x); err != nil {
		t.Fatal(err)
	}
	muat := Encounter{VID: e.VID, Fields: x.Fields, Multi: x.Multi, Dx: x.Dx, Resep: x.Resep, Selesai: true,
		SelesaiAt: e.SelesaiAt.UTC(), TTD: x.TTD}
	if !TTDSah(muat) {
		t.Error("tanda tangan harus tetap sah setelah simpan dan muat ulang")
	}
	for nama, ubah := range map[string]func(*Encounter){
		"isian":     func(e *Encounter) { e.Fields["keluhan_utama"] = "Demam" },
		"diagnosis": func(e *Encounter) { e.Dx = append(e.Dx, Dx{Kode: "R50.9"}) },
		"waktu":     func(e *Encounter) { e.SelesaiAt = e.SelesaiAt.Add(time.Second) },
		"pasien":    func(e *Encounter) { t := *e.TTD; t.PasienID = "P-0002"; e.TTD = &t },
	} {
		c := salinEnc(&muat)
		ubah(&c)
		if TTDSah(c) {
			t.Errorf("perubahan %s setelah ditandatangani harus terdeteksi", nama)
		}
	}
	if TTDSah(Encounter{}) {
		t.Error("tanpa tanda tangan tidak sah")
	}
}
