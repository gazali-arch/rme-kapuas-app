package loket

import "testing"

func TestPeriksaSensitif(t *testing.T) {
	tarif := []Tarif{{Kode: "A"}, {Kode: "B"}}
	if err := periksaSensitif(map[string]bool{"A": true}, tarif); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
	if err := periksaSensitif(map[string]bool{"A": true, "Z": true}, tarif); err == nil {
		t.Error("kode Z hilang harus galat")
	}
}
