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

// guestCredentials settles the drop-ins of ci and lab, with review the reviewer's guest and floors
// the VPN's.
func guestCredentials(t *testing.T, m *effecttest.Machine, u *effecttest.Units, review string, floors ...netip.Prefix) []string {
	t.Helper()
	rs, err := Credentials(m, u, []string{"ci", "lab"}, review, floors)
	if err != nil {
		t.Fatal(err)
	}
	got, err := settle(rs)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// every is what each running git proxy watches: ws's binary, every instance's drop-ins, their
// credentials and the unit.
var every = []string{binary, everyDropIn, credstore + "/" + GitHubAppKey, serviceUnit, tokensDropIn, credstore + "/" + GitTokens}

// Every instance loads the GitHub token, git's other tokens and the floors, by drop-ins of the
// template's, and a second run plans nothing.
func TestCredentialsWritesTheDropIns(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	got := guestCredentials(t, m, u, "", netip.MustParsePrefix("10.20.0.0/16"))
	for _, want := range []string{"create " + everyDropIn, "create " + tokensDropIn, "reload systemd's unit files"} {
		if !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, want) }) {
			t.Errorf("plan %q lacks %q", got, want)
		}
	}
	all, tokens := string(m.Files[everyDropIn]), string(m.Files[tokensDropIn])
	if !strings.Contains(all, "LoadCredentialEncrypted=ws-github-app-private-key\n") || strings.Contains(all, GitTokens) {
		t.Errorf("every instance's drop-in %q", all)
	}
	want := "[Service]\nLoadCredentialEncrypted=ws-git-tokens\nIPAddressAllow=10.20.0.0/16\nEnvironment=\"WS_GIT_PROXY_ALLOW=10.20.0.0/16\"\n"
	if !strings.HasSuffix(tokens, want) {
		t.Errorf("the tokens' drop-in %q, want it to end in %q", tokens, want)
	}
	for _, g := range []string{"ci", "lab"} {
		if _, ok := m.Files[instanceDropIn(g, GitTokens+".conf")]; ok {
			t.Errorf("%s has a tokens' drop-in of its own", g)
		}
	}
	if got := guestCredentials(t, m, u, "", netip.MustParsePrefix("10.20.0.0/16")); len(got) != 0 {
		t.Errorf("second plan %q, want nothing", got)
	}
}

// A host with no floors, as one whose VPN is off, loads git's tokens and allows no range.
func TestCredentialsWithNoFloorsAllowNoRange(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	guestCredentials(t, m, u, "", netip.MustParsePrefix("10.20.0.0/16"))
	if got := guestCredentials(t, m, u, ""); !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, "write "+tokensDropIn) }) {
		t.Errorf("plan with no floors %q, want the tokens' drop-in written", got)
	}
	if tokens := string(m.Files[tokensDropIn]); !strings.HasSuffix(tokens, "[Service]\nLoadCredentialEncrypted=ws-git-tokens\n") {
		t.Errorf("the tokens' drop-in %q, want git's tokens alone", tokens)
	}
}

// A drop-in's directory comes before it, once. A new host's units directory holds none, and a
// write into a missing one failed the host's first setup.
func TestCredentialsMakeADropInsDirectoryBeforeIt(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	got := guestCredentials(t, m, u, "lab")
	for _, p := range []string{everyDropIn, tokensDropIn, instanceDropIn("lab", reviewConf)} {
		mkdir := func(l string) bool { return strings.HasPrefix(l, "create directory "+path.Dir(p)+",") }
		dir := slices.IndexFunc(got, mkdir)
		at := slices.IndexFunc(got, func(l string) bool { return strings.HasPrefix(l, "create "+p) })
		if dir < 0 || at < dir || slices.IndexFunc(got[dir+1:], mkdir) >= 0 {
			t.Errorf("plan %q: the directory of %s at %d, the file at %d", got, p, dir, at)
		}
		if m.Dirs[path.Dir(p)] != 0o755 {
			t.Errorf("%s has mode %o, want 0755", path.Dir(p), m.Dirs[path.Dir(p)])
		}
	}
}

