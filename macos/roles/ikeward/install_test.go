package ikeward_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
)

// The lines of an install for the server lab: the run directory's and ikeward's own.
const (
	rmLine      = "root rm -rf -- " + ikeward.RunDir
	mkdirLine   = "root mkdir -m 700 -- " + ikeward.RunDir
	p12Line     = "write root " + ikeward.RunDir + "/lab.p12 600"
	sswanLine   = "write root " + ikeward.RunDir + "/lab.sswan 600"
	installLine = "/usr/local/sbin/ikeward install --p12 " + ikeward.RunDir + "/lab.p12 --sswan " +
		ikeward.RunDir + "/lab.sswan --dns 10.0.0.53 --domain=corp.example --floor=10.0.0.0/8 --floor=172.16.0.0/12"
	password = "the-p12-password"
)

// profile is the profile as the secrets give it.
var profile = ikeward.Profile{P12: []byte("p12 bytes"), Sswan: []byte(`{"uuid": "x"}`), Password: []byte(password)}

// installer is the install for lab on m, its output in out.
func installer(m *effecttest.Machine, out *bytes.Buffer) ikeward.Install {
	return ikeward.Install{M: m, Out: out, Name: "lab", DNS: "10.0.0.53", Domains: []string{"corp.example"},
		Floors: []string{"10.0.0.0/8", "172.16.0.0/12"}}
}

func TestInstallTakesItsStepsInOrder(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[installLine] = effecttest.Result{Out: []byte("wrote /etc/ikeward\n")}
	var out bytes.Buffer
	if err := installer(m, &out).Run(context.Background(), profile); err != nil {
		t.Fatalf("Run = %v", err)
	}
	want := []string{rmLine, mkdirLine, p12Line, sswanLine, "root " + installLine, rmLine}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("Run's calls are\n%q, want\n%q", m.Calls, want)
	}
	if out.String() != "wrote /etc/ikeward\n" || len(m.Files) != 0 {
		t.Errorf("Run printed %q and left %q, want ikeward's output and no file", out.String(), m.Files)
	}
}

// The password reaches ikeward on its standard input, and nowhere else: not a file that ikeward's
// install sees in the run directory either, which the final removal empties.
func TestInstallGivesThePasswordOnStandardInputAlone(t *testing.T) {
	m := &atInstall{Machine: effecttest.NewMachine()}
	var seen string
	m.at = func(context.Context) error {
		for path, data := range m.Files {
			seen += path + string(data)
		}
		return nil
	}
	m.Results[installLine] = effecttest.Result{Err: errors.New("exit status 1: bad profile")}
	var out bytes.Buffer
	i := installer(m.Machine, &out)
	i.M = m
	err := i.Run(context.Background(), profile)
	if !slices.Equal(m.Inputs, []string{password}) {
		t.Errorf("the inputs are %q, want the password alone", m.Inputs)
	}
	if !strings.Contains(seen, "p12 bytes") {
		t.Fatalf("the files seen at install are %q, want the profile's files", seen)
	}
	seen += strings.Join(m.Calls, "\n") + out.String() + err.Error()
	if strings.Contains(seen, password) {
		t.Errorf("the password reached a call, a file, the output or the error: %q", seen)
	}
}

func TestInstallPassesDryRunToIkeward(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[installLine+" --dry-run"] = effecttest.Result{}
	i := installer(m, &bytes.Buffer{})
	i.DryRun = true
	if err := i.Run(context.Background(), profile); err != nil {
		t.Fatalf("Run = %v", err)
	}
	if !slices.Contains(m.Calls, "root "+installLine+" --dry-run") || !slices.Contains(m.Calls, p12Line) {
		t.Errorf("a dry run's calls are %q, want the files written and ikeward's --dry-run", m.Calls)
	}
}

