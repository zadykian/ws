package cli

import (
	"encoding/base64"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	ikewardBin = "/usr/local/sbin/ikeward"
	// ikewardValues are the VPN's values, which vpnHostFiles puts in the VPN's file, so the VPN is on.
	ikewardValues = "---\nWS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\nWS_VPN_FLOORS: [10.20.0.0/16]\n"
	// vpnResolver is the VPN's resolver and domain, which a VPN's file holds beside its floors.
	vpnResolver = "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\n"
	// vpnOff is the host's switch of the VPN, off.
	vpnOff = "WS_VPN: false\n"
	// ikewardInstall is install's command line from those values, on the profile's files in /run.
	ikewardInstall = "run " + ikewardBin + " install --p12 /run/ikeward-profile/vpnclient.p12 --sswan " +
		"/run/ikeward-profile/vpnclient.sswan --dns 10.20.0.53 --domain=example.internal --floor=10.20.0.0/16"
	ikewardPassword = "dummy-password"
)

// exitCode is the error of a command that exits with code.
func exitCode(t *testing.T, code string) error {
	_, err := exec.Command("sh", "-c", "exit "+code).Output() //nolint:gosec // a test runs a shell that exits
	if err == nil {
		t.Fatal("exit " + code + " succeeded")
	}
	return err
}

// ikewardProfile is the env of the secrets task's run, as the task's fnox sets the profile's
// inputs.
var ikewardProfile = map[string]string{"MISE_TASK_NAME": secretsTask,
	ikewardinstall.P12Var: base64.StdEncoding.EncodeToString([]byte("p12")), ikewardinstall.SswanVar: "sswan", ikewardinstall.PasswordVar: ikewardPassword}

// ikewardNoProfile is the env of the secrets task's run whose profile is empty, under a VPN's file
// that an earlier run left.
var ikewardNoProfile = map[string]string{"MISE_TASK_NAME": secretsTask,
	ikewardinstall.P12Var: "", ikewardinstall.SswanVar: "", ikewardinstall.PasswordVar: ""}

// ikewardMachine is a host with ikeward's values.
func ikewardMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs["/etc/ws"] = 0o755
	vpnHostFiles(m, ikewardValues)
	return m
}

// vpnHostFiles puts yml in the host's values file, but its lines of the VPN's keys, which go to the
// VPN's file, where the secrets task writes them.
func vpnHostFiles(m *effecttest.Machine, yml string) {
	own, vpn := splitVPN(yml)
	m.Files[hostVars] = []byte(own)
	if vpn != "" {
		m.Files[values.VPNFile] = []byte(vpn)
	}
}

// hostParsed is the host's values from yml, the VPN's values from its lines of the VPN's keys.
func hostParsed(t *testing.T, yml string) values.Host {
	t.Helper()
	own, vpn := splitVPN(yml)
	h, err := values.ParseHost([]byte(own))
	if err != nil {
		t.Fatal(err)
	}
	var v values.VPN
	if err := yaml.Unmarshal([]byte(vpn), &v); err != nil {
		t.Fatal(err)
	}
	h.Ikeward.DNS, h.Ikeward.Domains, h.Ikeward.Floors = v.DNS, v.Domains, v.Floors
	return h
}

func splitVPN(yml string) (own, vpn string) {
	for _, line := range strings.SplitAfter(yml, "\n") {
		if strings.HasPrefix(line, "WS_VPN_") {
			vpn += line
		} else {
			own += line
		}
	}
	return own, vpn
}

// runIkeward runs ws ubuntu host ikeward with args on m, in a run whose env is env.
func runIkeward(m *effecttest.Machine, env map[string]string, args ...string) (int, string, string) {
	p := clitest.WithEnv(fakeProcess(), env)
	p.Machine, p.Euid = m, 0
	return runWs(p, "", append([]string{"ubuntu", "host", "ikeward"}, args...)...)
}

