package dokumen

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
)

func pasienKWR() loket.Pasien {
	return loket.Pasien{ID: "P-0042", NIK: "6203010101010001", Nama: "Budi Santoso Dummy", NoRM: "RM-0042"}
}

func tagihanKWR(now time.Time) (tagihan.RawatRingkas, tagihan.Tagihan) {
	items := []tagihan.Item{
		{Kode: "E.1", Uraian: "Pelayanan Administrasi Rawat Inap", Qty: 1, Tarif: 25000, Jumlah: 25000, Asal: tagihan.AsalOtomatis},
		{Kode: "E.2", Uraian: "Tarif Rawat Inap", Qty: 3, Tarif: 75000, Jumlah: 225000, Asal: tagihan.AsalOtomatis},
		{Kode: "P.1", Uraian: "Obat Paket I", Qty: 1, Tarif: 15000, Jumlah: 15000, Asal: tagihan.AsalObat, Ref: "O1"},
	}
	return tagihan.RawatRingkas{ID: "R-0001", Bed: "U-1", Masuk: now.AddDate(0, 0, -3), Pulang: now, Hari: 3},
		tagihan.Tagihan{RawatID: "R-0001", Unit: "pkm-uji", PasienID: "P-0042", Status: tagihan.StatusLunas, Items: items, Total: 265000,
			Metode: "Tunai", NomorKuitansi: "KWR/UJI/2027/03/0001", Dibayar: now}
}

// Data registri KWR: nama hanya tersamar; tanpa NIK, ID pasien, rincian, atau alasan bebas; kode 22 karakter dari HMAC.
func TestPenerbitKuitansiRanapBebasPII(t *testing.T) {
	pen := NewPenanda([]byte("kunci-uji-kuitansi-ranap-32-byte"))
	p, u := pasienKWR(), loket.Unit{ID: "pkm-uji", Nama: "Puskesmas Uji"}
	e := PenerbitKuitansiRanap(pen)(u, p)
	if e.Jenis != "KWR" || e.NamaSamar != Samarkan(p.Nama) || !strings.Contains(e.NamaSamar, "*") || e.Faskes != "Puskesmas Uji" || e.Peran != "kasir" ||
		e.AlasanBatal != AlasanKuitansiBatal || e.KunciVersi != kunciVersiBawaan {
		t.Errorf("efek = %+v", e)
	}
	if k := e.Kode("KWR/UJI/2027/03/0001"); len(k) != 22 || k != pen.Kode(JenisKuitansiRanap, "KWR/UJI/2027/03/0001") {
		t.Errorf("kode = %q", k)
	}
	if e.AlasanBatal != tagihan.AlasanKuitansiBatal {
		t.Error("alasan baku registri harus sama dengan konstanta tagihan")
	}
	b, _ := json.Marshal(struct {
		J, N, F, P, R string
	}{e.Judul, e.NamaSamar, e.Faskes, e.Penandatangan, e.Peran})
	for _, larang := range []string{p.Nama, "Budi", "Santoso", p.NIK, p.ID, p.NoRM} {
		if strings.Contains(string(b), larang) {
			t.Errorf("data registri memuat %q: %s", larang, b)
		}
	}
}

// Isi PDF: nama lengkap, no. RM, lama rawat, dan rincian tarif; tanpa diagnosis, CPPT, atau nama obat spesifik.
func TestDataKuitansiRanap(t *testing.T) {
	now := time.Date(2027, 3, 8, 14, 0, 0, 0, loket.WIB)
	rr, tg := tagihanKWR(now)
	d := DataKuitansiRanapDari(loket.Unit{ID: "pkm-uji", Nama: "Puskesmas Uji"}, pasienKWR(), rr, tg, tg.Items, now)
	b, _ := json.Marshal(d)
	j := string(b)
	for _, ada := range []string{`"no":"KWR/UJI/2027/03/0001"`, `"nama":"Budi Santoso Dummy"`, `"no_rm":"RM-0042"`, `"layanan":"Rawat Inap"`, `"total":"Rp 265.000"`,
		`"dirawat":"5 Maret 2027 s.d. 8 Maret 2027 (3 hari)"`, `"uraian":"Tarif Rawat Inap","jumlah":3,"subtotal":"Rp 225.000"`, `"uraian":"Obat Paket I"`, `"metode":"Tunai"`} {
		if !strings.Contains(j, ada) {
			t.Errorf("data kuitansi tanpa %s: %s", ada, j)
		}
	}
	for _, larang := range []string{"diagnosis", "Diagnosis", "CPPT", "A09", "amoxicillin", `"ref"`, "O1", "6203010101010001", "P-0042"} {
		if strings.Contains(j, larang) {
			t.Errorf("data kuitansi memuat %q", larang)
		}
	}
	if strings.Contains(j, "e+") {
		t.Error("angka kuitansi tidak boleh pecahan")
	}
	in := infoKuitansiRanap(loket.Unit{ID: "pkm-uji", Nama: "Puskesmas Uji"}, pasienKWR(), tg, "K")
	if in.NamaSamar != Samarkan("Budi Santoso Dummy") || !in.SidikSah || in.Nomor != tg.NomorKuitansi || strings.Contains(in.NamaSamar, "Santoso") {
		t.Errorf("info = %+v", in)
	}
	r := rincianKuitansiRanap(tg, pasienKWR())
	if len(r) != 4 || r[3].Nilai != "Rp 265.000" {
		t.Errorf("rincian = %+v", r)
	}
}
