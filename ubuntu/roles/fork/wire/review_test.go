package wire

import (
	"strings"
	"testing"
)

func TestParsePRTakesGitHubsForms(t *testing.T) {
	t.Parallel()
	pr, err := ParsePR("Acme-1/w.s_x-y#42")
	if err != nil || pr != (PR{Owner: "Acme-1", Repo: "w.s_x-y", Number: 42}) || pr.String() != "Acme-1/w.s_x-y#42" || pr.Key() != "acme-1/w.s_x-y#42" {
		t.Errorf("ParsePR = %+v, %v", pr, err)
	}
	for _, bad := range []string{"", "acme/ws", "acme/ws#0", "acme/ws#-1", "acme/ws#01", "acme/../x#1", "acme/..#1", "acme/.#1",
		"a_b/ws#1", strings.Repeat("a", 40) + "/ws#1", "acme/" + strings.Repeat("r", 101) + "#1", "acme/ws#1 ", "acme/ws#1;rm",
		"acme/ws#12345678901"} {
		if _, err := ParsePR(bad); err == nil {
			t.Errorf("ParsePR took %q", bad)
		}
	}
}