func TestIkewardInstallCheckRunsTheDryRun(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	m.Results[strings.TrimPrefix(ikewardInstall, "run ")+" --dry-run --exit-code"] = effecttest.Result{
		Out: []byte("write /etc/x\n"), Err: exitCode(t, "4")}
	status, _, stderr := runIkeward(m, ikewardProfile, "install", "--check")
	if status != 1 || !strings.Contains(stderr, "to do: run ikeward install") {
		t.Errorf("status = %d, stderr %q; want install to do", status, stderr)
	}
	if slices.Contains(m.Calls, ikewardInstall+" --exit-code") {
		t.Errorf("calls %q; --check ran install", m.Calls)
	}
	if !slices.Equal(m.Inputs, []string{ikewardPassword}) {
		t.Errorf("inputs %d, want the password on the dry run's stdin alone", len(m.Inputs))
	}
}

func TestIkewardInstallWritesNoProfileAfter(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	m.Results[strings.TrimPrefix(ikewardInstall, "run ")+" --dry-run --exit-code"] = effecttest.Result{Err: exitCode(t, "4")}
	m.Results[strings.TrimPrefix(ikewardInstall, "run ")+" --exit-code"] = effecttest.Result{}
	status, stdout, stderr := runIkeward(m, ikewardProfile, "install")
	if status != 0 {
		t.Fatalf("status = %d, stderr %q", status, stderr)
	}
	if !slices.Contains(m.Calls, ikewardInstall+" --exit-code") {
		t.Errorf("calls %q, want install run", m.Calls)
	}
	if last := m.Calls[len(m.Calls)-1]; last != "root rm -rf -- /run/ikeward-profile" {
		t.Errorf("last call %q, want the profile's files removed", last)
	}
	if strings.Contains(strings.Join(m.Calls, "\n")+stdout+stderr, ikewardPassword) {
		t.Error("a call or the output shows the password")
	}
}

func TestIkewardInstallNeedsTheProfile(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	status, _, stderr := runIkeward(m, ikewardNoProfile, "install", "--check")
	if status != 1 || !strings.Contains(stderr, "WS_VPN_P12 or WS_VPN_SSWAN is empty") {
		t.Errorf("status = %d, stderr %q; want the profile missing", status, stderr)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, ikewardBin) }) {
		t.Errorf("calls %q; want no run of ikeward", m.Calls)
	}
	for name, files := range map[string]func(){
		"no VPN's file": func() { delete(m.Files, values.VPNFile) },
		"WS_VPN false":  func() { vpnHostFiles(m, ikewardValues+vpnOff) },
	} {
		m = ikewardMachine()
		files()
		if status, _, stderr := runIkeward(m, ikewardProfile, "install"); status != 1 || !strings.Contains(stderr, "the VPN is off") {
			t.Errorf("%s: status = %d, stderr %q; want the VPN off", name, status, stderr)
		}
	}
}

func TestIkewardCheckNeedsTheProfile(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	status, _, stderr := runIkeward(m, ikewardNoProfile, "check")
	if status != 1 || !strings.Contains(stderr, "WS_VPN_P12 or WS_VPN_SSWAN is empty") {
		t.Errorf("no profile: status = %d, stderr %q", status, stderr)
	}
	// A run without the secrets, and one with a profile, pass.
	for _, env := range []map[string]string{nil, ikewardProfile} {
		m = ikewardMachine()
		if status, stdout, stderr := runIkeward(m, env, "check"); status != 0 || stdout != "" || stderr != "" {
			t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
		}
		if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, ikewardBin) }) || len(m.Inputs) != 0 {
			t.Errorf("calls %q, %d inputs; want no run of ikeward", m.Calls, len(m.Inputs))
		}
	}
}

