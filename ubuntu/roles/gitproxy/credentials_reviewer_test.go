package gitproxy

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The reviewer guest's instance loads the reviewer App's key and mints by it. The drop-in moves
// with WS_REVIEW, and a second run plans nothing.
func TestCredentialsGiveTheReviewerItsApp(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	m.Files[runCredentials+"/"+Sockets.Service("lab")+"/"+ReviewAppKey] = []byte("x")
	if got, want := restarts(), []string{"restart ws-git-proxy@lab.service, as " + credstore + "/ws-github-review-app-private-key went since it started"}; !slices.Equal(got, want) {
		t.Errorf("restarts %q, want %q", got, want)
	}
}
