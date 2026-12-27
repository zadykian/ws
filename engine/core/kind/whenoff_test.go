package kind

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// Off gives a command the reason that a unit of the same when prints.
func TestOffReadsTheFactsOfAWhen(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[boardVendorFile] = []byte(acme + "\n")
	for _, tc := range []struct {
		name  string
		facts map[string]string
		want  string
	}{
		{"each holds", map[string]string{"board_vendor": acme, "side": "host", "container": "!yes"}, ""},
		{"another board", map[string]string{"board_vendor": "Other"}, `its board_vendor is not "Other"`},
		{"an empty want", map[string]string{"board_vendor": ""}, "its when gives no board_vendor"},
		{"another side", map[string]string{"side": "guest"}, `its side is not "guest"`},
	} {
		if got, err := Off(t.Context(), m, "host", tc.facts); err != nil || got != tc.want {
			t.Errorf("%s: Off = %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
	if _, err := Off(t.Context(), m, "host", map[string]string{"gpu": "yes"}); err == nil || !strings.Contains(err.Error(), `no fact "gpu"`) {
		t.Errorf("Off of a fact that no when has = %v, want it refused", err)
	}
}
