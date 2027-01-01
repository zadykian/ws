package kind

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// composeInspect is the read of container s1's restarts, whose output's facts are restartFacts'.
const composeInspect = "docker container inspect --format " + restartFacts + " s1"

// faultsNow is the time of the tests' looks.
var faultsNow = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// A look at a project with the service s, which keeps running, and the one-shot once, which ended.
func TestComposeFaults(t *testing.T) {
	t.Parallel()
	const old, fresh = "2027-01-01T11:55:00Z", "2027-01-01T11:55:00.000000001Z"
	for _, c := range []struct {
		name, health, restarts, started string
		want                            []string
	}{
		{"healthy", "healthy", "0", old, nil},
		{"no check", "", "0", old, nil},
		{"starting at its first start", "starting", "0", fresh, nil},
		{"unhealthy", "unhealthy", "0", old, []string{"p: s is unhealthy"}},
		{"restarted a moment ago", "starting", "3", fresh, []string{"p: s restarts"}},
		{"restarted 5 minutes ago", "healthy", "3", old, nil},
		{"unhealthy and restarted", "unhealthy", "1", fresh, []string{"p: s is unhealthy"}},
	} {
		m, units := composeMachine(t)
		m.Results[composePs] = effecttest.Result{Out: []byte(psLine("s", c.health, "s1"))}
		m.Results[composeInspect] = effecttest.Result{Out: []byte("s " + c.restarts + " " + c.started + "\n")}
		got, err := ComposeFaults(t.Context(), units, faultsNow)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: faults = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

// A project with no container that runs leaves docker inspect nothing to ask, which it refuses.
func TestComposeFaultsNameAStoppedService(t *testing.T) {
	t.Parallel()
	_, units := composeMachine(t)
	got, err := ComposeFaults(t.Context(), units, faultsNow)
	if want := []string{"p: s is not running"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("faults = %q, %v; want %q", got, err, want)
	}
}

// A failed read of the restarts drops no fault that docker compose ps has shown.
func TestComposeFaultsKeepWhatPsShowed(t *testing.T) {
	t.Parallel()
	m, units := composeMachine(t)
	m.Files["/srv/p/compose.yaml"] = []byte("services:\n  a:\n    image: busybox\n    restart: always\n" +
		"  s:\n    image: busybox\n    restart: always\n")
	m.Results[composePs] = effecttest.Result{Out: []byte(psLine("s", "unhealthy", "s1"))}
	m.Results[composeInspect] = effecttest.Result{Err: errors.New("no such container")}
	got, err := ComposeFaults(t.Context(), units, faultsNow)
	if want := []string{"p: a is not running", "p: s is unhealthy"}; !slices.Equal(got, want) {
		t.Errorf("faults = %q, want %q", got, want)
	}
	if err == nil || err.Error() != "compose/p: no such container" {
		t.Errorf("err = %v, want the inspect's", err)
	}
}

func TestComposeFaultsFollowTheWhen(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	units := loadOne(t, e, composeSpecText+"when = { exists = \"/etc/absent\" }\n", nil)
	got, err := ComposeFaults(t.Context(), units, faultsNow)
	if err != nil || got != nil {
		t.Errorf("faults = %q, %v; want none", got, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "docker") }) {
		t.Errorf("calls = %q, want Docker unasked", m.Calls)
	}
}

func TestComposeFaultsFailOnARead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, want  string
		ps, inspect effecttest.Result
	}{
		{"Docker down", "no daemon", effecttest.Result{Err: errors.New("no daemon")}, effecttest.Result{}},
		{"no JSON", "docker compose ps of p", effecttest.Result{Out: []byte("s\n")}, effecttest.Result{}},
		{"a container gone", "no such container", effecttest.Result{Out: []byte(psLine("s", "", "s1"))},
			effecttest.Result{Err: errors.New("no such container")}},
		{"no time", "the start of s", effecttest.Result{Out: []byte(psLine("s", "", "s1"))},
			effecttest.Result{Out: []byte("s 1 never\n")}},
	} {
		m, units := composeMachine(t)
		m.Results[composePs], m.Results[composeInspect] = c.ps, c.inspect
		got, err := ComposeFaults(t.Context(), units, faultsNow)
		if got != nil || err == nil || !strings.HasPrefix(err.Error(), "compose/p: ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: faults = %q, %v; want an error that says %q", c.name, got, err, c.want)
		}
	}
}
