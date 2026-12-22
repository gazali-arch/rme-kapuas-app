package rajal

import "testing"

// TestHasilLabRingkasSensitif: bidang Sensitif tersedia agar rekam medis dapat memberi label tanpa menyembunyikan hasil.
func TestHasilLabRingkasSensitif(t *testing.T) {
	h := HasilLabRingkas{Nama: "HBsAg", Nilai: "Reaktif", Sensitif: true}
	if !h.Sensitif || h.Nilai != "Reaktif" {
		t.Fatalf("hasil sensitif harus tetap memuat nilai: %+v", h)
	}
}
