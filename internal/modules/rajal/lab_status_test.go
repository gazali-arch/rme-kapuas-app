package rajal

import "testing"

func TestStatusLabAntrean(t *testing.T) {
	cases := []struct {
		hasil  []HasilLabRingkas
		tunggu bool
		order  bool
		want   string
	}{
		{nil, false, false, ""},
		{nil, true, true, "tunggu"},
		{[]HasilLabRingkas{{Nama: "Hb"}}, false, true, "siap"},
		{[]HasilLabRingkas{{Nama: "Hb"}, {Nama: "GDS", Kritis: true}}, false, true, "kritis"},
	}
	for _, c := range cases {
		if got := StatusLab(c.hasil, c.tunggu, c.order); got != c.want {
			t.Errorf("StatusLab(%v, %v, %v) = %q, want %q", c.hasil, c.tunggu, c.order, got, c.want)
		}
	}
}
