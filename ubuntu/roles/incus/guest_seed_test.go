package incus

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestANewGuestsRootTakesTheAccountsKeysAtItsFirstBoot(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	var created struct {
		Config map[string]string `yaml:"config"`
	}
	if err := yaml.Unmarshal([]byte(m.Inputs[0]), &created); err != nil {
		t.Fatal(err)
	}
	vendor := created.Config["cloud-init.vendor-data"]
	if !strings.HasPrefix(vendor, "#cloud-config\n") {
		t.Fatalf("vendor-data = %q, want a cloud-config", vendor)
	}
	var cfg struct {
		Runcmd [][]string `yaml:"runcmd"`
	}
	if err := yaml.Unmarshal([]byte(vendor), &cfg); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"install", "-d", "-m", "700", "/root/.ssh"},
		{"curl", "-fsSL", "--proto", "=https", "--tlsv1.2", "--retry", "5", "--retry-all-errors",
			"-o", "/root/.ssh/authorized_keys", "https://github.com/zadykian.keys"},
		{"chmod", "600", "/root/.ssh/authorized_keys"},
		{"test", "-s", "/root/.ssh/authorized_keys"},
	}
	if !slices.EqualFunc(cfg.Runcmd, want, slices.Equal) {
		t.Errorf("runcmd = %q, want %q: the fetch of the account's keys, then a check that root holds one", cfg.Runcmd, want)
	}
}
