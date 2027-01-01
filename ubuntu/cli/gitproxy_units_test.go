package cli

import (
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	gitProxySocketFile  = "/etc/systemd/system/ws-git-proxy.socket"
	gitProxyServiceFile = "/etc/systemd/system/ws-git-proxy.service"
	// gitProxyTwo lists ci and lab.
	gitProxyTwo = guestsFile + "  - {name: ci, address: 10.99.9.11, cpu: 2, memory: 4GiB, disk: 100GiB, docker: 100GiB}\n"
	// gitProxySocksCheck and gitProxyAgeCheck start the live commands of the role's two services.
	gitProxySocksCheck = "sh -c for s; do [ -S "
	gitProxyAgeCheck   = "sh -c readlink \"/proc/$(systemctl show -P MainPID ws-git-proxy.service)/exe\""
)

// gitProxyMachine is a host of the values yml whose sockets are there, and whose git proxy runs the
// ws in place with the store's credentials.
func gitProxyMachine(yml string) *effecttest.Machine {
	m := effecttest.NewMachine()
	vpnHostFiles(m, yml)
	m.Dirs["/etc/systemd/system"] = 0o755
	m.Results["ip -j -4 address show scope global"] = effecttest.Result{Out: []byte("[]")}
	m.Results["true"] = effecttest.Result{}
	m.Results["readlink -f /usr/local/bin/ws"] = effecttest.Result{Out: []byte("/usr/local/bin/ws\n")}
	m.Starts[gitProxySocksCheck] = effecttest.Result{}
	m.Starts[gitProxyAgeCheck] = effecttest.Result{Out: []byte("/usr/local/bin/ws\n")}
	return m
}

// gitProxySpecs loads the host's specs from m's values, on systemd's units u.
func gitProxySpecs(t *testing.T, m *effecttest.Machine, u *effecttest.Units) []kind.Unit {
	t.Helper()
	h, err := values.LoadHost(m, hostVars)
	if err != nil {
		t.Fatal(err)
	}
	return loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: h, Side: "host", Self: selfPath})
}

// The git proxy stands, with its credentials and servers, before the guests' setups, which clone
// through it, and after the agents' keys, whose `/run/ws/guests` it needs.
func TestTheGitProxyComesBeforeTheGuests(t *testing.T) {
	t.Parallel()
	before(t, "state/sshagent-keys", "service/gitproxy")
	for _, name := range []string{"ws-github-app-private-key", "ws-git-tokens", "ws-github-review-app-private-key"} {
		before(t, "credential/"+name, "service/gitproxy")
	}
	before(t, "service/gitproxy", "service/gitproxy-daemon", "state/gitproxy-servers", "state/incus-guests")
	before(t, "service/gitproxy-daemon", "state/gitproxy-servers")
}

// One socket unit holds two sockets of each guest's, and one service answers on them all, with every
// credential and the reviewer's name. A second run changes nothing.
func TestTheGitProxyServesEveryGuest(t *testing.T) {
	t.Parallel()
	m, u := gitProxyMachine(gitProxyTwo), &effecttest.Units{}
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_REVIEW: {}\n")
	specs := gitProxySpecs(t, m, u)
	applyUnit(t, specs, "service/gitproxy")
	applyUnit(t, specs, "service/gitproxy-daemon")
	want := "[Socket]\nListenStream=/run/ws/guests/lab/git-proxy-gh.sock\nListenStream=/run/ws/guests/lab/git-proxy-git.sock\n" +
		"ListenStream=/run/ws/guests/ci/git-proxy-gh.sock\nListenStream=/run/ws/guests/ci/git-proxy-git.sock\nSocketMode=0666\n"
	if got := string(m.Files[gitProxySocketFile]); !strings.Contains(got, want) {
		t.Errorf("%s:\n%s\nwant in it:\n%s", gitProxySocketFile, got, want)
	}
	service := string(m.Files[gitProxyServiceFile])
	for _, line := range []string{"ExecStart=/usr/local/bin/ws ubuntu host gitproxy serve", "LoadCredentialEncrypted=ws-github-app-private-key",
		"LoadCredentialEncrypted=ws-github-review-app-private-key", "LoadCredentialEncrypted=ws-git-tokens", "Environment=WS_GIT_PROXY_REVIEWER=lab",
		"RestartSec=5", "WantedBy=multi-user.target"} {
		if !slices.Contains(strings.Split(service, "\n"), line) {
			t.Errorf("%s has no line %q:\n%s", gitProxyServiceFile, line, service)
		}
	}
	if strings.Contains(service, "WS_GIT_PROXY_ALLOW") {
		t.Errorf("%s allows a range with the VPN off:\n%s", gitProxyServiceFile, service)
	}
	for _, name := range []string{"ws-git-proxy.socket", "ws-git-proxy.service"} {
		if st := u.States[name]; !st.Active || !st.Enabled {
			t.Errorf("%s is %+v, want it enabled and active", name, st)
		}
	}
	for _, name := range []string{"service/gitproxy", "service/gitproxy-daemon", "state/gitproxy-links"} {
		if got := applyUnit(t, gitProxySpecs(t, m, u), name); len(got) != 0 {
			t.Errorf("the second run of %s: %q, want nothing", name, got)
		}
	}
}

