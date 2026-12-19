package shell_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// cacheRun is the run state of the unit that builds ble.sh's cache, as units.toml.tmpl gives it.
func cacheRun(t *testing.T) (command, check []string) {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var u struct {
		State map[string]struct {
			Run struct {
				Command []string `toml:"command"`
				Check   []string `toml:"check"`
			} `toml:"run"`
		} `toml:"state"`
	}
	if err := toml.Unmarshal(text, &u); err != nil {
		t.Fatal(err)
	}
	r := u.State["shell-blesh-cache"].Run
	return r.Command, r.Check
}

// line runs the shell line of argv, argv[:4], with args as its $1 on, and the programs of bin
// first on the PATH. It returns the output, and whether the line exited 0.
func line(t *testing.T, argv []string, bin string, args ...string) (string, bool) {
	if len(argv) < 4 || argv[0] != "sh" || argv[1] != "-c" {
		t.Fatalf("%q is not a shell line with arguments", argv)
	}
	cmd := exec.Command("sh", append([]string{"-c", argv[2], argv[3]}, args...)...) //nolint:gosec // G204: the role's own line
	cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// The build makes the stamp's directory first, as ble.sh keeps its cache elsewhere where ~/.cache
// is missing. Then it starts a shell under a pty for each TERM of the spec. Its stamp names those
// TERMs and the package's version. The check fails before a build, where the stamp goes, and where the
// version or the TERMs change. A build that fails prints the session and leaves no stamp.
func TestBleshCacheIsBuiltForEachTERMAndVersion(t *testing.T) {
	t.Parallel()
	command, check := cacheRun(t)
	if len(command) < 6 || len(check) < 4 || !slices.Equal(command[3:], check[3:]) {
		t.Fatalf("command %q and check %q take other arguments, want the stamp and the TERMs alike", command, check)
	}
	if command[4] != "/root/.cache/blesh/ws-built" {
		t.Errorf("the stamp is %s, want it beside the cache that ble.sh keeps under root's home", command[4])
	}
	terms := command[5:]
	bin, dir := t.TempDir(), t.TempDir()
	stamp, log, version := filepath.Join(dir, "blesh", "ws-built"), filepath.Join(dir, "log"), filepath.Join(dir, "version")
	effecttest.WriteProgram(t, filepath.Join(bin, "dpkg-query"), "#!/bin/sh\n[ \"$*\" = '-W -f ${Version} ble.sh' ] && cat "+version+"\n")
	effecttest.WriteProgram(t, filepath.Join(bin, "script"), "#!/bin/sh\n[ -d "+filepath.Dir(stamp)+" ] || echo 'no cache dir' >>"+log+"\necho \"$TERM $*\" >>"+log+"\necho session\n[ ! -e "+dir+"/fail ]\n")
	setVersion := func(v string) {
		if err := os.WriteFile(version, []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	checks := func(args ...string) bool {
		_, ok := line(t, check, bin, append([]string{stamp}, args...)...)
		return ok
	}

	setVersion("0.4.0-1")
	if checks(terms...) {
		t.Fatal("the check passed before a build")
	}
	if out, ok := line(t, command, bin, append([]string{stamp}, terms...)...); !ok {
		t.Fatalf("the build failed: %s", out)
	}
	logged, err := os.ReadFile(log) //nolint:gosec // the fake script's own log
	if err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	for _, term := range terms {
		want.WriteString(term + " -qec bash --noprofile --rcfile /etc/ws/blesh-cache.bash -i /dev/null\n")
	}
	if string(logged) != want.String() {
		t.Errorf("script ran\n%s\nwant\n%s", logged, want.String())
	}
	if !checks(terms...) {
		t.Error("the check failed after the build")
	}
	if checks(terms[:1]...) {
		t.Error("the check passed for other TERMs")
	}
	setVersion("0.4.0-2")
	if checks(terms...) {
		t.Error("the check passed after the package's version changed")
	}

	if err := os.Remove(stamp); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fail"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	out, ok := line(t, command, bin, append([]string{stamp}, terms...)...)
	if ok || !strings.Contains(out, "session") {
		t.Errorf("a failed build exited 0 %v, printed %q; want it to fail with the session", ok, out)
	}
	if _, err := os.Stat(stamp); !os.IsNotExist(err) {
		t.Errorf("a failed build left the stamp: %v", err)
	}
}
