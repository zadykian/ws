package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/roles/devtools"
)

// inputName is the form of an input's name, which is its variable's and fnox's too.
var inputName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// secretsFile is a role's mise.secrets.toml in the one form: its inputs and its files alone.
type secretsFile struct {
	Bootstrap struct {
		Secrets map[string]struct {
			Env        string `toml:"env"`
			AllowEmpty bool   `toml:"allow_empty"`
		} `toml:"secrets"`
		Files map[string]struct {
			Template    bool   `toml:"template"`
			RemoveEmpty bool   `toml:"remove_empty"`
			Owner       string `toml:"owner"`
			Mode        string `toml:"mode"`
			Content     string `toml:"content"`
		} `toml:"files"`
	} `toml:"bootstrap"`
}

// secretsFiles returns each role's mise file of the env, secrets or keeper, by the role's name. It
// decodes each strictly, so a key outside the form, such as a file's group, fails the test.
func secretsFiles(t *testing.T, env string) map[string]secretsFile {
	paths, err := filepath.Glob(rolesDir + "/*/mise." + env + ".toml")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]secretsFile{}
	for _, p := range paths {
		text, err := os.ReadFile(p) //nolint:gosec // a file of the tree, found by the glob
		if err != nil {
			t.Fatal(err)
		}
		d := toml.NewDecoder(bytes.NewReader(text))
		d.DisallowUnknownFields()
		var f secretsFile
		if err := d.Decode(&f); err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		files[filepath.Base(filepath.Dir(p))] = f
	}
	return files
}

// oursGuard returns the sh line that each secret file's template runs by mise's exec, first. It
// fails where a file is at path whose first line is not ws's header, so that a run stops before it
// replaces a file made by hand. mise's files step runs before any unit of ws's, so no unit could.
func oursGuard(path string) string {
	return "f=" + path + `; [ ! -e "$f" ] || head -n 1 -- "$f" | grep -qxF -- '` + file.Header("#") +
		`' || { echo "$f: not written by ws, so the run stops: move its value into the secrets, then remove it" >&2; exit 1; }`
}

// Each input is a table whose env is its own name, empty allowed. fnox exports a secret by the name
// it holds, and an input that a server's secrets leave empty must not stop the run.
func TestSecretInputsTakeOneForm(t *testing.T) {
	for _, env := range []string{"secrets", "keeper"} {
		secretInputsTakeOneForm(t, env)
	}
}

// secretInputsTakeOneForm is TestSecretInputsTakeOneForm for one env's files.
func secretInputsTakeOneForm(t *testing.T, env string) {
	seen := map[string]string{}
	for role, f := range secretsFiles(t, env) {
		for name, in := range f.Bootstrap.Secrets {
			if !inputName.MatchString(name) || in.Env != name || !in.AllowEmpty {
				t.Errorf("%s: input %s has env %q, allow_empty %v; want a name of %s, env the same, allow_empty",
					role, name, in.Env, in.AllowEmpty, inputName)
			}
			if other, twice := seen[name]; twice {
				t.Errorf("%s is an input of %s and %s: one role declares it", name, other, role)
			}
			seen[name] = role
		}
	}
}

// Each file is root's at 600, a template that an empty render removes, and its content opens with
// the guard.
func TestSecretFilesTakeOneForm(t *testing.T) {
	for role, f := range secretsFiles(t, "secrets") {
		for path, sf := range f.Bootstrap.Files {
			if !sf.Template || !sf.RemoveEmpty || sf.Owner != "root" || sf.Mode != "0600" {
				t.Errorf("%s: %s is template %v, remove_empty %v, owner %q, mode %q; want true, true, root, 0600",
					role, path, sf.Template, sf.RemoveEmpty, sf.Owner, sf.Mode)
			}
			first, _, _ := strings.Cut(sf.Content, "\n")
			if want := "{{- exec(command=`" + oursGuard(path) + "`) -}}"; first != want {
				t.Errorf("%s: %s's content opens with\n%s\nwant\n%s", role, path, first, want)
			}
			if strings.Count(sf.Content, "\n"+file.Header("#")+"\n") != 1 {
				t.Errorf("%s: %s's content lacks ws's header on a line of its own", role, path)
			}
		}
	}
}

