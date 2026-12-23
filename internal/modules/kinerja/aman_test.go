package kinerja

import "testing"

func TestAmanAwalanRumus(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""}, {"biasa", "biasa"}, {"a=b", "a=b"}, {"Budi", "Budi"},
		{"=1+1", "'=1+1"}, {"+1", "'+1"}, {"-1", "'-1"}, {"@SUM(A1)", "'@SUM(A1)"},
		{"\tx", "'\tx"}, {"\rx", "'\rx"}, {"\nx", "'\nx"},
		{" =1+1", "' =1+1"}, {"   @x", "'   @x"}, {"  ", "  "}, {" biasa", " biasa"},
		{"é=1", "é=1"}, {"日本", "日本"}, {" \t=x", "' \t=x"}, {" -5", "' -5"}, {" \n=x", "' \n=x"},
	} {
		if got := aman(c.in); got != c.want {
			t.Errorf("aman(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
