package kinerja

import "testing"

func TestAmanAwalanRumus(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""}, {"biasa", "biasa"}, {"a=b", "a=b"}, {"Budi", "Budi"},
		{"=1+1", "'=1+1"}, {"+1", "'+1"}, {"-1", "'-1"}, {"@SUM(A1)", "'@SUM(A1)"},
		{"\tx", "'\tx"}, {"\rx", "'\rx"}, {"\nx", "'\nx"},
		{" =1+1", "' =1+1"}, {"   @x", "'   @x"}, {"  ", "  "}, {" biasa", " biasa"},
	} {
		if got := aman(c.in); got != c.want {
			t.Errorf("aman(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
