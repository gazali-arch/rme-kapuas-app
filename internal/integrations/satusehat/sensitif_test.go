package satusehat_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/satusehat"
)

func masukanSensitif(dx ...satusehat.Dx) satusehat.MasukanRanap {
	masuk := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	return satusehat.MasukanRanap{OrgID: "org-1", RawatID: "R-0042", NIK: "9999000000000002", NamaPasien: "Budi Dummy", DPJP: "dr. Contoh B",
		Masuk: masuk, Pulang: masuk.Add(48 * time.Hour), Hari: 2, Kelas: "3", Bed: "U-1", CaraPulang: "SEMBUH", Keterangan: "Membaik", Dx: dx}
}

// kodeCondition mengumpulkan kode ICD-10 pada semua Condition di Bundle.
func kodeCondition(t *testing.T, payload []byte) []string {
	t.Helper()
	var b struct {
		Entry []struct {
			Resource struct {
				ResourceType string `json:"resourceType"`
				Code         struct {
					Coding []struct {
						Code string `json:"code"`
					} `json:"coding"`
				} `json:"code"`
				Diagnosis []json.RawMessage `json:"diagnosis"`
			} `json:"resource"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(payload, &b); err != nil {
		t.Fatalf("Bundle bukan JSON: %v", err)
	}
	var out []string
	for _, e := range b.Entry {
		if e.Resource.ResourceType == "Condition" {
			for _, c := range e.Resource.Code.Coding {
				out = append(out, c.Code)
			}
		}
	}
	return out
}

// TestEncounterRanapTahanDiagnosisSensitif: Condition HIV (B20), TB (A15.0), dan jiwa berat (F20.0) tidak dibuat
// dan kodenya tidak muncul di mana pun dalam JSON atau peringatan; Condition non-sensitif tetap terkirim.
func TestEncounterRanapTahanDiagnosisSensitif(t *testing.T) {
	in := masukanSensitif(
		satusehat.Dx{Kode: "B20", Display: "HIV disease"}, satusehat.Dx{Kode: "J06.9", Display: "Acute upper respiratory infection"},
		satusehat.Dx{Kode: "A15.0", Display: "Tb lung"}, satusehat.Dx{Kode: "F20.0", Display: "Skizofrenia paranoid"},
		satusehat.Dx{Kode: "Z21", Display: "Asymptomatic HIV"})
	payload, peringatan, err := satusehat.EncounterRanap(in)
	if err != nil {
		t.Fatalf("EncounterRanap: %v", err)
	}
	if got := kodeCondition(t, payload); len(got) != 1 || got[0] != "J06.9" {
		t.Errorf("Condition terkirim = %v, want [J06.9]", got)
	}
	teks := string(payload) + "\n" + strings.Join(peringatan, "\n")
	for _, s := range []string{"B20", "A15", "F20", "Z21", "HIV", "Tb lung", "Skizofrenia"} {
		if strings.Contains(teks, s) {
			t.Errorf("payload atau peringatan memuat %q", s)
		}
	}
	// Encounter tidak merujuk Condition yang ditahan: hanya satu diagnosis dengan rank 1.
	var b struct {
		Entry []struct {
			Resource struct {
				ResourceType string `json:"resourceType"`
				Diagnosis    []struct {
					Rank int `json:"rank"`
				} `json:"diagnosis"`
			} `json:"resource"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(payload, &b); err != nil {
		t.Fatalf("Bundle: %v", err)
	}
	var adaEncounter bool
	for _, e := range b.Entry {
		if e.Resource.ResourceType == "Encounter" {
			adaEncounter = true
			if d := e.Resource.Diagnosis; len(d) != 1 || d[0].Rank != 1 {
				t.Errorf("diagnosis pada Encounter = %+v, want satu dengan rank 1", d)
			}
		}
	}
	if !adaEncounter {
		t.Error("Encounter tetap harus dikirim")
	}
	// Catatan ditahan: jumlah saja.
	want := satusehat.PeringatanDxDitahan(4)
	var ada bool
	for _, p := range peringatan {
		ada = ada || p == want
	}
	if !ada {
		t.Errorf("peringatan %q tidak ada di %v", want, peringatan)
	}
}

// TestEncounterRanapSemuaDxSensitif: semua diagnosis ditahan, Encounter tetap terkirim tanpa Condition.
func TestEncounterRanapSemuaDxSensitif(t *testing.T) {
	payload, peringatan, err := satusehat.EncounterRanap(masukanSensitif(satusehat.Dx{Kode: "B20.0", Display: "HIV"}))
	if err != nil {
		t.Fatalf("EncounterRanap: %v", err)
	}
	if got := kodeCondition(t, payload); len(got) != 0 {
		t.Errorf("Condition = %v, want kosong", got)
	}
	if strings.Contains(string(payload), "B20") || strings.Contains(strings.Join(peringatan, "|"), "B20") {
		t.Error("kode B20 bocor")
	}
	if !strings.Contains(string(payload), `"resourceType":"Encounter"`) {
		t.Error("Encounter tidak ada")
	}
}

// TestEncounterRanapNonSensitifUtuh: tanpa diagnosis sensitif perilaku lama, dan tanpa catatan ditahan.
func TestEncounterRanapNonSensitifUtuh(t *testing.T) {
	payload, peringatan, err := satusehat.EncounterRanap(masukanSensitif(satusehat.Dx{Kode: "J06.9", Display: "ISPA"}, satusehat.Dx{Kode: "A09", Display: "Diare"}))
	if err != nil {
		t.Fatalf("EncounterRanap: %v", err)
	}
	if got := fmt.Sprint(kodeCondition(t, payload)); got != "[J06.9 A09]" {
		t.Errorf("Condition = %s", got)
	}
	for _, p := range peringatan {
		if strings.Contains(p, "ditahan") {
			t.Errorf("peringatan ditahan tak semestinya ada: %q", p)
		}
	}
}
