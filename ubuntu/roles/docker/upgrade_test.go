package docker

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	dockerd    = "docker --host unix:///run/docker.sock "
	listsRuns  = dockerd + "ps --quiet --no-trunc --filter status=running --filter status=restarting"
	listsAll   = dockerd + "ps --all --quiet --no-trunc"
	inspectsAB = dockerd + "container inspect --format {{.HostConfig.AutoRemove}} {{.Id}} {{.Name}} aaa bbb ccc"
	stopsAB    = dockerd + "stop aaa bbb"
	startsAB   = dockerd + "start aaa bbb"
	listOfAB   = "aaa store\nbbb web\n"
	leftAB     = "aaa store left-down\nbbb web left-down\n"
	byHand     = "Once that is mended, run: ws ubuntu guest docker upgrade after\n"
)

// aptPlan is what apt writes to the hook, for the package lines given.
func aptPlan(setting string, lines ...string) string {
	return "VERSION 3\nAPT::Architecture=amd64\n" + setting + "\n" + strings.Join(lines, "\n") + "\n"
}

const (
	engineLine     = "docker-ce 5:29.1.0-1 amd64 none < 5:29.2.0-1 amd64 none /var/cache/apt/archives/docker-ce.deb"
	containerdLine = "containerd.io 2.2.0-1 amd64 none < 2.2.1-1 amd64 none **CONFIGURE**"
)

// grouped is a machine that shows each docker command's context to on, before its result.
type grouped struct {
	*effecttest.Machine
	on func(ctx context.Context, verb string)
}

func (g grouped) RunGroup(ctx context.Context, name string, args ...string) ([]byte, error) {
	g.on(ctx, args[2])
	return g.Machine.RunGroup(ctx, name, args...)
}

// said returns the lines since the last call.
func said(u Upgrade) string {
	out := u.Out.(*bytes.Buffer) //nolint:forcetypeassert // upgradeOf's own
	defer out.Reset()
	return out.String()
}

// upgradeOf returns an upgrade on a guest whose Docker runs store, web and a docker run --rm.
func upgradeOf() (Upgrade, *effecttest.Machine, *effecttest.Units) {
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"] = 0o755
	m.Results[listsRuns] = effecttest.Result{Out: []byte("ccc\nbbb\naaa\n")}
	m.Results[inspectsAB] = effecttest.Result{Out: []byte("false aaa /store\nfalse bbb /web\ntrue ccc /trial\n")}
	m.Results[listsAll] = effecttest.Result{Out: []byte("ddd\nccc\nbbb\naaa\n")}
	m.Results[stopsAB], m.Results[startsAB] = effecttest.Result{}, effecttest.Result{}
	u := &effecttest.Units{States: map[string]effect.UnitState{service: {Active: true}}}
	return Upgrade{M: m, U: u, Out: &bytes.Buffer{}, Side: "guest"}, m, u
}

