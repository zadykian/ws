package incus

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/ubuntu/values"
)

// The seed holds the host's keys whole, ws's own where the host names none. It runs no command, so
// the first boot asks no network for a key.
func TestANewGuestsRootTakesTheHostsKeysAtItsFirstBoot(t *testing.T) {
	t.Parallel()
	for host, keys := range map[string]string{
		slotGuests:            loginkeys.Default().AuthorizedKeys(),
		slotGuests + hostKeys: spareLine + "\n",
	} {
		m := effecttest.NewMachine()
		m.Files["/etc/ws/values.yml"] = []byte(host)
		h, err := values.LoadHost(m, "/etc/ws/values.yml")
		if err != nil {
			t.Fatal(err)
		}
		lab := h.Incus.Guests[0]
		m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
		m.Results["incus launch local:"+guestAlias+" "+lab.Name] = effecttest.Result{}
		changes, err := Guest(m, lab, 900001, false, guestAlias).Plan(t.Context())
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
		type file struct{ Path, Owner, Permissions, Content string }
		var seed map[string][]file
		if err := yaml.Unmarshal([]byte(vendor), &seed); err != nil {
			t.Fatalf("vendor-data %q holds more than files: %v", vendor, err)
		}
		want := []file{{"/root/.ssh/authorized_keys", "root:root", "0600", keys}}
		if len(seed) != 1 || !slices.Equal(seed["write_files"], want) {
			t.Errorf("the seed = %+v, want write_files alone, %+v", seed, want)
		}
	}
}
