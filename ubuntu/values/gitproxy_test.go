package values

import "testing"

func TestGitServerKey(t *testing.T) {
	t.Parallel()
	for url, want := range map[string]string{
		"https://a.example/x": "a.example_x", "https://b.example": "b.example",
		"https://h:8443/a//b?c": "h_8443_a_b_c", "https://x.y/é": "x.y_",
	} {
		if got := GitServerKey(url); got != want {
			t.Errorf("%s: %s, want %s", url, got, want)
		}
	}
}
