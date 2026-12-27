// Package cli defines ws's commands that no side owns, over the process they run in.
package cli

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/local"
)

// installSum is the SHA-256 of the tree's install.sh, in hex, which .tools/build stamps. A build of
// go test or go run holds none.
var installSum string

// releaseTag is the release tag at HEAD that .tools/build stamps, as Go stamps no tag of v2 or
// later into a module whose path lacks /v2. A build with none prints Go's version.
var releaseTag string

// Env is what the commands take from the process they run in, but the streams and the context,
// which come from cobra.
type Env struct {
	Machine effect.Machine
	Getenv  func(string) string
	// LookupEnv tells a variable set but empty from one the run never set, as a run of the
	// secrets task sets each secret input, empty where it has no value.
	LookupEnv func(string) (string, bool)
	Euid      int
	// Console is standard input's terminal, if any: a command may ask a question on one, and a
	// command run elsewhere takes it raw.
	Console Console
	// Pid names the copy that ws update checks beside the file it replaces.
	Pid  int
	GOOS string
	// GOARCH names a release's binary for this machine, with GOOS.
	GOARCH   string
	Pwd      string
	Version  string
	Releases string
	// InstallSum is the SHA-256 of the build's install.sh, empty where no build stamped one. A
	// release's answers check its install.sh against it.
	InstallSum string
	// Self returns the file this ws runs from, which the kinds name as {{ self }}.
	Self func() (string, error)
}

// NewEnv returns the Env of this ws.
func NewEnv() Env {
	info, ok := debug.ReadBuildInfo()
	pwd, _ := os.Getwd()
	console := stdinConsole{fd: int(os.Stdin.Fd())}
	return Env{
		Machine:    local.OSMachine{},
		Getenv:     os.Getenv,
		LookupEnv:  os.LookupEnv,
		Euid:       os.Geteuid(),
		Console:    console,
		Pid:        os.Getpid(),
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		Pwd:        pwd,
		Version:    versionOf(releaseTag, info, ok),
		InstallSum: installSum,
		Releases:   releasesURL(os.Getenv),
		Self:       runningFile,
	}
}

// releasesURL defaults as install.sh does, so that both take the same releases.
func releasesURL(getenv func(string) string) string {
	return cmp.Or(getenv("WS_RELEASES_URL"), check.DefaultReleases)
}

// TaskEnv returns LookupEnv in the run of the mise task named task, and else a lookup that finds
// nothing. mise names the task by MISE_TASK_NAME in the env of each process the task starts, its
// nested bootstrap's ws among them. So a side's inputs count in its task's run alone, never where a
// shell holds a stale value of one. An empty task names none.
func (p Env) TaskEnv(task string) func(string) (string, bool) {
	if task == "" || p.Getenv("MISE_TASK_NAME") != task {
		return func(string) (string, bool) { return "", false }
	}
	return p.LookupEnv
}

func runningFile() (string, error) {
	file, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(file)
}
