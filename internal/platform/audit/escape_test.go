package audit

import "testing"

func TestEscapeLike(t *testing.T) {
	for in, want := range map[string]string{"EXPORT": "EXPORT", "a_b": `a\_b`, "100%": `100\%`, `x\y`: `x\\y`, "": ""} {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}
