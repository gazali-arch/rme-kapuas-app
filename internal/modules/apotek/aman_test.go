package apotek

import "testing"

func TestAman(t *testing.T) {
	kasus := []struct{ in, want string }{
		{"", ""},
		{"Paracetamol 500 mg", "Paracetamol 500 mg"},
		{"=1+1", "'=1+1"},
		{"+SUM(A1:A2)", "'+SUM(A1:A2)"},
		{"-2", "'-2"},
		{"@cmd", "'@cmd"},
		{"\t=1", "'\t=1"},
		{"\r=1", "'\r=1"},
		{"\n=1", "'\n=1"},
		{" =1+1", "' =1+1"},
		{"  -2", "'  -2"},
		{"   \n=cmd", "'   \n=cmd"},
	}
	for _, k := range kasus {
		if got := aman(k.in); got != k.want {
			t.Errorf("aman(%q) = %q, want %q", k.in, got, k.want)
		}
	}
}
