package kind

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	sealedPath = "/etc/credstore.encrypted/ws-a"
	openLine   = "systemd-creds decrypt --name=ws-a --newline=no " + sealedPath + " -"
	sealSpec   = "[credential.ws-a]\nenvvar = \"A_TOKEN\"\nhint = \"run the reset\"\n"
)

// credentialEnv is a machine's env whose run hides A_TOKEN, set to value where set holds.
func credentialEnv(value string, set bool) (Env, *effecttest.Machine) {
	e, m, _, _ := testEnv()
	e.Hidden = []string{"A_TOKEN"}
	e.LookupEnv = func(name string) (string, bool) { return value, set && name == "A_TOKEN" }
	m.Dirs[SealedDir] = 0o700
	return e, m
}

// sealLine is systemd-creds' seal of the input by key, on stdin.
func sealLine(key string) string {
	return "systemd-creds encrypt --with-key=" + key + " --name=ws-a - -"
}

// A missing credential is sealed by the TPM and the host's key where the machine has a TPM, and
// by the host's key alone where not. The value goes on stdin, and no headline holds it.
func TestCredentialSealsWhereMissingByTheFactsKey(t *testing.T) {
	t.Parallel()
	for tpm, key := range map[bool]string{false: "host", true: "host+tpm2"} {
		e, m := credentialEnv("made-up-value", true)
		if tpm {
			m.Files[TPMDevice] = nil
		}
		m.Results[sealLine(key)] = effecttest.Result{Out: []byte("sealed")}
		units := loadOne(t, e, sealSpec, nil)
		got := headlines(t, units[0].Step)
		if want := "seal A_TOKEN as " + sealedPath + ", by the key " + key; !slices.Equal(got, []string{want}) {
			t.Errorf("tpm %v: plan = %q, want %q", tpm, got, want)
		}
		if err := applyOnce(t, units[0].Step); err != nil {
			t.Fatal(err)
		}
		if string(m.Files[sealedPath]) != "sealed" || m.Modes[sealedPath] != 0o600 || !slices.Equal(m.Inputs, []string{"made-up-value"}) {
			t.Errorf("tpm %v: file %q mode %o, inputs %q", tpm, m.Files[sealedPath], m.Modes[sealedPath], m.Inputs)
		}
		for _, call := range m.Calls {
			if strings.Contains(call, "made-up-value") {
				t.Errorf("a call holds the value: %s", call)
			}
		}
	}
}

// Each seal differs, so the plan opens the credential and compares what it holds.
func TestCredentialPlansNothingWhereItsValueMatches(t *testing.T) {
	t.Parallel()
	e, m := credentialEnv("made-up-value", true)
	m.Files[sealedPath], m.Modes[sealedPath] = []byte("sealed"), 0o600
	m.Results[openLine] = effecttest.Result{Out: []byte("made-up-value")}
	units := loadOne(t, e, sealSpec, nil)
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("plan = %q, want none", got)
	}
}

func TestCredentialSealsAnewWhereItsValueDiffers(t *testing.T) {
	t.Parallel()
	e, m := credentialEnv("made-up-value", true)
	m.Files[sealedPath], m.Modes[sealedPath] = []byte("sealed"), 0o600
	m.Results[openLine] = effecttest.Result{Out: []byte("another-value")}
	units := loadOne(t, e, sealSpec, nil)
	got := headlines(t, units[0].Step)
	if want := "seal A_TOKEN anew as " + sealedPath + ", by the key host"; !slices.Equal(got, []string{want}) {
		t.Errorf("plan = %q, want %q", got, want)
	}
}