// The list is on the disk before the first stop, or a power cut between the two would lose it.
func TestUpgradeStopsAndStartsTheRunningContainers(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{"docker-ce": engineLine, "containerd.io": containerdLine} {
		u, m, _ := upgradeOf()
		if err := u.Before(t.Context(), aptPlan("", line)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := "left running, as docker run --rm deletes one that stops: trial\nstopping for Docker's upgrade: store, web\n"
		if got := said(u); got != want {
			t.Errorf("%s: it says %q, want %q", name, got, want)
		}
		if got := string(m.Files[StoppedFile]); got != listOfAB {
			t.Errorf("%s: the list holds %q, want %q", name, got, listOfAB)
		}
		wrote := slices.IndexFunc(m.Calls, func(c string) bool { return strings.Contains(c, StoppedFile) })
		stopped := slices.Index(m.Calls, "run "+stopsAB)
		if wrote < 0 || stopped < wrote {
			t.Errorf("%s: the calls are %q, want the list written before the stop", name, m.Calls)
		}
		err := u.After(t.Context())
		if got := said(u); err != nil || got != "started again: store, web\n" {
			t.Errorf("%s: the start says %q, %v", name, got, err)
		}
		if _, ok := m.Files[StoppedFile]; ok || !slices.Contains(m.Calls, "run "+startsAB) {
			t.Errorf("%s: the list stands, or nothing started: %q", name, m.Calls)
		}
	}
}

// apt runs the hook around each run of dpkg, a dry one too. Only an upgrade that restarts Docker stops
// a container.
func TestUpgradeLeavesTheContainersOfAnyOtherRun(t *testing.T) {
	t.Parallel()
	for name, plan := range map[string]string{
		"a dry run":               aptPlan("Debug::pkgDPkgPM=1\n", engineLine),
		"another package":         aptPlan("", "docker-ce-cli 1 amd64 none < 2 amd64 none /a.deb"),
		"the first install":       aptPlan("", "docker-ce - - none < 2 amd64 none /a.deb"),
		"a removal":               aptPlan("", "docker-ce 1 amd64 none > - - none **REMOVE**"),
		"a setting's empty value": aptPlan("Debug::pkgDPkgPM=\n", "curl 1 amd64 none < 2 amd64 none /a.deb"),
	} {
		u, m, _ := upgradeOf()
		if err := u.Before(t.Context(), plan); err != nil || len(m.Calls) != 0 {
			t.Errorf("%s: it returns %v, and calls %q", name, err, m.Calls)
		}
	}
}

func TestUpgradeRefusesAPlanItCannotRead(t *testing.T) {
	t.Parallel()
	for _, plan := range []string{"", "/var/cache/apt/archives/docker-ce.deb\n", "VERSION 2\nA=1\n\n" + engineLine + "\n"} {
		u, _, _ := upgradeOf()
		if err := u.Before(t.Context(), plan); err == nil {
			t.Errorf("no error for the plan %q", plan)
		}
	}
}

// apt runs no hook after a failed one before dpkg, so the hook starts the containers itself.
func TestUpgradeWaitsWhereAContainerDoesNotStop(t *testing.T) {
	t.Parallel()
	u, m, _ := upgradeOf()
	m.Results[stopsAB] = effecttest.Result{Err: errors.New("tried to kill store")}
	err := u.Before(t.Context(), aptPlan("", engineLine))
	if err == nil || !strings.Contains(err.Error(), "tried to kill store") {
		t.Errorf("the error is %v, want the stop's", err)
	}
	if _, ok := m.Files[StoppedFile]; ok || !slices.Contains(m.Calls, "run "+startsAB) {
		t.Errorf("the containers are not started again: %q", m.Calls)
	}
}

// A daemon that is down or gives no answer keeps the list and fails no run of apt.
func TestUpgradeKeepsTheListWhereDockerIsDown(t *testing.T) {
	t.Parallel()
	u, m, units := upgradeOf()
	units.States[service] = effect.UnitState{}
	if err := u.Before(t.Context(), aptPlan("", engineLine)); err != nil || len(m.Calls) != 0 {
		t.Errorf("with Docker down the stop returns %v, and calls %q", err, m.Calls)
	}
	want := "left down after Docker's upgrade: store, web: docker.service is down\n" + byHand
	m.Files[StoppedFile] = []byte(listOfAB)
	err := u.After(t.Context())
	if got := said(u); err != nil || got != want || string(m.Files[StoppedFile]) != leftAB {
		t.Errorf("the start says %q, %v, and the list holds %q; want %q", got, err, m.Files[StoppedFile], want)
	}
	units.States[service] = effect.UnitState{Active: true}
	m.Results[listsAll] = effecttest.Result{Err: errors.New("no answer")}
	if err := u.After(t.Context()); err != nil || !strings.Contains(said(u), "no answer\n") || string(m.Files[StoppedFile]) != leftAB {
		t.Errorf("with no answer the start returns %v, and the list holds %q", err, m.Files[StoppedFile])
	}
}

// A list that an earlier run left joins the next upgrade's own. One that runs again is no more left down.
func TestUpgradeAddsToAListThatStands(t *testing.T) {
	t.Parallel()
	u, m, _ := upgradeOf()
	m.Files[StoppedFile] = []byte("ddd cache left-down\naaa store left-down\n")
	if err := u.Before(t.Context(), aptPlan("", engineLine)); err != nil {
		t.Fatal(err)
	}
	if got, want := string(m.Files[StoppedFile]), "ddd cache left-down\naaa store\nbbb web\n"; got != want {
		t.Errorf("the list holds %q, want %q", got, want)
	}
}

func TestUpgradeStartsNoRemovedContainer(t *testing.T) {
	t.Parallel()
	u, m, _ := upgradeOf()
	m.Files[StoppedFile] = []byte(listOfAB)
	m.Results[listsAll] = effecttest.Result{Out: []byte("ddd\n")}
	err := u.After(t.Context())
	if _, ok := m.Files[StoppedFile]; ok || said(u) != "" || err != nil {
		t.Errorf("it returns %v, and the list stands: %t", err, ok)
	}
}

// A list amid an upgrade, or after a power cut, holds none that is left down.
func TestLeftDownNamesWhatDidNotStart(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][]string{"": nil, listOfAB: nil, leftAB: {"store", "web"}, "aaa store\nbbb web left-down\n": {"web"}} {
		if got := LeftDown([]byte(text)); !slices.Equal(got, want) {
			t.Errorf("LeftDown(%q) = %q, want %q", text, got, want)
		}
	}
}

