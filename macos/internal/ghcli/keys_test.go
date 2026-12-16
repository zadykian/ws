package ghcli_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/internal/ghcli"
)

const (
	authList = ghcli.GH + " api --paginate user/keys --jq .[] | [.id, .title, .key] | @tsv"
	signList = ghcli.GH + " api --paginate user/ssh_signing_keys --jq .[] | [.id, .title, .key] | @tsv"
	edKey    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAKey"
)

func TestKeysReadsEachKindByItsPath(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[authList] = effecttest.Result{Out: []byte("7\ttab\\there\t" + edKey + " me@laptop\n\n")}
	m.Results[signList] = effecttest.Result{Out: []byte("9\tsign\t" + edKey + "\n")}
	auth, err := ghcli.Keys(t.Context(), m, ghcli.Auth)
	if want := []ghcli.Key{{ID: 7, Title: "tab\there", Key: edKey}}; err != nil || !slices.Equal(auth, want) {
		t.Errorf("Keys(Auth) = %v, %v; want %v", auth, err, want)
	}
	sign, err := ghcli.Keys(t.Context(), m, ghcli.Signing)
	if want := []ghcli.Key{{ID: 9, Title: "sign", Key: edKey}}; err != nil || !slices.Equal(sign, want) {
		t.Errorf("Keys(Signing) = %v, %v; want %v", sign, err, want)
	}
}

func TestKeysRefusesALineItCannotRead(t *testing.T) {
	t.Parallel()
	for listed, want := range map[string]string{
		"7\tonly two\n":             "authentication key of 2 fields",
		"x\ttitle\t" + edKey + "\n": `whose id "x" is no number`,
	} {
		m := effecttest.NewMachine()
		m.Results[authList] = effecttest.Result{Out: []byte(listed)}
		if _, err := ghcli.Keys(t.Context(), m, ghcli.Auth); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Keys of %q = %v; want %q", listed, err, want)
		}
	}
}

func TestAddAndDeleteNameTheKindsPath(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	add := ghcli.GH + " api -X POST user/ssh_signing_keys -f title=mac ws-sign -f key=" + edKey
	del := ghcli.GH + " api -X DELETE user/keys/12"
	m.Results[add], m.Results[del] = effecttest.Result{}, effecttest.Result{}
	if err := ghcli.AddKey(t.Context(), m, ghcli.Signing, "mac ws-sign", edKey); err != nil {
		t.Fatal(err)
	}
	if err := ghcli.DeleteKey(t.Context(), m, ghcli.Auth, 12); err != nil {
		t.Fatal(err)
	}
	if want := []string{"run " + add, "run " + del}; !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q; want %q", m.Calls, want)
	}
}

// silent is a gh whose call GitHub never answers.
type silent struct {
	*effecttest.Machine
	left time.Duration
}

func (m *silent) Run(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	if until, ok := ctx.Deadline(); ok {
		m.left = time.Until(until)
	}
	<-ctx.Done()
	return nil, errors.New("signal: killed")
}

func TestACallWithNoAnswerEndsAtItsDeadline(t *testing.T) {
	t.Parallel()
	m := &silent{Machine: effecttest.NewMachine()}
	past, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	if _, err := ghcli.Keys(past, m, ghcli.Auth); err == nil || !strings.Contains(err.Error(), "GitHub gave gh no answer") {
		t.Errorf("Keys error = %v; want one that says GitHub gave no answer", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := ghcli.Keys(ctx, m, ghcli.Auth); err == nil || strings.Contains(err.Error(), "no answer") {
		t.Errorf("Keys error = %v; want the caller's own end", err)
	}
	if m.left <= 0 || m.left > time.Minute {
		t.Errorf("the call had %s left; want a deadline of seconds", m.left)
	}
}

func TestFirstTwoDropsTheComment(t *testing.T) {
	t.Parallel()
	if got := ghcli.FirstTwo("  " + edKey + " me@laptop\n"); got != edKey {
		t.Errorf("FirstTwo = %q; want %q", got, edKey)
	}
}
