package effecttest_test

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const queryFormat = "${Package} ${Version} ${db:Status-Abbrev}\n"

func query(m *effecttest.Machine, names ...string) ([]byte, error) {
	args := append([]string{"-W", "-f", queryFormat}, names...)
	return m.Run(context.Background(), "dpkg-query", args...)
}

func TestMachineAnswersDpkgQueryInNameOrder(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Packages = effecttest.Packages{"rex": {"1.0.1", "ii"}, "curl": {"8.1", "rc"}}
	out, err := query(m, "rex", "curl")
	if err != nil {
		t.Fatal(err)
	}
	if want := "curl 8.1 rc \nrex 1.0.1 ii \n"; string(out) != want {
		t.Errorf("out %q, want %q", out, want)
	}
}

func TestMachineDpkgQueryPrintsTheRestAndExitsOne(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Packages = effecttest.Packages{"rex": {"1.0.1", "ii"}}
	out, err := query(m, "rex", "absent")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Errorf("err %v, want exit 1", err)
	}
	if want := "rex 1.0.1 ii \n"; string(out) != want {
		t.Errorf("out %q, want %q", out, want)
	}
}

func TestMachineDpkgQueryNeedsATableAndAResultWins(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	if _, err := query(m, "rex"); err == nil {
		t.Error("a nil table answered")
	}
	m.Packages = effecttest.Packages{"rex": {"1.0.1", "ii"}}
	m.Results["dpkg-query -W -f "+queryFormat+" rex"] = effecttest.Result{Out: []byte("line")}
	if out, _ := query(m, "rex"); string(out) != "line" {
		t.Errorf("out %q, want the Results line", out)
	}
}

func TestMachineDpkgQueryMatchesGlobsOncePerPackage(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Packages = effecttest.Packages{"linux-image-6.8": {"6.8", "ii"}, "linux-image-6.9": {"6.9", "rc"}, "rex": {"1.0.1", "ii"}}
	out, err := query(m, "linux-image-*", "linux-image-6.8", "rex")
	if err != nil {
		t.Fatal(err)
	}
	if want := "linux-image-6.8 6.8 ii \nlinux-image-6.9 6.9 rc \nrex 1.0.1 ii \n"; string(out) != want {
		t.Errorf("out %q, want %q", out, want)
	}
	if _, err := query(m, "nothing-*"); err == nil {
		t.Error("a glob with no match ended with no error")
	}
}

func TestMachineDpkgQueryRefusesAnUnknownField(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Packages = effecttest.Packages{}
	if _, err := m.Run(context.Background(), "dpkg-query", "-W", "-f", "${Depends}", "rex"); err == nil {
		t.Error("an unknown field was answered")
	}
}
