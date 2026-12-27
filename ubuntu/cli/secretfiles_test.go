package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/ubuntu/roles/gitproxy"
	"github.com/zadykian/ws/ubuntu/roles/ikeward"
)

// inputName is the form of an input's name, which is its variable's and fnox's too.
var inputName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// secretsKeyFile is a role's mise.secrets.toml in the one form: its inputs alone. A credential unit
// seals each but ikeward's, tailscale's and otelcol's, and mise writes no file of them.
type secretsKeyFile struct {
	Bootstrap struct {
		Secrets map[string]struct {
			Env         string `toml:"env"`
			Description string `toml:"description"`
			AllowEmpty  bool   `toml:"allow_empty"`
		} `toml:"secrets"`
	} `toml:"bootstrap"`
}

// secretsKeyFiles returns each role's mise.secrets.toml, by the role's name. It decodes each
// strictly, so a key outside the form, such as a file of mise's, fails the test.
func secretsKeyFiles(t *testing.T) map[string]secretsKeyFile {
	paths, err := filepath.Glob(rolesDir + "/*/mise.secrets.toml")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no role holds a mise.secrets.toml")
	}
	files := map[string]secretsKeyFile{}
	for _, p := range paths {
		text, err := os.ReadFile(p) //nolint:gosec // a file of the tree, found by the glob
		if err != nil {
			t.Fatal(err)
		}
		d := toml.NewDecoder(bytes.NewReader(text))
		d.DisallowUnknownFields()
		var f secretsKeyFile
		if err := d.Decode(&f); err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		files[filepath.Base(filepath.Dir(p))] = f
	}
	return files
}

// Each input is a table whose env is its own name, as fnox exports a secret by the name it holds.
// Empty is allowed, as an input that a host's secrets leave empty must not stop the run.
func TestSecretInputsTakeOneForm(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	for role, f := range secretsKeyFiles(t) {
		for name, in := range f.Bootstrap.Secrets {
			if !inputName.MatchString(name) || in.Env != name {
				t.Errorf("%s: input %s has env %q, want a name of %s and env the same", role, name, in.Env, inputName)
			}
			if other, twice := seen[name]; twice {
				t.Errorf("%s is an input of %s and %s: one role declares it", name, other, role)
			}
			seen[name] = role
		}
	}
}

// The task prints a required input's description where its value is empty, so it names the page of
// the value. An optional one's names the part that an empty value leaves off, which enroll prints.
// The .p12's password alone leaves nothing off, so it has none.
func TestSecretInputsDescribeWhatAnEmptyValueMeans(t *testing.T) {
	t.Parallel()
	for role, f := range secretsKeyFiles(t) {
		for name, in := range f.Bootstrap.Secrets {
			page := strings.Contains(in.Description, ".md#")
			switch {
			case name == ikeward.PasswordVar:
				if !in.AllowEmpty || in.Description != "" {
					t.Errorf("%s: input %s has allow_empty %v, description %q; want it optional with none", role, name, in.AllowEmpty, in.Description)
				}
			case !in.AllowEmpty && !page:
				t.Errorf("%s: the required input %s has the description %q, want the page of its value", role, name, in.Description)
			case in.AllowEmpty && (in.Description == "" || page):
				t.Errorf("%s: the optional input %s has the description %q, want the part that an empty value leaves off", role, name, in.Description)
			}
		}
	}
}

// enroll prints a line for each text, so a part's inputs with two texts would print it twice.
func TestTheInputsOfOnePartShareItsText(t *testing.T) {
	t.Parallel()
	texts := map[string]string{}
	for _, f := range secretsKeyFiles(t) {
		for name, in := range f.Bootstrap.Secrets {
			texts[name] = in.Description
		}
	}
	for part, inputs := range map[string][]string{
		"the alerts":   {"WS_TELEGRAM_TOKEN", "WS_TELEGRAM_CHAT"},
		"the reviewer": {"WS_GITHUB_REVIEW_APP_PRIVATE_KEY", "WS_REVIEW_CLAUDE_TOKEN"},
		"the VPN":      {"WS_VPN_SSWAN", "WS_VPN_DNS", "WS_VPN_DOMAINS", "WS_VPN_FLOORS"},
	} {
		want := texts[inputs[0]]
		for _, name := range inputs {
			if got := texts[name]; got == "" || got != want {
				t.Errorf("%s: input %s has the description %q, want the %q of %s", part, name, got, want, inputs[0])
			}
		}
	}
}

// The machine drops each input from a command that is not ws's, by the list: the host's secret
// inputs.
func TestSecretInputsAreTheHiddenList(t *testing.T) {
	t.Parallel()
	var got []string
	for _, f := range secretsKeyFiles(t) {
		for name := range f.Bootstrap.Secrets {
			got = append(got, name)
		}
	}
	slices.Sort(got)
	if want := slices.Sorted(slices.Values(secretInputs)); !slices.Equal(got, want) {
		t.Errorf("the inputs of the roles' files are %q, and secretInputs %q", got, want)
	}
}

// The host reads the inputs in the run of the task that gives them, mise's task of its run
// directory. A guest has no task: its host keeps its secrets.
func TestTheHostReadsTheInputsInTheSecretsTask(t *testing.T) {
	t.Parallel()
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

// claude's endpoint is the host's input.
func TestClaudesEndpointIsTheSecretsKeys(t *testing.T) {
	t.Parallel()
	if _, has := secretsKeyFiles(t)["otelcol"].Bootstrap.Secrets["OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT"]; !has {
		t.Error("otelcol's mise.secrets.toml declares no OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT")
	}
}

// The App's key is the host's input: a guest's gh holds a placeholder, and the host's git proxy
// mints the token from the key.
func TestTheAppsKeyIsTheSecretsKeys(t *testing.T) {
	t.Parallel()
	if _, has := secretsKeyFiles(t)["secrets"].Bootstrap.Secrets[gitproxy.AppKeyVar]; !has {
		t.Errorf("the secrets role's mise.secrets.toml declares no %s", gitproxy.AppKeyVar)
	}
}
