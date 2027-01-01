package secretstest_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

func TestMacLandsAChangeOfTheClone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	nano, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	to := nano.Recipient().String()
	shared := "[providers.age]\ntype = \"age\"\n\n[providers.age.recipients]\nnano = \"" + to + "\"\nbackup = \"" + to + "\"\n"
	mac := secretstest.New(effecttest.NewMachine(), map[string]string{"fnox.toml": shared})
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: "ssh-ed25519 AAAA", ReadOnly: true}}
	c, err := secrets.OpenChange(ctx, mac, func(string) string { return "" }, "/h/age.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	out, err := mac.Run(ctx, secrets.GH, "api", "--paginate", "repos/"+secretstest.Slug+"/keys", "--jq",
		".[] | [.id, .title, .key, .read_only] | @tsv")
	if want := "5\tws-a\tssh-ed25519 AAAA\ttrue\n"; err != nil || string(out) != want {
		t.Errorf("gh lists the deploy keys as %q, %v, want %q", out, err, want)
	}
	// The fake's fnox set changes no file.
	if err := c.Declare(ctx, "S1"); err != nil {
		t.Fatal(err)
	}
	l := secrets.Landing{Topic: "remove-ws-a", Title: "chore: remove", Body: "Removed."}
	if url, err := c.Land(ctx, &strings.Builder{}, l); url != "" || err != nil {
		t.Fatalf("Land of an unchanged clone gives %q, %v, want nothing", url, err)
	}
	fleet, err := c.NewFleet(secrets.PluginAge{})
	if err != nil {
		t.Fatal(err)
	}
	if url, err := c.Land(ctx, &strings.Builder{}, l); url != secretstest.Pull || err != nil {
		t.Fatalf("Land gives %q, %v, want %s", url, err, secretstest.Pull)
	}
	want := secretstest.Landing{Landing: l, Files: []string{"fnox.toml", "fleet.age"}}
	if landed := mac.Landed(); len(landed) != 1 || !reflect.DeepEqual(landed[0], want) {
		t.Errorf("the fake landed %+v, want %+v", landed, want)
	}
	if fnoxed := mac.Fnoxed(); len(fnoxed) != 1 || !slices.Equal(fnoxed[0], []string{"set", "S1", "--provider", "age"}) {
		t.Errorf("the fake ran fnox %q, want the one set", fnoxed)
	}
	if got, want := mac.Files()["fnox.toml"], shared+"fleet = \""+fleet.Recipient().String()+"\"\n"; got != want {
		t.Errorf("the clone's fnox.toml is %q, want %q", got, want)
	}
}