// A host whose VPN is on dials the floors, by systemd's filter and by the git proxy's own dialer.
func TestTheGitProxyDialsTheFloorsOfAVPNThatIsOn(t *testing.T) {
	t.Parallel()
	const floors = "WS_VPN_FLOORS: [10.20.0.0/16, 10.30.0.0/16]\n"
	for yml, allowed := range map[string]bool{guestsFile + vpnOn + floors + vpnResolver: true, guestsFile + floors + vpnResolver: false} {
		m := gitProxyMachine(yml)
		applyUnit(t, gitProxySpecs(t, m, &effecttest.Units{}), "service/gitproxy")
		const want = "\nIPAddressAllow=10.20.0.0/16 10.30.0.0/16\nEnvironment=\"WS_GIT_PROXY_ALLOW=10.20.0.0/16 10.30.0.0/16\"\n"
		if got := string(m.Files[gitProxyServiceFile]); strings.Contains(got, want) != allowed || strings.Contains(got, "10.20.") != allowed {
			t.Errorf("the VPN on %t: the service %q, want the floors %t", allowed, got, allowed)
		}
	}
}

// A guest whose own values do not read fails the plan, so that a reviewer whose file turned bad
// never mints as the author.
func TestTheGitProxyFailsOnAGuestsBadFile(t *testing.T) {
	t.Parallel()
	m, u := gitProxyMachine(guestsFile), &effecttest.Units{}
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_REVIEW: {}\n")
	applyUnit(t, gitProxySpecs(t, m, u), "service/gitproxy")
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_REVIEW: {parallel: 0}\n")
	specs := gitProxySpecs(t, m, u)
	at := slices.IndexFunc(specs, func(s kind.Unit) bool { return s.Name == "service/gitproxy" })
	if _, err := specs[at].Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "WS_REVIEW.parallel is 0") {
		t.Errorf("plan = %v, want the reason of lab's bad file", err)
	}
	if got := string(m.Files[gitProxyServiceFile]); !strings.Contains(got, "Environment=WS_GIT_PROXY_REVIEWER=lab\n") {
		t.Errorf("the service lost its reviewer: %q", got)
	}
}

// A socket whose file went restarts the socket unit. A process of a replaced ws, or with another
// credential than the store's, restarts the service alone.
func TestTheGitProxyRestartsOnWhatItLacks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ unit, check, prints, restarts string }{
		{"service/gitproxy", gitProxySocksCheck, "/run/ws/guests/lab/git-proxy-gh.sock is missing\n", "ws-git-proxy.socket"},
		{"service/gitproxy-daemon", gitProxyAgeCheck, "/usr/local/bin/ws (deleted)\n", "ws-git-proxy.service"},
		{"service/gitproxy-daemon", gitProxyAgeCheck, "/usr/local/bin/ws\nws-git-tokens left the store\n", "ws-git-proxy.service"},
	} {
		m, u := gitProxyMachine(guestsFile), &effecttest.Units{}
		specs := gitProxySpecs(t, m, u)
		applyUnit(t, specs, "service/gitproxy")
		applyUnit(t, specs, "service/gitproxy-daemon")
		u.Calls = nil
		m.Starts[tc.check] = effecttest.Result{Out: []byte(tc.prints)}
		applyUnit(t, specs, tc.unit)
		if want := []string{"restart " + tc.restarts}; !slices.Equal(u.Calls, want) {
			t.Errorf("with %q, systemd got %q, want %q", tc.prints, u.Calls, want)
		}
	}
}

// An empty list leaves no file of the two units and runs neither. The links that [Install] made go
// too, as systemd finds no unit to disable once its file is gone.
func TestTheGitProxyOfNoGuestIsGone(t *testing.T) {
	t.Parallel()
	m, u := gitProxyMachine(guestsFile), &effecttest.Units{}
	units := []string{"service/gitproxy", "service/gitproxy-daemon", "state/gitproxy-links"}
	for _, name := range units {
		applyUnit(t, gitProxySpecs(t, m, u), name)
	}
	m.Files[hostVars] = []byte("WS_SLOT: 9\nWS_INCUS_GUESTS: []\n")
	const links = "/etc/systemd/system/sockets.target.wants/ws-git-proxy.socket /etc/systemd/system/multi-user.target.wants/ws-git-proxy.service"
	m.Starts[asRoot+"sh -c for l; do [ ! -L "] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results[asRoot+"rm -f -- "+links] = effecttest.Result{}
	for _, name := range units {
		applyUnit(t, gitProxySpecs(t, m, u), name)
	}
	for _, file := range []string{gitProxySocketFile, gitProxyServiceFile} {
		if text, ok := m.Files[file]; ok {
			t.Errorf("%s stays: %q", file, text)
		}
	}
	for _, name := range []string{"ws-git-proxy.socket", "ws-git-proxy.service"} {
		if u.States[name].Active {
			t.Errorf("%s runs, want it stopped", name)
		}
	}
	if !slices.ContainsFunc(m.Calls, func(call string) bool { return strings.HasSuffix(call, "rm -f -- "+links) }) {
		t.Errorf("calls %q remove no link", m.Calls)
	}
}

