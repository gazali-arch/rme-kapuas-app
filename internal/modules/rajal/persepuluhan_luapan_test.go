package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestPersepuluhanRajalLuapan(t *testing.T) {
	for _, bad := range []string{"922337203685477581", "9223372036854775807", strings.Repeat("9", 300), "+31,5", "-0", "1.-5", "1.+5", "  "} {
		if n, ok := rajal.Persepuluhan(bad); ok || n != 0 {
			t.Errorf("Persepuluhan(%q) = %d,%v; harus ditolak", bad, n, ok)
		}
	}
	if n, ok := rajal.Persepuluhan(" 31,5 "); !ok || n != 315 {
		t.Errorf("31,5 = %d,%v", n, ok)
	}
	// IMT dari masukan terbesar yang diterima tidak boleh meluap (hasil tidak negatif).
	if imt := rajal.IMTPersepuluhan(10_000_009, 10_000_009); imt < 0 {
		t.Errorf("IMT meluap: %d", imt)
	}
}
