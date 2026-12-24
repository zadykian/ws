package secrets

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
)

// sharedFile holds the values that every host shares. A host's profile is fnox.HOSTNAME.toml.
const sharedFile = "fnox.toml"

// Inputs are the inputs that the secrets' files hold, sorted, each list for fnox's --only. ReadInputs
// leaves neither list empty, as fnox without a name takes every secret.
type Inputs struct {
	// Shared are the inputs of fnox.toml, and All those of the host's profile too.
	Shared, All []string
	// Undeclared are the secrets that name no input of this ws, each as its file and quoted name.
	Undeclared []string
}

// ReadInputs judges each file of the clone dir that fnox loads for hostname, and returns the inputs
// that they hold, by the names declared. fnox runs what a file configures, such as a lease's command,
// as root, so any key but those of a value is refused. An error names a key, and never a value.
func ReadInputs(m effect.Machine, dir, hostname string, declared []string) (Inputs, error) {
	for _, name := range otherFiles(hostname) {
		if _, err := m.Stat(path.Join(dir, name)); err == nil {
			return Inputs{}, fmt.Errorf("%s: fnox would load it, and a host reads %s and its profile alone", name, sharedFile)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Inputs{}, fmt.Errorf("cannot look for %s: %w", name, err)
		}
	}
	shared, found, err := readFile(m, dir, sharedFile)
	if err != nil {
		return Inputs{}, err
	}
	if !found {
		return Inputs{}, errors.New("no " + sharedFile + ": on the Mac, run ws macos secrets init")
	}
	if !shared.root {
		return Inputs{}, errors.New(sharedFile + `: the key "root" is not true, so fnox would load the files above the clone too`)
	}
	profile, _, err := readFile(m, dir, "fnox."+hostname+".toml")
	if err != nil {
		return Inputs{}, err
	}
	// A profile takes the shared file's provider too, and not the other way round.
	profile.providers = append(profile.providers, shared.providers...)
	in := Inputs{Shared: shared.held(declared)}
	if len(in.Shared) == 0 {
		return Inputs{}, errors.New(sharedFile + " holds no input of ws's: on the Mac, run ws macos secrets init")
	}
	in.All = slices.Compact(slices.Sorted(slices.Values(append(profile.held(declared), in.Shared...))))
	// fnox reads fnox.toml alone for the shared values, so its references never reach the profile.
	held := map[string]secret{}
	for _, f := range []secretsFile{shared, profile} {
		maps.Copy(held, f.secrets)
		if err := f.check(declared, held); err != nil {
			return Inputs{}, err
		}
		for _, name := range f.names() {
			if !slices.Contains(declared, name) {
				in.Undeclared = append(in.Undeclared, fmt.Sprintf("%s: %q", f.name, name))
			}
		}
	}
	return in, nil
}

// otherFiles are the files beside fnox.toml and the profile that fnox 1.50.0 loads from its working
// directory under -P hostname (all_config_filenames in its config.rs).
func otherFiles(hostname string) []string {
	return []string{
		".fnox.toml", ".config/fnox.toml", ".fnox." + hostname + ".toml", ".config/fnox." + hostname + ".toml",
		"fnox.local.toml", ".fnox.local.toml", ".config/fnox.local.toml",
	}
}

// secretsFile is what the check keeps of a file: its providers' names, and its secrets by name.
type secretsFile struct {
	name      string
	root      bool
	providers []string
	secrets   map[string]secret
}

// secret is a value's provider, or the names that a default refers to.
type secret struct {
	provider string
	refs     []string
}

func (f secretsFile) names() []string { return slices.Sorted(maps.Keys(f.secrets)) }

// held are the names of f that are declared, sorted.
func (f secretsFile) held(declared []string) []string {
	return slices.DeleteFunc(f.names(), func(name string) bool { return !slices.Contains(declared, name) })
}

// check refuses a value of a provider that the files lack, and a declared input's reference to a name
// that is not declared, whose value it would hand on. It refuses one that fnox cannot follow too, held
// being the secrets of f and of the file under it.
func (f secretsFile) check(declared []string, held map[string]secret) error {
	for _, name := range f.names() {
		s := f.secrets[name]
		if s.refs == nil && !slices.Contains(f.providers, s.provider) {
			return refused(f.name, "names no provider of the secrets' files", "secrets", name, "provider")
		}
		if !slices.Contains(declared, name) {
			continue
		}
		for _, ref := range s.refs {
			if !slices.Contains(declared, ref) {
				return refused(f.name, "refers to a secret that is no input of ws's", "secrets", name, "default")
			}
			if _, ok := held[ref]; !ok {
				return refused(f.name, "refers to an input that neither this file nor "+sharedFile+" holds", "secrets", name, "default")
			}
		}
		if loops(name, held) {
			return refused(f.name, "refers back to its own input", "secrets", name, "default")
		}
	}
	return nil
}

