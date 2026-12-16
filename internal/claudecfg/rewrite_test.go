package claudecfg

import (
	"errors"
	"strings"
	"testing"
)

// Both rewrites fail alike on a file that is no object or holds text after the object.
func TestTheRewritesRefuseAlike(t *testing.T) {
	t.Parallel()
	rewrites := map[string]func(string) error{
		"addMissing": func(in string) error {
			_, _, err := addMissing([]byte(in), []byte(`{"permissions":{"allow":["Read"]}}`))
			return err
		},
		"MergeEnv": func(in string) error {
			_, _, err := MergeEnv([]byte(in), map[string]string{"A": "1"}, nil)
			return err
		},
	}
	for name, rewrite := range rewrites {
		for _, in := range []string{`[]`, `"x"`, `1`} {
			if err := rewrite(in); !errors.Is(err, errNotSettings) {
				t.Errorf("%s %q: %v, want %v", name, in, err, errNotSettings)
			}
		}
		for _, in := range []string{`{} {}`, `{} x`} {
			err := rewrite(in)
			if err == nil || !strings.HasPrefix(err.Error(), "text after the JSON object") || strings.Contains(err.Error(), "%!") {
				t.Errorf("%s %q: %v", name, in, err)
			}
			if in == `{} x` && errors.Unwrap(err) == nil {
				t.Errorf("%s %q: %v wraps no error", name, in, err)
			}
		}
	}
}