// unequalMachine is the fake machine in a type that == cannot compare, as the host's machine is.
type unequalMachine struct {
	*effecttest.Machine
	sudo []string
}

// Two drop-ins of one directory list it once on a machine that == cannot compare: comparing
// resources that hold the host's machine panicked.
func TestCredentialsListADirectoryOnceOnAnyMachine(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	rs, err := Credentials(unequalMachine{Machine: m, sudo: []string{}}, u, []string{"ci"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := settle(rs)
	if err != nil {
		t.Fatal(err)
	}
	mkdir := "create directory " + path.Dir(tokensDropIn) + ","
	if n := len(slices.DeleteFunc(got, func(l string) bool { return !strings.HasPrefix(l, mkdir) })); n != 1 {
		t.Errorf("the template's drop-in directory created %d times, want once", n)
	}
}

// A running git proxy restarts where a file it loads changed since it started, and not where none
// did, nor where it does not run. A file of the second of its start counts as read.
func TestCredentialsRestartsAStaleGitProxy(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	guestCredentials(t, m, u, "")
	started(m, u, "ci", every, "900\n900\n900\n900\n900\n1001\n")
	started(m, u, "lab", every, "900\n900\n900\n900\n900\n1001\n")
	m.Results["systemctl show --timestamp=unix -P ActiveEnterTimestamp "+Service("lab")] = effecttest.Result{Out: []byte("@1001\n")}
	var restarts []string
	for _, l := range guestCredentials(t, m, u, "") {
		if strings.HasPrefix(l, "restart ") {
			restarts = append(restarts, l)
		}
	}
	if want := []string{"restart ws-git-proxy@ci.service, as " + credstore + "/ws-git-tokens changed since it started"}; !slices.Equal(restarts, want) {
		t.Errorf("restarts %q, want %q", restarts, want)
	}
	if !slices.Contains(u.Calls, "restart ws-git-proxy@ci.service") {
		t.Errorf("calls %q lack ci's restart", u.Calls)
	}
}

// A running git proxy restarts where a credential that it holds went from the store, as an empty
// input removes it. One that holds none does not: it reads each credential once, at its start.
func TestCredentialsRestartsAGitProxyOfAGoneCredential(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	guestCredentials(t, m, u, "")
	held := slices.DeleteFunc(slices.Clone(every), func(f string) bool { return f == credstore+"/"+GitTokens })
	started(m, u, "ci", held, "900\n900\n900\n900\n900\n")
	started(m, u, "lab", held, "900\n900\n900\n900\n900\n")
	restarts := func() []string {
		var all []string
		for _, l := range guestCredentials(t, m, u, "") {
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
	guestCredentials(t, m, u, "")
	started(m, u, "ci", every, "900\n900\n900\n1001\n900\n900\n")
	guestCredentials(t, m, u, "")
	if !slices.Contains(u.Calls, "restart ws-git-proxy@ci.service") {
		t.Errorf("calls %q lack ci's restart", u.Calls)
	}
}

// A change of the floors rewrites the tokens' drop-in, which every running git proxy loads, so each
// restarts.
func TestCredentialsRestartEveryGitProxyOnNewFloors(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	guestCredentials(t, m, u, "")
	started(m, u, "ci", every, "900\n900\n900\n900\n900\n900\n")
	started(m, u, "lab", every, "900\n900\n900\n900\n900\n900\n")
	var restarts []string
	for _, l := range guestCredentials(t, m, u, "", netip.MustParsePrefix("10.20.0.0/16")) {
		if strings.HasPrefix(l, "restart ") {
			restarts = append(restarts, l)
		}
	}
	want := []string{"restart ws-git-proxy@ci.service, as a drop-in since it started", "restart ws-git-proxy@lab.service, as a drop-in since it started"}
	if !slices.Equal(restarts, want) {
		t.Errorf("restarts %q, want %q", restarts, want)
	}
}

// The reviewer guest's instance loads the reviewer App's key and mints by it. The drop-in moves
// with WS_REVIEW, and a second run plans nothing.
func TestCredentialsGiveTheReviewerItsApp(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	got := guestCredentials(t, m, u, "lab")
	if !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, "create "+instanceDropIn("lab", reviewConf)) }) {
		t.Errorf("plan %q lacks lab's reviewer drop-in", got)
	}
	want := "[Service]\nLoadCredentialEncrypted=ws-github-review-app-private-key\nEnvironment=WS_GIT_PROXY_APP=review\n"
	if lab := string(m.Files[instanceDropIn("lab", reviewConf)]); !strings.HasSuffix(lab, want) {
		t.Errorf("lab's reviewer drop-in %q, want it to end in %q", lab, want)
	}
	if _, ok := m.Files[instanceDropIn("ci", reviewConf)]; ok {
		t.Errorf("%s is there", instanceDropIn("ci", reviewConf))
	}
	if got := guestCredentials(t, m, u, "lab"); len(got) != 0 {
		t.Errorf("second plan %q, want nothing", got)
	}
	got = guestCredentials(t, m, u, "ci")
	for _, want := range []string{"create " + instanceDropIn("ci", reviewConf), "remove " + instanceDropIn("lab", reviewConf)} {
		if !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, want) }) {
			t.Errorf("plan with ci the reviewer %q lacks %q", got, want)
		}
	}
	if _, ok := m.Files[tokensDropIn]; !ok {
		t.Error("the reviewer's move took the tokens' drop-in")
	}
	if got := guestCredentials(t, m, u, ""); !slices.Contains(got, "remove "+instanceDropIn("ci", reviewConf)) {
		t.Errorf("plan with no reviewer %q, want ci's drop-in removed", got)
	}
}

