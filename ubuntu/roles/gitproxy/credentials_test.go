package gitproxy

import (
	"net/netip"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// started makes the guest's git proxy run since 1000, with each of files changed at mtimes.
func started(m *effecttest.Machine, u *effecttest.Units, guest string, files []string, mtimes string) {
	u.States[Service(guest)] = effect.UnitState{Active: true}
	m.Results["systemctl show --timestamp=unix -P ActiveEnterTimestamp "+Service(guest)] = effecttest.Result{Out: []byte("@1000\n")}
	for _, f := range files {
		if _, ok := m.Files[f]; !ok {
			m.Files[f] = []byte("x")
		}
	}
	m.Results["stat -L -c %Y "+strings.Join(files, " ")] = effecttest.Result{Out: []byte(mtimes)}
}

func credentials(t *testing.T, m *effecttest.Machine, u *effecttest.Units, private string, floors ...netip.Prefix) []string {
	rs, err := Credentials(m, u, []string{"ci", "lab"}, private, floors)
	if err != nil {
		t.Fatal(err)
	}
	got, err := settle(rs)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Every instance loads the GitHub token, the VPN's guest git's tokens and its floors, and a second
// run plans nothing.
func TestCredentialsWritesTheDropIns(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	m.Dirs[unitsDir+"/ws-git-proxy@old.service.d"] = 0o755
	m.Files[privateDropIn("old")] = []byte("x")
	got := credentials(t, m, u, "lab", netip.MustParsePrefix("10.20.0.0/16"))
	for _, want := range []string{"create " + everyDropIn, "create " + privateDropIn("lab"), "remove " + privateDropIn("old"), "reload systemd's unit files"} {
		if !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, want) }) {
			t.Errorf("plan %q lacks %q", got, want)
		}
	}
	every, lab := string(m.Files[everyDropIn]), string(m.Files[privateDropIn("lab")])
	if !strings.Contains(every, "LoadCredentialEncrypted=ws-github-app-private-key\n") || strings.Contains(every, GitTokens) {
		t.Errorf("every instance's drop-in %q", every)
	}
	for _, want := range []string{"LoadCredentialEncrypted=ws-git-tokens\n", "IPAddressAllow=10.20.0.0/16\n", "Environment=\"WS_GIT_PROXY_ALLOW=10.20.0.0/16\"\n"} {
		if !strings.Contains(lab, want) {
			t.Errorf("lab's drop-in %q lacks %q", lab, want)
		}
	}
	if _, ok := m.Files[privateDropIn("ci")]; ok {
		t.Error("ci holds the private drop-in")
	}
	if got := credentials(t, m, u, "lab", netip.MustParsePrefix("10.20.0.0/16")); len(got) != 0 {
		t.Errorf("second plan %q, want nothing", got)
	}
	m.Dirs[unitsDir+"/ws-git-proxy@lab.service.d"] = 0o755
	if got := credentials(t, m, u, ""); !slices.Contains(got, "remove "+privateDropIn("lab")) {
		t.Errorf("plan with no private guest %q, want lab's drop-in removed", got)
	}
}

// A drop-in's directory comes before it. A new host's units directory holds none, and a write into
// a missing one failed the host's first setup.
func TestCredentialsMakeADropInsDirectoryBeforeIt(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	got := credentials(t, m, u, "lab")
	for _, p := range []string{everyDropIn, privateDropIn("lab")} {
		dir := slices.IndexFunc(got, func(l string) bool { return strings.HasPrefix(l, "create directory "+path.Dir(p)+",") })
		at := slices.IndexFunc(got, func(l string) bool { return strings.HasPrefix(l, "create "+p) })
		if dir < 0 || at < dir {
			t.Errorf("plan %q: the directory of %s at %d, the file at %d", got, p, dir, at)
		}
		if m.Dirs[path.Dir(p)] != 0o755 {
			t.Errorf("%s has mode %o, want 0755", path.Dir(p), m.Dirs[path.Dir(p)])
		}
	}
}

// A running git proxy restarts where a file it loads changed since it started, and not where none
// did, nor where it does not run.
func TestCredentialsRestartsAStaleGitProxy(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	files := func(private bool) []string {
		fs := []string{binary, everyDropIn, credstore + "/" + GitHubAppKey, serviceUnit}
		if private {
			fs = append(fs, privateDropIn("lab"), credstore+"/"+GitTokens)
		}
		return fs
	}
	m.Dirs[unitsDir] = 0o755
	credentials(t, m, u, "lab")
	started(m, u, "ci", files(false), "900\n1000\n950\n900\n")
	started(m, u, "lab", files(true), "900\n900\n900\n900\n900\n1001\n")
	got := credentials(t, m, u, "lab")
	var restarts []string
	for _, l := range got {
		if strings.HasPrefix(l, "restart ") {
			restarts = append(restarts, l)
		}
	}
	if want := []string{"restart ws-git-proxy@lab.service, as " + credstore + "/ws-git-tokens changed since it started"}; !slices.Equal(restarts, want) {
		t.Errorf("restarts %q, want %q", restarts, want)
	}
	if !slices.Contains(u.Calls, "restart ws-git-proxy@lab.service") {
		t.Errorf("calls %q lack lab's restart", u.Calls)
	}
}

// A running git proxy restarts where a credential that it holds went from the store, as an empty
// input removes it. One that holds none does not: it reads each credential once, at its start.
func TestCredentialsRestartsAGitProxyOfAGoneCredential(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	credentials(t, m, u, "lab")
	files := []string{binary, everyDropIn, credstore + "/" + GitHubAppKey, serviceUnit, privateDropIn("lab")}
	started(m, u, "ci", files[:4], "900\n900\n900\n900\n")
	started(m, u, "lab", files, "900\n900\n900\n900\n900\n")
	restarts := func() []string {
		var all []string
		for _, l := range credentials(t, m, u, "lab") {
			if strings.HasPrefix(l, "restart ") {
				all = append(all, l)
			}
		}
		return all
	}
	if got := restarts(); len(got) != 0 {
		t.Errorf("restarts %q of git proxies that hold no %s, want none", got, GitTokens)
	}
	m.Files[runCredentials+"/"+Service("lab")+"/"+GitTokens] = []byte("x")
	if got, want := restarts(), []string{"restart ws-git-proxy@lab.service, as " + credstore + "/ws-git-tokens went since it started"}; !slices.Equal(got, want) {
		t.Errorf("restarts %q, want %q", got, want)
	}
}

// A git proxy restarts where the service's unit changed since it started.
func TestCredentialsRestartsOnAChangedUnit(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	credentials(t, m, u, "")
	started(m, u, "ci", []string{binary, everyDropIn, credstore + "/" + GitHubAppKey, serviceUnit}, "900\n900\n900\n1001\n")
	credentials(t, m, u, "")
	if !slices.Contains(u.Calls, "restart ws-git-proxy@ci.service") {
		t.Errorf("calls %q lack ci's restart", u.Calls)
	}
}
