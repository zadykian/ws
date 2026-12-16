package claudecfg

import "testing"

func TestBare(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://x/y.git/": "https://x/y", "https://x/y.git#v1": "https://x/y#v1", "a/b": "a/b", "a//": "a",
	} {
		if got := Bare(in); got != want {
			t.Errorf("Bare(%q) = %q, want %q", in, got, want)
		}
	}
}