// A run without the secrets key env leaves the VPN alone: install plans nothing and runs no
// ikeward.
func TestIkewardInstallWithoutTheSecretsKeepsTheVPN(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	status, _, stderr := runIkeward(m, nil, "install", "--check")
	if status != 0 || !strings.Contains(stderr, "the VPN stays unchanged") {
		t.Errorf("status = %d, stderr %q; want the VPN kept", status, stderr)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, ikewardBin) }) || len(m.Inputs) != 0 {
		t.Errorf("calls %q, %d inputs; want no run of ikeward", m.Calls, len(m.Inputs))
	}
}

func TestIkewardWaitGivesUp(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	m.Results[ikewardBin+" status"] = effecttest.Result{Err: exitCode(t, "1")}
	p := clitest.WithEnv(fakeProcess(), ikewardProfile)
	p.Machine = m
	c := newIkewardWaitCmd(p, 2, time.Millisecond)
	var out strings.Builder
	c.SetOut(&out)
	c.SetErr(&out)
	c.SetArgs(nil)
	err := c.ExecuteContext(t.Context())
	if err == nil || !strings.Contains(err.Error(), "not up after 2 tries") {
		t.Errorf("wait = %v, want it to give up after 2 tries", err)
	}
	// One read to plan, then two tries.
	if n := strings.Count(strings.Join(m.Calls, "\n"), ikewardBin+" status"); n != 3 {
		t.Errorf("status ran %d times, want 3", n)
	}
}

func TestIkewardWaitDoneWhereUp(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	m.Results[ikewardBin+" status"] = effecttest.Result{}
	if status, _, stderr := runIkeward(m, nil, "wait"); status != 0 || stderr != "" {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
}

// The run state's check is due where the VPN is down in a run with the secrets. A run without them
// installs no VPN, so there the check passes, and the run neither waits nor fails.
func TestIkewardWaitCheckWantsTheSecrets(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	m.Results[ikewardBin+" status"] = effecttest.Result{Err: exitCode(t, "1")}
	if status, _, stderr := runIkeward(m, ikewardProfile, "wait", "--check"); status != 1 || !strings.Contains(stderr, "to do: wait for the VPN") {
		t.Errorf("with the secrets: status = %d, stderr %q; want the wait to do", status, stderr)
	}
	if status, _, stderr := runIkeward(m, nil, "wait", "--check"); status != 0 || !strings.Contains(stderr, "waits for none") {
		t.Errorf("without the secrets: status = %d, stderr %q; want no wait, said", status, stderr)
	}
}

// ikeward reads the profile's inputs in the secrets task's run alone, as the git proxy reads its
// own. A shell's stale values in another run leave the VPN unchanged, and the check and the wait
// pass.
func TestIkewardOutsideTheTaskKeepsTheVPN(t *testing.T) {
	t.Parallel()
	for _, task := range []string{"", "bootstrap"} {
		for _, inputs := range []map[string]string{ikewardProfile, ikewardNoProfile} {
			env := maps.Clone(inputs)
			env["MISE_TASK_NAME"] = task
			m := ikewardMachine()
			m.Results[ikewardBin+" status"] = effecttest.Result{Err: exitCode(t, "1")}
			if status, _, stderr := runIkeward(m, env, "install", "--check"); status != 0 || !strings.Contains(stderr, "the VPN stays unchanged") {
				t.Errorf("task %q: install: status = %d, stderr %q; want the VPN kept", task, status, stderr)
			}
			if status, _, stderr := runIkeward(m, env, "check"); status != 0 || stderr != "" {
				t.Errorf("task %q: check: status = %d, stderr %q; want a pass", task, status, stderr)
			}
			if status, _, stderr := runIkeward(m, env, "wait", "--check"); status != 0 || !strings.Contains(stderr, "waits for none") {
				t.Errorf("task %q: wait: status = %d, stderr %q; want no wait", task, status, stderr)
			}
			if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, ikewardBin+" install") }) || len(m.Inputs) != 0 {
				t.Errorf("task %q: calls %q, %d inputs; want no install of ikeward", task, m.Calls, len(m.Inputs))
			}
		}
	}
}
