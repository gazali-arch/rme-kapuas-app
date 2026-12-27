package ekspor

import "testing"

func TestAman(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""}, {"biasa", "biasa"}, {"a=b", "a=b"}, {"Budi", "Budi"}, {"Paracetamol 500 mg", "Paracetamol 500 mg"},
		{"=1+1", "'=1+1"}, {"+1", "'+1"}, {"-1", "'-1"}, {"@SUM(A1)", "'@SUM(A1)"}, {"+SUM(A1:A2)", "'+SUM(A1:A2)"},
		{"\tx", "'\tx"}, {"\rx", "'\rx"}, {"\nx", "'\nx"}, {"\t=1", "'\t=1"}, {"\r=1", "'\r=1"}, {"\n=1", "'\n=1"},
		{" =1+1", "' =1+1"}, {"   @x", "'   @x"}, {"  -2", "'  -2"}, {"   \n=cmd", "'   \n=cmd"}, {" \t=x", "' \t=x"},
		{" -5", "' -5"}, {" \n=x", "' \n=x"}, {"\u00a0=1", "'\u00a0=1"}, {"\u3000@x", "'\u3000@x"},
		{"  ", "  "}, {" biasa", " biasa"}, {"\u00a0biasa", "\u00a0biasa"}, {"é=1", "é=1"}, {"日本", "日本"},
	} {
		if got := Aman(c.in); got != c.want {
			t.Errorf("Aman(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
