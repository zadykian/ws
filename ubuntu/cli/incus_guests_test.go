package cli

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
)

// runIncusShown is runIncus with what the command prints on its standard error.
func runIncusShown(m *effecttest.Machine, args ...string) (string, error) {
	var shown bytes.Buffer
	c := newIncusCmd(enginecli.Env{Machine: m, Version: "v1.2.3"})
	c.SetArgs(args)
	c.SetOut(io.Discard)
	c.SetErr(&shown)
	err := c.Execute()
	return shown.String(), err
}

func TestIncusGuestsLaunchesWhatTheListDeclaresAndWarnsOfTheRest(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[{"name":"old","status":"Running","profiles":["ws"]}]`)}
	m.Results["incus network list --format json"] = effecttest.Result{Out: []byte(`[{"name":"incusbr0","type":"bridge","managed":true,` +
		`"config":{"security.acls":"ws-egress,ws-ingress","security.acls.default.egress.action":"drop"}}]`)}
	m.Results["incus network edit incusbr0"] = effecttest.Result{}
	m.Results["incus storage volume list ws type=custom --format json"] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus storage volume create ws lab-docker"] = effecttest.Result{}
	m.Results["incus storage volume create ws lab-claude"] = effecttest.Result{}
	m.Results["incus storage volume create ws lab-history"] = effecttest.Result{}
	m.Results[zpoolSize] = effecttest.Result{Out: []byte("1099511627776\n")}
	m.Files[hostVars] = []byte("WS_SLOT: 9\nWS_INCUS_GUESTS:\n  - {name: lab, address: 10.99.9.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}\n")
	alias, err := incus.Image{M: m}.Alias(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m.Results["incus launch local:"+alias+" lab"] = effecttest.Result{}
	m.Files["/usr/local/bin/ws"] = []byte("binary")
	m.Files["/usr/local/bin/mise"] = []byte("mise")
	pushedAll(m)
	m.Files[labPub] = []byte("ssh-ed25519 AAAA lab\n")
	m.Files[values.MirrorsFile] = []byte("# the mirrors\n")
	m.Results["incus exec lab -- sh -c systemctl is-system-running --wait >/dev/null 2>&1; cloud-init status --wait >/dev/null sh"] = effecttest.Result{}
	m.Results["incus exec lab -- /usr/local/bin/ws ubuntu guest setup"] = effecttest.Result{}
	m.Results["systemd-tmpfiles --create "+incus.DirsConf] = effecttest.Result{}
	// --check names a guest's first change alone, as its later parts read once that one applies.
	if err := runIncus(m, "guests", "--check"); !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "lab: create the storage volume lab-docker") {
		t.Errorf("guests --check = %v, want lab's first change due", err)
	}
	shown, err := runIncusShown(m, "guests")
	if err != nil || !slices.ContainsFunc(m.Inputs, func(in string) bool { return strings.Contains(in, "host_name: ws-lab") }) {
		t.Errorf("guests = %v, inputs %q, want lab launched", err, m.Inputs)
	}
	launch := slices.Index(m.Calls, "run incus launch local:"+alias+" lab")
	bridge := slices.Index(m.Calls, "run incus network edit incusbr0")
	if launch < 0 || bridge < launch || strings.Contains(m.Inputs[len(m.Inputs)-1], "security.acls") {
		t.Errorf("calls %q: the bridge's ACLs go after lab's launch, and its edit holds none", m.Calls)
	}
	if !strings.Contains(shown, "the guest old is not in WS_INCUS_GUESTS, so it stays") {
		t.Errorf("stderr %q lacks the warning of the guest old", shown)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "delete") }) {
		t.Errorf("calls %q delete a guest", m.Calls)
	}
	if !strings.Contains(string(m.Files[incus.DirsConf]), "d /run/ws/guests/lab 0710 0 900001 -\n") {
		t.Errorf("%s = %q, want lab's directory", incus.DirsConf, m.Files[incus.DirsConf])
	}
	if !slices.Contains(m.Calls, "run incus exec lab -- /usr/local/bin/ws ubuntu guest setup") {
		t.Errorf("calls %q lack the setup of lab", m.Calls)
	}
}

// slotUnits loads the host's specs as a run of ws does, from a host file that names two guests.
func slotUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	t.Helper()
	m.Files[hostVars] = []byte("WS_SLOT: 9\nWS_INCUS_GUESTS:\n" +
		"  - {name: lab, address: 10.99.9.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}\n" +
		"  - {name: build, address: 10.99.9.11, cpu: 2, memory: 4GiB, disk: 100GiB, docker: 100GiB}\n")
	h, err := values.LoadHost(m, hostVars)
	if err != nil {
		t.Fatal(err)
	}
	return loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: h, Side: "host", Self: selfPath})
}