// loops tells whether the references of name lead back to it.
func loops(name string, held map[string]secret) bool {
	seen := map[string]bool{}
	for next := slices.Clone(held[name].refs); len(next) > 0; next = next[1:] {
		if next[0] == name {
			return true
		}
		if !seen[next[0]] {
			seen[next[0]] = true
			next = append(next, held[next[0]].refs...)
		}
	}
	return false
}

// refused names the file and the key that fail the check, never the key's value. A quoted key keeps
// its control characters off the terminal.
func refused(file, why string, key ...string) error {
	return fmt.Errorf("%s: the key %q %s", file, strings.Join(key, "."), why)
}

// readFile reads and judges the file name of the clone. It reports false where the clone lacks it. A
// link could lead fnox to other text than the check read, so none passes.
func readFile(m effect.Machine, dir, name string) (secretsFile, bool, error) {
	f := secretsFile{name: name}
	info, err := m.Stat(path.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return f, false, nil
	}
	if err != nil {
		return f, false, fmt.Errorf("cannot look for %s: %w", name, err)
	}
	if info.Link != "" || !info.Mode.IsRegular() {
		return f, false, fmt.Errorf("%s is no regular file", name)
	}
	text, err := m.ReadFile(path.Join(dir, name))
	if err != nil {
		return f, false, fmt.Errorf("cannot read %s: %w", name, err)
	}
	// A map keeps each key as written, where a struct's field would match one of another case.
	var keys map[string]any
	if err := toml.Unmarshal(text, &keys); err != nil {
		var bad *toml.DecodeError
		if errors.As(err, &bad) {
			line, column := bad.Position()
			return f, false, fmt.Errorf("%s: line %d, column %d does not parse as TOML", name, line, column)
		}
		return f, false, fmt.Errorf("%s does not parse as TOML", name)
	}
	return f, true, f.take(keys)
}

// take judges the file's keys, and keeps what the check needs of them.
func (f *secretsFile) take(keys map[string]any) error {
	f.secrets = map[string]secret{}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		switch v := keys[key]; key {
		case "root":
			var ok bool
			if f.root, ok = v.(bool); !ok {
				return refused(f.name, "is no boolean", key)
			}
		case "if_missing":
			if v != "error" && v != "warn" && v != "ignore" {
				return refused(f.name, "is not error, warn or ignore", key)
			}
		case "providers", "secrets":
			table, ok := v.(map[string]any)
			if !ok {
				return refused(f.name, "is no table", key)
			}
			for _, name := range slices.Sorted(maps.Keys(table)) {
				entry, ok := table[name].(map[string]any)
				if !ok {
					return refused(f.name, "is no table", key, name)
				}
				take := f.takeSecret
				if key == "providers" {
					take = f.takeProvider
				}
				if err := take(name, entry); err != nil {
					return err
				}
			}
		default:
			return refused(f.name, "is none that a host takes: root, if_missing, providers and secrets", key)
		}
	}
	return nil
}

// takeProvider judges a provider: age's type, and its recipients by label.
func (f *secretsFile) takeProvider(name string, entry map[string]any) error {
	for _, key := range slices.Sorted(maps.Keys(entry)) {
		switch v := entry[key]; key {
		case "type":
		case "recipients":
			labels, ok := v.(map[string]any)
			if !ok {
				return refused(f.name, "is no table of labels", "providers", name, key)
			}
			for _, label := range slices.Sorted(maps.Keys(labels)) {
				if _, ok := labels[label].(string); !ok {
					return refused(f.name, "is no string", "providers", name, key, label)
				}
			}
		default:
			return refused(f.name, "is none that a provider takes: type and recipients", "providers", name, key)
		}
	}
	if entry["type"] != "age" {
		return refused(f.name, "is not age", "providers", name, "type")
	}
	if entry["recipients"] == nil {
		return refused(f.name, "holds no recipients", "providers", name)
	}
	f.providers = append(f.providers, name)
	return nil
}

// references is the form of a default: one reference or more, with nothing beside them.
var (
	references = regexp.MustCompile(`^(\$\{[A-Za-z_][A-Za-z0-9_]*\})+$`)
	reference  = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
)

// takeSecret judges a secret: a provider and its value, or a default of references alone.
func (f *secretsFile) takeSecret(name string, entry map[string]any) error {
	for _, key := range slices.Sorted(maps.Keys(entry)) {
		if key != "provider" && key != "value" && key != "default" {
			return refused(f.name, "is none that a secret takes: provider and value, or default", "secrets", name, key)
		}
		if _, ok := entry[key].(string); !ok {
			return refused(f.name, "is no string", "secrets", name, key)
		}
	}
	provider, _ := entry["provider"].(string)
	def, refers := entry["default"].(string)
	switch {
	case refers && len(entry) > 1:
		return refused(f.name, "stands beside a provider or a value, as fnox set leaves it: take one of them out", "secrets", name, "default")
	case refers && !references.MatchString(def):
		return refused(f.name, "holds more than ${NAME} references", "secrets", name, "default")
	case !refers && len(entry) != 2:
		return refused(f.name, "holds no provider with its value, and no default", "secrets", name)
	}
	f.secrets[name] = secret{provider: provider, refs: reference.FindAllString(def, -1)}
	return nil
}