// The reviewer's git proxy restarts where its key changed or went since it started, and no other
// guest's does.
func TestCredentialsRestartTheReviewerOnItsKey(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	guestCredentials(t, m, u, "lab")
	started(m, u, "ci", every, "900\n900\n900\n900\n900\n900\n")
	started(m, u, "lab", append(slices.Clone(every), instanceDropIn("lab", reviewConf), credstore+"/"+ReviewAppKey), "900\n900\n900\n900\n900\n900\n900\n1001\n")
	restarts := func() []string {
		var all []string
		for _, l := range guestCredentials(t, m, u, "lab") {
			if strings.HasPrefix(l, "restart ") {
				all = append(all, l)
			}
		}
		return all
	}
	if got, want := restarts(), []string{"restart ws-git-proxy@lab.service, as " + credstore + "/ws-github-review-app-private-key changed since it started"}; !slices.Equal(got, want) {
		t.Errorf("restarts %q, want %q", got, want)
	}
	delete(m.Files, credstore+"/"+ReviewAppKey)
	m.Results["stat -L -c %Y "+strings.Join(append(slices.Clone(every), instanceDropIn("lab", reviewConf)), " ")] = effecttest.Result{Out: []byte("900\n900\n900\n900\n900\n900\n900\n")}
	if got := restarts(); len(got) != 0 {
		t.Errorf("restarts %q of a reviewer that holds no key, want none", got)
	}
	m.Files[runCredentials+"/"+Service("lab")+"/"+ReviewAppKey] = []byte("x")
	if got, want := restarts(), []string{"restart ws-git-proxy@lab.service, as " + credstore + "/ws-github-review-app-private-key went since it started"}; !slices.Equal(got, want) {
		t.Errorf("restarts %q, want %q", got, want)
	}
}

// A move of WS_REVIEW restarts the git proxy whose drop-in moved, and no other guest's.
func TestCredentialsRestartOnlyTheGuestWhoseDropInMoved(t *testing.T) {
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	m.Dirs[unitsDir] = 0o755
	guestCredentials(t, m, u, "lab")
	started(m, u, "ci", every, "900\n900\n900\n900\n900\n900\n")
	started(m, u, "lab", every, "900\n900\n900\n900\n900\n900\n")
	var restarts []string
	for _, l := range guestCredentials(t, m, u, "") {
		if strings.HasPrefix(l, "restart ") {
			restarts = append(restarts, l)
		}
	}
	if want := []string{"restart ws-git-proxy@lab.service, as a drop-in since it started"}; !slices.Equal(restarts, want) {
		t.Errorf("restarts %q, want %q", restarts, want)
	}
}
