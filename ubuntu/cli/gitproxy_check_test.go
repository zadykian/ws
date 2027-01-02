package cli

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// gitProxyCheck gives the line of the doctor's check git-proxy, over the guests below dir and with
// its retries a second apart.
func gitProxyCheck(t *testing.T, dir string) string {
	t.Helper()
	text, err := os.ReadFile(rolesDir + "/gitproxy/mise.host.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Doctor struct {
			Checks map[string]struct {
				Run string `toml:"run"`
			} `toml:"checks"`
		} `toml:"doctor"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	run := c.Doctor.Checks["git-proxy"].Run
	for _, part := range []string{"/run/ws/guests/", "--retry-delay 20 "} {
		if strings.Count(run, part) != 1 {
			t.Fatalf("the check's line holds %q other than once:\n%s", part, run)
		}
	}
	return strings.NewReplacer("/run/ws/guests/", dir+"/", "--retry-delay 20 ", "--retry-delay 1 ").Replace(run)
}

// guestSocket listens at the guest's socket of gh's below dir. It answers each call for GitHub's rate
// limit with the next of statuses, and the last one again after.
func guestSocket(t *testing.T, dir, guest string, statuses []int) {
	t.Helper()
	sock := filepath.Join(dir, guest, "git-proxy-gh.sock")
	if err := os.Mkdir(filepath.Dir(sock), 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) == 0 {
		// The file stays with no listener, as systemd leaves that of a guest off the list.
		l.SetUnlinkOnClose(false)
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	var calls atomic.Int64
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "api.github.com" || r.URL.Path != "/rate_limit" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(statuses[min(int(calls.Add(1)), len(statuses))-1])
	}))
	_ = s.Listener.Close()
	s.Listener = l
	s.Start()
	t.Cleanup(s.Close)
}

// The check passes where each guest's socket answers, or none listens there. It fails where GitHub
// refuses one guest's token, the last one's too, and where a fault of GitHub's outlasts the retries.
func TestTheGitProxysCheckAsksThroughEachSocket(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		guests map[string][]int
		code   int
	}{
		"no guest":                     {nil, 0},
		"a gone guest's socket file":   {map[string][]int{"a": nil, "b": {200}}, 0},
		"each guest's token is good":   {map[string][]int{"a": {200}, "b": {200}}, 0},
		"a short fault":                {map[string][]int{"a": {502, 502, 200}}, 0},
		"a lasting fault":              {map[string][]int{"a": {502}}, 1},
		"a dead token":                 {map[string][]int{"a": {401}}, 1},
		"the second guest is refused":  {map[string][]int{"a": {200}, "b": {403}}, 1},
		"a refusal past a gone socket": {map[string][]int{"a": nil, "b": {401}}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, err := os.MkdirTemp("", "gp") // t.TempDir's path with the case's name outgrows a socket's.
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			for guest, statuses := range c.guests {
				guestSocket(t, dir, guest, statuses)
			}
			sh := exec.CommandContext(t.Context(), "/bin/sh", "-c", gitProxyCheck(t, dir)) //nolint:gosec // G204: the role's own line
			sh.Env = []string{"PATH=/usr/bin:/bin"}
			out, err := sh.CombinedOutput()
			code := 0
			if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != c.code {
				t.Errorf("the check exits %d, want %d:\n%s", code, c.code, out)
			}
		})
	}
}
