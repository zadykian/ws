package install

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// answersDir is the directory that the step program e2e/install/answers wrote. It holds user-data,
// meta-data and cloud-config, and the made-up install.sh whose SHA-256 the answers pin.
var answersDir = flag.String("answers", "", "the directory of the installer's answers, for TestAnswers")

// tag is the release that the answers install.
const tag = "v0.13.0-rc.1"

// split is the Python that reads the answers by PyYAML, as cloud-init does. It writes the
// user-data's own cloud-config to its third argument, and prints both files as JSON.
const split = `import json, sys, yaml
doc = yaml.safe_load(open(sys.argv[1]))
with open(sys.argv[3], "w") as out:
    out.write("#cloud-config\n" + yaml.safe_dump(doc["autoinstall"]["user-data"]))
json.dump({"user-data": doc, "cloud-config": yaml.safe_load(open(sys.argv[2]))}, sys.stdout)
`

// answers holds the answers in dir, and the files that the checks make in tmp.
type answers struct {
	dir, tmp string
}

// TestAnswers checks the installer's answers by the runner's cloud-init, which is Ubuntu 26.04's,
// as the installer's, and runs their scripts against stubs. It needs python3 with PyYAML, and
// writes to a temporary directory alone.
//
//nolint:paralleltest // the case reads the files of one step
func TestAnswers(t *testing.T) {
	e2e.Gate(t)
	if *answersDir == "" {
		e2e.Fatal(t, errors.New("-answers names no directory"))
	}
	a := answers{dir: *answersDir, tmp: t.TempDir()}
	e2e.Check(t, "the installer's answers pass", a.check)
}

func (a answers) check(ctx context.Context) error {
	for _, file := range []string{"user-data", "cloud-config"} {
		if err := a.file(ctx, file); err != nil {
			return err
		}
	}
	if err := a.split(ctx); err != nil {
		return err
	}
	if err := run(ctx, "cloud-init", "schema", "--config-file", filepath.Join(a.tmp, "machine-data")); err != nil {
		return fmt.Errorf("cloud-init refuses the file's user-data: %w", err)
	}
	late, err := filepath.Glob(filepath.Join(a.tmp, "late-*.sh"))
	if err != nil {
		return err
	}
	for _, script := range late {
		if err := run(ctx, "sh", "-n", script); err != nil {
			return fmt.Errorf("%s of late-commands does not parse: %w", filepath.Base(script), err)
		}
	}
	if err := os.Mkdir(filepath.Join(a.tmp, "bin"), 0o750); err != nil {
		return err
	}
	if err := a.firewall(ctx); err != nil {
		return err
	}
	return a.fetch(ctx, late)
}

// file checks the file of the answers: its one run of install.sh, no guest's setup at the first
// boot, and cloud-init's schema.
func (a answers) file(ctx context.Context, name string) error {
	path := filepath.Join(a.dir, name)
	text, err := os.ReadFile(path) //nolint:gosec // the step's own directory
	if err != nil {
		return err
	}
	runs, guest := 0, ""
	for line := range strings.Lines(string(text)) {
		if strings.Contains(line, "WS_VERSION="+tag+" ") {
			runs++
		}
		if strings.Contains(line, "guest, setup]") {
			guest = line
		}
	}
	if err := e2e.Equal(runs, 1); err != nil {
		return fmt.Errorf("%s does not run install.sh once with WS_VERSION=%s: %w", name, tag, err)
	}
	if guest != "" {
		return fmt.Errorf("%s's first boot runs a guest's setup on the host: %q", name, guest)
	}
	if err := run(ctx, "cloud-init", "schema", "--config-file", path); err != nil {
		return fmt.Errorf("cloud-init refuses %s: %w", name, err)
	}
	return nil
}

// split reads the answers, and writes the user-data's cloud-config and each late command as a file
// of its own. It checks that the cloud-config takes the installer's keys and commands, and that
// the first boot ends with the host's setup.
func (a answers) split(ctx context.Context) error {
	r := e2e.Run(ctx, "python3", "-c", split,
		filepath.Join(a.dir, "user-data"), filepath.Join(a.dir, "cloud-config"), filepath.Join(a.tmp, "machine-data"))
	if err := r.Exits(0); err != nil {
		return err
	}
	type firstBoot struct {
		Runcmd [][]string `json:"runcmd"`
	}
	var commands struct {
		UserData struct {
			Autoinstall struct {
				LateCommands [][]string `json:"late-commands"`
				UserData     firstBoot  `json:"user-data"`
			} `json:"autoinstall"`
		} `json:"user-data"`
		CloudConfig firstBoot `json:"cloud-config"`
	}
	var keys struct {
		UserData struct {
			Autoinstall struct {
				UserData map[string]any `json:"user-data"`
			} `json:"autoinstall"`
		} `json:"user-data"`
		CloudConfig map[string]any `json:"cloud-config"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &commands); err != nil {
		return fmt.Errorf("the answers' commands are no lists of words: %w", err)
	}
	if err := json.Unmarshal([]byte(r.Stdout), &keys); err != nil {
		return err
	}
	late := commands.UserData.Autoinstall.LateCommands
	runcmd := commands.UserData.Autoinstall.UserData.Runcmd
	// Each late command is an argv of curtin in-target, whose command after -- is sh -ec SCRIPT.
	for n, argv := range late {
		if len(argv) == 0 {
			return fmt.Errorf("late command %d is empty", n)
		}
		if err := os.WriteFile(filepath.Join(a.tmp, fmt.Sprintf("late-%d.sh", n)), []byte(argv[len(argv)-1]+"\n"), 0o600); err != nil {
			return err
		}
	}
	if len(runcmd) == 0 || !slices.Equal(runcmd[len(runcmd)-1], []string{"env", "HOME=/root", "ws", "ubuntu", "host", "setup"}) {
		return fmt.Errorf("the first boot does not end with the host's setup: got %q", runcmd)
	}
	// A cloud VM's cloud-config: the same keys at the top, and the installer's late commands first
	// in runcmd. The firewall's ends with a restart of ufw, which loads its rules. So root's keys
	// come in and install.sh runs before ws update.
	for _, key := range []string{"users", "disable_root", "allow_public_ssh_keys", "hostname", "chpasswd", "write_files"} {
		got, want := keys.CloudConfig[key], keys.UserData.Autoinstall.UserData[key]
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("the cloud-config's %s is not the installer's: got %#v, want %#v", key, got, want)
		}
	}
	if len(late) == 0 {
		return errors.New("the answers hold no late command")
	}
	want := make([][]string, 0, len(late)+len(runcmd))
	for _, argv := range late {
		want = append(want, []string{"sh", "-ec", argv[len(argv)-1]})
	}
	want[0][2] += "systemctl restart ufw\n"
	want = append(want, runcmd...)
	if got := commands.CloudConfig.Runcmd; !slices.EqualFunc(got, want, slices.Equal) {
		return fmt.Errorf("the cloud-config's runcmd is not the late commands, then the first boot's: got %q, want %q", got, want)
	}
	return nil
}