// A credential that does not open fails the plan, names its reset, and stays: a new seal over it
// would hide a TPM gone.
func TestCredentialThatDoesNotOpenFailsAndStays(t *testing.T) {
	t.Parallel()
	e, m := credentialEnv("made-up-value", true)
	m.Files[sealedPath], m.Modes[sealedPath] = []byte("sealed"), 0o600
	m.Results[openLine] = effecttest.Result{Err: errors.New("the seal does not open")}
	units := loadOne(t, e, sealSpec, nil)
	err := applyOnce(t, units[0].Step)
	if err == nil || !strings.Contains(err.Error(), "does not open") || !strings.HasSuffix(err.Error(), ": run the reset") {
		t.Errorf("apply = %v, want a failure that names the reset", err)
	}
	if string(m.Files[sealedPath]) != "sealed" {
		t.Errorf("the credential holds %q, want it kept", m.Files[sealedPath])
	}
}

func TestCredentialOfAnEmptyInputIsRemoved(t *testing.T) {
	t.Parallel()
	e, m := credentialEnv("", true)
	m.Files[sealedPath] = []byte("sealed")
	units := loadOne(t, e, sealSpec, nil)
	if err := applyOnce(t, units[0].Step); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files[sealedPath]; ok {
		t.Error("the credential stays, want it removed")
	}
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// A run without the inputs, as one outside the task, keeps the credential and reads nothing.
func TestCredentialWithoutTheInputPlansNothing(t *testing.T) {
	t.Parallel()
	e, m := credentialEnv("", false)
	m.Files[sealedPath] = []byte("sealed")
	units := loadOne(t, e, sealSpec, nil)
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("plan = %q, want none", got)
	}
	if slices.Contains(m.Calls, "run "+openLine) {
		t.Errorf("calls %q, want no decrypt", m.Calls)
	}
}

// A link fails before a decrypt or a removal, whatever the input holds. A run without the input
// still plans nothing.
func TestCredentialRefusesALink(t *testing.T) {
	t.Parallel()
	for value, set := range map[string]bool{"made-up-value": true, "": true, "unset": false} {
		e, m := credentialEnv(value, set)
		m.Files["/srv/target"], m.Links[sealedPath] = []byte("sealed"), "/srv/target"
		m.Results[openLine] = effecttest.Result{Out: []byte(value)}
		units := loadOne(t, e, sealSpec, nil)
		err := applyOnce(t, units[0].Step)
		if set && (err == nil || !strings.Contains(err.Error(), sealedPath+" is a link to /srv/target")) {
			t.Errorf("input %q: apply = %v, want the link refused by name", value, err)
		}
		if !set && err != nil {
			t.Errorf("no input: apply = %v, want nothing planned", err)
		}
		if calls := slices.DeleteFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "stat ") }); len(calls) != 0 {
			t.Errorf("input %q, set %t: calls %q, want none but a look at the path", value, set, calls)
		}
	}
}

func TestCredentialSetsItsModeBack(t *testing.T) {
	t.Parallel()
	e, m := credentialEnv("made-up-value", true)
	m.Files[sealedPath], m.Modes[sealedPath] = []byte("sealed"), 0o644
	m.Results[openLine] = effecttest.Result{Out: []byte("made-up-value")}
	units := loadOne(t, e, sealSpec, nil)
	if err := applyOnce(t, units[0].Step); err != nil || m.Modes[sealedPath] != 0o600 {
		t.Errorf("apply = %v, mode %o; want 0600", err, m.Modes[sealedPath])
	}
}

// A credential seals an input of the run alone: a variable that the side does not hide holds a
// shell's value, never the run's.
func TestCredentialRefusesAnInputThatTheSideDoesNotHide(t *testing.T) {
	t.Parallel()
	e, _ := credentialEnv("", false)
	//nolint:gosec // specs of a unit, which name no secret
	for spec, want := range map[string]string{
		"[credential.ws-a]\nenvvar = \"B_TOKEN\"\n": "envvar B_TOKEN is no input that the side hides",
		"[credential.ws-a]\n":                       "a credential takes envvar",
	} {
		if _, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": spec})); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("load of %q = %v, want %q", spec, err, want)
		}
	}
	e.Hidden = nil
	units := loadOne(t, e, "[credential.ws-a]\nenvvar = \"B_TOKEN\"\n", nil)
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("a side that hides nothing plans %q, want none", got)
	}
}