func TestInstallRemovesTheDirectoryWhereIkewardFails(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[installLine] = effecttest.Result{Err: errors.New("exit status 2: --floor is a /32")}
	err := installer(m, &bytes.Buffer{}).Run(context.Background(), profile)
	if err == nil || !strings.Contains(err.Error(), "--floor is a /32") ||
		!strings.Contains(err.Error(), "run ws macos ikeward install again") {
		t.Errorf("Run = %v; want ikeward's refusal and what to do", err)
	}
	if last := m.Calls[len(m.Calls)-1]; last != rmLine {
		t.Errorf("the last call is %q, want the directory's removal", last)
	}
}

// atInstall is a machine that runs at when ikeward's install starts, and records whether each root
// command ran on an ended context.
type atInstall struct {
	*effecttest.Machine
	at    func(context.Context) error
	ended []bool
}

func (a *atInstall) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	a.ended = append(a.ended, ctx.Err() != nil)
	return a.Machine.RunRoot(ctx, name, args...)
}

func (a *atInstall) RunRootInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	out, err := a.Machine.RunRootInput(ctx, stdin, name, args...)
	return out, errors.Join(err, a.at(ctx))
}

// A Ctrl-C ends the context while ikeward runs: the directory still goes.
func TestInstallRemovesTheDirectoryWhereTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	m := &atInstall{Machine: effecttest.NewMachine(), at: func(ctx context.Context) error { cancel(); return ctx.Err() }}
	i := installer(m.Machine, &bytes.Buffer{})
	i.M = m
	if err := i.Run(ctx, profile); !errors.Is(err, context.Canceled) {
		t.Errorf("Run = %v, want the context's end", err)
	}
	if m.Calls[len(m.Calls)-1] != rmLine || !slices.Equal(m.ended, []bool{false, false, false}) {
		t.Errorf("calls %q on ended contexts %v; want the last rm on a live one", m.Calls, m.ended)
	}
}

// A crash leaves the files of an earlier run, which go before the new directory comes.
func TestInstallRemovesWhatAnEarlierRunLeft(t *testing.T) {
	there := map[string]string{}
	m := &atInstall{Machine: effecttest.NewMachine()}
	m.at = func(context.Context) error {
		for path, data := range m.Files {
			there[path] = string(data)
		}
		return nil
	}
	m.Results[installLine] = effecttest.Result{}
	m.Files[ikeward.RunDir+"/old.p12"] = []byte("old")
	m.Dirs[ikeward.RunDir] = 0o755
	i := installer(m.Machine, &bytes.Buffer{})
	i.M = m
	if err := i.Run(context.Background(), profile); err != nil {
		t.Fatalf("Run = %v", err)
	}
	want := map[string]string{ikeward.RunDir + "/lab.p12": "p12 bytes", ikeward.RunDir + "/lab.sswan": `{"uuid": "x"}`}
	if !maps.Equal(there, want) {
		t.Errorf("ikeward's install saw %q, want %q", there, want)
	}
}

func TestInstallStopsWhereTheLeftoverStays(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results["rm -rf -- "+ikeward.RunDir] = effecttest.Result{Err: errors.New("sudo: a password is required")}
	err := installer(m, &bytes.Buffer{}).Run(context.Background(), profile)
	if err == nil || !strings.Contains(err.Error(), "sudo rm -rf -- "+ikeward.RunDir) {
		t.Errorf("Run = %v; want the leftover's removal named, as by hand", err)
	}
	if !slices.Equal(m.Calls, []string{rmLine}) {
		t.Errorf("Run's calls are %q; want the leftover's removal alone", m.Calls)
	}
}

func TestInstallRefusesAnEmptyInputBeforeSudo(t *testing.T) {
	for _, p := range []ikeward.Profile{
		{Sswan: profile.Sswan, Password: profile.Password},
		{P12: profile.P12, Password: profile.Password},
		{P12: profile.P12, Sswan: profile.Sswan},
	} {
		m := effecttest.NewMachine()
		err := installer(m, &bytes.Buffer{}).Run(context.Background(), p)
		if err == nil || !strings.Contains(err.Error(), "fnox -P HOSTNAME set") || len(m.Calls) != 0 {
			t.Errorf("Run = %v, calls %q; want the set named and no call", err, m.Calls)
		}
	}
}
