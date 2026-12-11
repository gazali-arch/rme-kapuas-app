package publicportal_test

import (
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
)

func muat(t *testing.T) (*publicportal.Wilayah, []*publicportal.Puskesmas) {
	t.Helper()
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadWilayah: %v", err)
	}
	db, err := publicportal.LoadPuskesmasDB(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadPuskesmasDB: %v", err)
	}
	return w, publicportal.BuildPuskesmas(w, db)
}

func TestJumlahWilayah(t *testing.T) {
	w, pkm := muat(t)
	if len(w.Kecamatan) != 17 {
		t.Errorf("kecamatan = %d, want 17", len(w.Kecamatan))
	}
	if n := w.JumlahDesa(); n != 231 {
		t.Errorf("desa/kelurahan = %d, want 231", n)
	}
	if len(pkm) != 26 {
		t.Errorf("Puskesmas = %d, want 26", len(pkm))
	}
}

func TestSetiapDesaPunyaSatuPuskesmas(t *testing.T) {
	w, pkm := muat(t)
	pemilik := map[string]string{}
	for _, p := range pkm {
		if len(p.Wilker) == 0 {
			t.Errorf("%s tidak punya wilayah kerja", p.Nama)
		}
		for _, d := range p.Wilker {
			if lama, ada := pemilik[d.Kode]; ada {
				t.Errorf("desa %s dimiliki dua Puskesmas: %s dan %s", d.Nama, lama, p.Nama)
			}
			pemilik[d.Kode] = p.Nama
		}
	}
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			if _, ok := pemilik[d.Kode]; !ok {
				t.Errorf("desa %s (%s) tidak masuk wilayah kerja Puskesmas mana pun", d.Nama, k.Nama)
			}
			if len(d.Polys) == 0 {
				t.Errorf("desa %s tanpa bentuk peta", d.Nama)
			}
		}
	}
	if len(pemilik) != 231 {
		t.Errorf("desa terpetakan ke Puskesmas = %d, want 231", len(pemilik))
	}
}

func TestSaranaDesa(t *testing.T) {
	w, _ := muat(t)
	adaSarana := 0
	for _, k := range w.Kecamatan {
		for _, d := range k.Desa {
			if d.Sarana != nil {
				adaSarana++
				if d.Sarana.Status == "" {
					t.Errorf("desa %s: status sumber sarana kosong", d.Nama)
				}
			}
		}
	}
	if adaSarana != 231 {
		t.Errorf("desa dengan data sarana = %d, want 231", adaSarana)
	}
}

func TestTipDesa(t *testing.T) {
	d := &publicportal.Desa{Jenis: "Desa", Nama: "Contoh", Sarana: &publicportal.Sarana{Pustu: 1, Puskesdes: 0, Posyandu: 5, SD: 3, SMP: 1, SMA: 0, Status: "contoh"}}
	got := publicportal.TipDesa(d, "Puskesmas Uji")
	for _, want := range []string{"Desa Contoh", "Wilayah kerja Puskesmas Uji", "Pustu 1", "Puskesdes 0", "Posyandu 5", "SD 3", "SMP 1", "SMA 0", "data sarana contoh"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip tidak memuat %q:\n%s", want, got)
		}
	}
	d.Sarana.Status = "Dapodik 2026"
	if got := publicportal.TipDesa(d, ""); strings.Contains(got, "contoh") || !strings.Contains(got, "Sumber: Dapodik 2026") || strings.Contains(got, "Wilayah kerja") {
		t.Errorf("tooltip sumber resmi: %q", got)
	}
	d.Sarana = nil
	if got := publicportal.TipDesa(d, ""); got != "Desa Contoh" {
		t.Errorf("tanpa data sarana: %q", got)
	}
}
