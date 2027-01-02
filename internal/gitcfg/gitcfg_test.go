package gitcfg_test

import (
	"testing"

	"github.com/zadykian/ws/internal/gitcfg"
)

func TestEachIdentityIsItsAccounts(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		who       string
		got, want gitcfg.Identity
	}{
		{"Maintainer", gitcfg.Maintainer(), gitcfg.Identity{Name: "zadykian", Email: "me@zadykian.dev"}},
		{"Bot", gitcfg.Bot(), gitcfg.Identity{Name: "ws-author[bot]", Email: "366059182+ws-author[bot]@users.noreply.github.com"}},
		{"ReviewBot", gitcfg.ReviewBot(), gitcfg.Identity{Name: "ws-review[bot]", Email: "367934234+ws-review[bot]@users.noreply.github.com"}},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.who, tt.got, tt.want)
		}
	}
}
