package kind

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// supportedLocales is glibc's list of the locales it can generate, as the locales package ships it.
const supportedLocales = "/usr/share/i18n/SUPPORTED"

func TestLocaleStateGeneratesAMissingLocale(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	m.Files[supportedLocales] = []byte("en_US.UTF-8 UTF-8\nde_DE.UTF-8 UTF-8\n")
	m.Files["/etc/locale.gen"] = []byte("# en_US.UTF-8 UTF-8\n")
	m.Results["locale -a"] = effecttest.Result{Out: []byte("C\n")}
	units := loadState(t, e, "locale = { name = \"en_US.UTF-8\", hint = \"Set X\" }\n")
	got := headlines(t, units[0].Step)
	want := []string{"write /etc/locale.gen", "generate the locale with locale-gen", "create /etc/locale.conf"}
	if !slices.Equal(got, want) {
		t.Errorf("plan = %q, want %q", got, want)
	}
	m.Files["/etc/locale.gen"] = []byte("en_US.UTF-8 UTF-8\n")
	m.Files["/etc/locale.conf"] = []byte("LANG=en_US.UTF-8\n")
	m.Results["locale -a"] = effecttest.Result{Out: []byte("C\nen_US.utf8\n")}
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("listed: plan = %q, want none", got)
	}
}

func TestLocaleStateNamesItsHint(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	m.Files[supportedLocales] = []byte("en_US.UTF-8 UTF-8\n")
	units := loadState(t, e, "locale = { name = \"xx_YY.UTF-8\", hint = \"Set WS_X to one it lists\" }\n")
	_, err := units[0].Step.Plan(t.Context())
	if err == nil || !strings.HasSuffix(err.Error(), ". Set WS_X to one it lists") {
		t.Errorf("plan = %v, want a refusal that ends with the hint", err)
	}
	stateRefused(t, e, "locale = { hint = \"h\" }\n", "a locale state takes a name")
}