// script gives the shell script of the role's spec whose text holds part.
func script(t *testing.T, part string) string {
	t.Helper()
	text, err := os.ReadFile(rolesDir + "/gitproxy/units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, found := range regexp.MustCompile(`(?s)"sh", "-c", (?:'''\n(.*?)'''|'(.*?)')`).FindAllStringSubmatch(string(text), -1) {
		if s := found[1] + found[2]; strings.Contains(s, part) {
			return s
		}
	}
	t.Fatalf("no script holds %q", part)
	return ""
}

// shell runs the script with args and gives what it prints. A script that fails would count as a
// restart due on each run.
func shell(t *testing.T, path, script string, args ...string) string {
	t.Helper()
	c := exec.CommandContext(t.Context(), "/bin/sh", append([]string{"-c", script, "sh"}, args...)...) //nolint:gosec // G204: the role's own script
	c.Env = []string{"PATH=" + path}
	out, err := c.Output()
	if err != nil {
		t.Errorf("sh -c %q with %q: %v", script, args, err)
	}
	return string(out)
}

// The script prints the running binary, then each credential that the service holds older than the
// store, holds though the store lacks it, or lacks though the store has it. Here the running
// process is the test's own.
func TestTheGitProxyComparesItsCredentialsWithTheStore(t *testing.T) {
	t.Parallel()
	bin, held, store := t.TempDir(), t.TempDir(), t.TempDir()
	stand := "#!/bin/sh\necho " + strconv.Itoa(os.Getpid()) + "\n"
	if err := os.WriteFile(filepath.Join(bin, "systemctl"), []byte(stand), 0o700); err != nil { //nolint:gosec // G306: a program the test runs
		t.Fatal(err)
	}
	now := time.Now()
	put := func(dir, name string, at time.Time) {
		p := filepath.Join(dir, name)
		if err := errors.Join(os.WriteFile(p, []byte("made-up"), 0o600), os.Chtimes(p, at, at)); err != nil {
			t.Fatal(err)
		}
	}
	put(held, "fresh", now)
	put(store, "fresh", now.Add(-time.Minute))
	put(held, "same", now)
	put(store, "same", now)
	put(held, "old", now.Add(-time.Minute))
	put(store, "old", now)
	put(held, "gone", now)
	put(store, "new", now)
	self, err := os.Readlink("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	s := script(t, "MainPID")
	path := bin + ":/usr/bin:/bin"
	got := shell(t, path, s, held, store, "fresh", "same", "old", "gone", "new", "none")
	if want := self + "\nold is newer in the store\ngone left the store\nnew is not loaded\n"; got != want {
		t.Errorf("the script printed %q, want %q", got, want)
	}
	if got := shell(t, path, s, held, store, "fresh", "same", "none"); got != self+"\n" {
		t.Errorf("with each credential in step, the script printed %q, want the binary alone", got)
	}
}

// The script prints each path with no socket, and nothing where each has one.
func TestTheGitProxyFindsAMissingSocket(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l, err := net.Listen("unix", filepath.Join(dir, "a.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	s := script(t, "-S")
	if got := shell(t, "/usr/bin:/bin", s, dir+"/a.sock", dir+"/b.sock"); got != dir+"/b.sock is missing\n" {
		t.Errorf("the script printed %q, want b.sock alone", got)
	}
	if got := shell(t, "/usr/bin:/bin", s, dir+"/a.sock"); got != "" {
		t.Errorf("the script printed %q, want nothing", got)
	}
}

// servers writes git-servers.toml in the secrets task's run alone, with no token.
func TestGitProxyServersWritesInTheTasksRunAlone(t *testing.T) {
	t.Parallel()
	tokens := "[\"https://git.example.org\"]\ntoken = \"made-up\"\n" //nolint:gosec // G101: a made-up value of a test
	for _, task := range []string{"", "secrets"} {
		m := effecttest.NewMachine()
		env := map[string]string{"MISE_TASK_NAME": task, "WS_GIT_TOKENS": tokens}
		p := enginecli.Env{Machine: m, Getenv: func(n string) string { return env[n] },
			LookupEnv: func(n string) (string, bool) { v, ok := env[n]; return v, ok }}
		c := newGitProxyCmd(p, nil)
		c.SetArgs([]string{"servers"})
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		if err := c.Execute(); err != nil {
			t.Fatal(err)
		}
		text, written := m.Files["/etc/ws/git-proxy/git-servers.toml"]
		if written != (task == "secrets") || strings.Contains(string(text), "made-up") {
			t.Errorf("task %q: git-servers.toml %q, written %v", task, text, written)
		}
	}
}