// One container that does not start fails no run of apt, or the night's other upgrades would wait. The
// list keeps it alone, and the next run tries it again.
func TestUpgradeKeepsAContainerThatDoesNotStart(t *testing.T) {
	t.Parallel()
	u, m, _ := upgradeOf()
	m.Files[StoppedFile] = []byte(listOfAB)
	m.Results[startsAB] = effecttest.Result{Out: []byte("aaa\n"), Err: errors.New("port 80 is taken")}
	err := u.After(t.Context())
	want := "left down after Docker's upgrade: web: port 80 is taken\n" + byHand
	if got := said(u); err != nil || got != want || string(m.Files[StoppedFile]) != "bbb web left-down\n" {
		t.Errorf("it says %q, %v, and the list holds %q; want %q", got, err, m.Files[StoppedFile], want)
	}
	m.Results[dockerd+"start bbb"] = effecttest.Result{Out: []byte("bbb\n")}
	err = u.After(t.Context())
	if _, ok := m.Files[StoppedFile]; ok || err != nil || said(u) != "started again: web\n" {
		t.Errorf("once mended, it returns %v, and the list stands: %t", err, ok)
	}
}

// docker container inspect fails where one of its containers is gone, as a docker run --rm that ends
// between the two reads. A second read finds the rest.
func TestUpgradeReadsAgainWhereAContainerEnds(t *testing.T) {
	t.Parallel()
	u, m, _ := upgradeOf()
	whole := m.Results[inspectsAB]
	m.Results[inspectsAB] = effecttest.Result{Out: whole.Out, Err: errors.New("No such container: ccc")}
	inspects := strings.TrimSuffix(inspectsAB, " ccc")
	m.Results[inspects] = effecttest.Result{Out: []byte("false aaa /store\nfalse bbb /web\n")}
	m.After = map[string]map[string]effecttest.Result{inspectsAB: {listsRuns: {Out: []byte("bbb\naaa\n")}}}
	if err := u.Before(t.Context(), aptPlan("", engineLine)); err != nil || !slices.Contains(m.Calls, "run "+stopsAB) {
		t.Errorf("it returns %v, and calls %q; want the stop of store and web", err, m.Calls)
	}
	u, m, _ = upgradeOf()
	m.Results[inspectsAB] = effecttest.Result{Err: errors.New("no answer")}
	if err := u.Before(t.Context(), aptPlan("", engineLine)); err == nil || slices.Contains(m.Calls, "run "+stopsAB) {
		t.Errorf("with no answer twice it returns %v, and calls %q; want an error and no stop", err, m.Calls)
	}
}

// A daemon that hangs lets go of apt, whose lock the hook holds.
func TestUpgradeBoundsEachCommandOfDocker(t *testing.T) {
	t.Parallel()
	u, m, _ := upgradeOf()
	var verbs []string
	u.M = grouped{m, func(ctx context.Context, verb string) {
		verbs = append(verbs, verb)
		if _, ok := ctx.Deadline(); !ok {
			t.Errorf("docker %s has no deadline", verb)
		}
	}}
	if err := errors.Join(u.Before(t.Context(), aptPlan("", engineLine)), u.After(t.Context())); err != nil {
		t.Fatal(err)
	}
	if want := []string{"ps", "container", "stop", "ps", "start"}; !slices.Equal(verbs, want) {
		t.Errorf("docker ran %q, want %q", verbs, want)
	}
}

// The daemon ends a stop whatever its client does, so a signal amid it waits for its end. apt runs no
// second hook then, so the first starts the containers again.
func TestUpgradeStartsTheContainersAfterASignal(t *testing.T) {
	t.Parallel()
	u, m, _ := upgradeOf()
	ctx, cancel := context.WithCancelCause(t.Context())
	cut := errors.New("interrupt")
	u.M = grouped{m, func(run context.Context, verb string) {
		if verb == "stop" {
			cancel(cut)
		}
		if run.Err() != nil {
			t.Errorf("the signal cuts docker %s", verb)
		}
	}}
	err := u.Before(ctx, aptPlan("", engineLine))
	if !errors.Is(err, cut) {
		t.Errorf("the error is %v, want the signal's", err)
	}
	if _, ok := m.Files[StoppedFile]; ok || !slices.Contains(m.Calls, "run "+startsAB) {
		t.Errorf("the containers are not started again: %q", m.Calls)
	}
}