// The host's inputs write no file of mise's. A credential unit seals each, but ikeward's and
// otelcol's.
func TestKeeperInputsWriteNoFile(t *testing.T) {
	files := secretsFiles(t, "keeper")
	if len(files) == 0 {
		t.Fatal("no role holds a mise.keeper.toml")
	}
	for role, f := range files {
		if len(f.Bootstrap.Files) != 0 {
			t.Errorf("%s: mise.keeper.toml writes %d files, want none", role, len(f.Bootstrap.Files))
		}
	}
}

// The machine drops each input from a command that is not ws's, by the list: the inputs of both envs,
// as both sides' runs hide the same list.
func TestSecretInputsAreTheHiddenList(t *testing.T) {
	var got []string
	for _, env := range []string{"secrets", "keeper"} {
		for _, f := range secretsFiles(t, env) {
			for name := range f.Bootstrap.Secrets {
				got = append(got, name)
			}
		}
	}
	slices.Sort(got)
	got = slices.Compact(got)
	if want := slices.Sorted(slices.Values(secretInputs)); !slices.Equal(got, want) {
		t.Errorf("the inputs of the roles' files are %q, and secretInputs %q", got, want)
	}
}

// The host reads the inputs in the run of the task that gives them, mise's task of its run
// directory. A guest has no task: its host keeps its secrets.
func TestTheHostReadsTheInputsInTheSecretsTask(t *testing.T) {
	side := hostSide("")
	if side.Task != secretsTask || !slices.Equal(side.Hidden, secretInputs) {
		t.Errorf("the host's task is %q, hiding %q; want %q, hiding secretInputs", side.Task, side.Hidden, secretsTask)
	}
	if fi, err := os.Lstat(filepath.Join("..", "host", "mise-tasks", secretsTask)); err != nil || !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 {
		t.Errorf("host/mise-tasks/%s is no executable file: %v", secretsTask, err)
	}
	if _, err := os.Lstat(filepath.Join("..", "guest", "mise-tasks")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the guest's run directory holds mise-tasks: %v", err)
	}
}

// The guard passes on a missing file and on ws's, and fails on one by hand, naming its path and
// none of its text.
func TestOursGuard(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	guard := func() (string, bool) {
		cmd := exec.Command("sh", "-c", oursGuard(p)) //nolint:gosec // G204: the guard's own line
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		return string(out), err == nil
	}
	if out, ok := guard(); !ok || out != "" {
		t.Errorf("a missing file: ok %v, output %q; want a pass in silence", ok, out)
	}
	for text, pass := range map[string]bool{
		file.Header("#") + "\ndummy-marker\n":       true,
		"by hand, dummy-marker\n":                   false,
		"x" + file.Header("#") + "\ndummy-marker\n": false,
	} {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		out, ok := guard()
		if ok != pass || strings.Contains(out, "dummy-marker") || !pass && !strings.Contains(out, p+": not written by ws") {
			t.Errorf("a file of %q: ok %v, output %q; want ok %v, its path named and none of its text", text, ok, out, pass)
		}
	}
}

// claude's endpoint is the host's input alone: no guest's run takes it.
func TestClaudesEndpointIsTheKeepersAlone(t *testing.T) {
	if _, has := secretsFiles(t, "secrets")["otelcol"]; has {
		t.Error("otelcol holds a mise.secrets.toml, which a guest's run loads")
	}
	if _, has := secretsFiles(t, "keeper")["otelcol"].Bootstrap.Secrets["OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT"]; !has {
		t.Error("otelcol's mise.keeper.toml declares no OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT")
	}
}

// gh's token is the host's input alone: a guest's gh holds a placeholder, and the host's
// forwarder adds the token.
func TestGHsTokenIsTheKeepersAlone(t *testing.T) {
	for role, f := range secretsFiles(t, "secrets") {
		if _, has := f.Bootstrap.Secrets[devtools.TokenVar]; has {
			t.Errorf("%s's mise.secrets.toml declares %s, which a guest's run loads", role, devtools.TokenVar)
		}
	}
	if _, has := secretsFiles(t, "keeper")["secrets"].Bootstrap.Secrets[devtools.TokenVar]; !has {
		t.Errorf("the secrets role's mise.keeper.toml declares no %s", devtools.TokenVar)
	}
}
