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

// sharedFile holds the values of every host, and is the one file that a host reads.
const sharedFile = "fnox.toml"

// Inputs are what the secrets' file holds and lacks, each list sorted.
type Inputs struct {
	// Declared are the file's inputs of this ws, for fnox's --only. ReadInputs never leaves it empty, as
	// fnox without a name takes every secret.
	Declared []string
	// Missing are the inputs of this ws that the file lacks, which fnox's --only would fail on.
	Missing []string
	// Undeclared are the secrets that name no input of this ws.
	Undeclared []string
}

// ReadInputs judges fnox.toml of the clone dir, and returns the inputs that it holds and lacks, by the
// names declared. fnox runs what a file configures, such as a lease's command, as root, so any key but
// those of a value is refused. An error names a key, and never a value.
func ReadInputs(m effect.Machine, dir string, declared []string) (Inputs, error) {
	for _, name := range otherFiles {
		if _, err := m.Stat(path.Join(dir, name)); err == nil {
			return Inputs{}, fmt.Errorf("%s: fnox would load it, and a host reads %s alone", name, sharedFile)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Inputs{}, fmt.Errorf("cannot look for %s: %w", name, err)
		}
	}
	f, err := readFile(m, dir)
	if err != nil {
		return Inputs{}, err
	}
	if !f.root {
		return Inputs{}, errors.New(sharedFile + `: the key "root" is not true, so fnox would load the files above the clone too`)
	}
	var in Inputs
	for _, name := range slices.Sorted(maps.Keys(f.secrets)) {
		if slices.Contains(declared, name) {
			in.Declared = append(in.Declared, name)
		} else {
			in.Undeclared = append(in.Undeclared, name)
		}
	}
	if len(in.Declared) == 0 {
		return Inputs{}, errors.New(sharedFile + " holds no input of ws's: on the Mac, run ws macos secrets init")
	}
	if err := f.check(declared); err != nil {
		return Inputs{}, err
	}
	for _, name := range slices.Sorted(slices.Values(declared)) {
		if _, ok := f.secrets[name]; !ok {
			in.Missing = append(in.Missing, name)
		}
	}
	return in, nil
}

// otherFiles are the files beside fnox.toml that fnox 1.50.0 loads from its working directory under no
// profile (all_config_filenames in its config.rs).
var otherFiles = []string{
	".fnox.toml", ".config/fnox.toml", "fnox.local.toml", ".fnox.local.toml", ".config/fnox.local.toml",
}

// secretsFile is what the check keeps of fnox.toml: its providers' names, and its secrets by name.
type secretsFile struct {
	root      bool
	providers []string
	secrets   map[string]secret
}

// secret is a value's provider, or the names that a default refers to.
type secret struct {
	provider string
	refs     []string
}

// check refuses a value of a provider that the file lacks, and a declared input's reference to a name
// that is not declared, whose value it would hand on. It refuses one that fnox cannot follow too.
func (f secretsFile) check(declared []string) error {
	for _, name := range slices.Sorted(maps.Keys(f.secrets)) {
		s := f.secrets[name]
		if s.refs == nil && !slices.Contains(f.providers, s.provider) {
			return refused("names no provider of the file's", "secrets", name, "provider")
		}
		if !slices.Contains(declared, name) {
			continue
		}
		for _, ref := range s.refs {
			if !slices.Contains(declared, ref) {
				return refused("refers to a secret that is no input of ws's", "secrets", name, "default")
			}
			if _, ok := f.secrets[ref]; !ok {
				return refused("refers to an input that the file lacks", "secrets", name, "default")
			}
		}
		if loops(name, f.secrets) {
			return refused("refers back to its own input", "secrets", name, "default")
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

// refused names the key that fails the check, never the key's value. A quoted key keeps its control
// characters off the terminal.
func refused(why string, key ...string) error {
	return fmt.Errorf("%s: the key %q %s", sharedFile, strings.Join(key, "."), why)
}

// readFile reads and judges fnox.toml of the clone. A link could lead fnox to other text than the check
// read, so none passes.
func readFile(m effect.Machine, dir string) (secretsFile, error) {
	var f secretsFile
	file := path.Join(dir, sharedFile)
	info, err := m.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return f, errors.New("no " + sharedFile + ": on the Mac, run ws macos secrets init")
	}
	if err != nil {
		return f, fmt.Errorf("cannot look for %s: %w", sharedFile, err)
	}
	if info.Link != "" || !info.Mode.IsRegular() {
		return f, errors.New(sharedFile + " is no regular file")
	}
	text, err := m.ReadFile(file)
	if err != nil {
		return f, fmt.Errorf("cannot read %s: %w", sharedFile, err)
	}
	// A map keeps each key as written, where a struct's field would match one of another case.
	var keys map[string]any
	if err := toml.Unmarshal(text, &keys); err != nil {
		var bad *toml.DecodeError
		if errors.As(err, &bad) {
			line, column := bad.Position()
			return f, fmt.Errorf("%s: line %d, column %d does not parse as TOML", sharedFile, line, column)
		}
		return f, errors.New(sharedFile + " does not parse as TOML")
	}
	return f, f.take(keys)
}

// take judges the file's keys, and keeps what the check needs of them.
func (f *secretsFile) take(keys map[string]any) error {
	f.secrets = map[string]secret{}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		switch v := keys[key]; key {
		case "root":
			var ok bool
			if f.root, ok = v.(bool); !ok {
				return refused("is no boolean", key)
			}
		case "if_missing":
			if v != "error" && v != "warn" && v != "ignore" {
				return refused("is not error, warn or ignore", key)
			}
		case "providers", "secrets":
			table, ok := v.(map[string]any)
			if !ok {
				return refused("is no table", key)
			}
			for _, name := range slices.Sorted(maps.Keys(table)) {
				entry, ok := table[name].(map[string]any)
				if !ok {
					return refused("is no table", key, name)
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
			return refused("is none that a host takes: root, if_missing, providers and secrets", key)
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
				return refused("is no table of labels", "providers", name, key)
			}
			for _, label := range slices.Sorted(maps.Keys(labels)) {
				if _, ok := labels[label].(string); !ok {
					return refused("is no string", "providers", name, key, label)
				}
			}
		default:
			return refused("is none that a provider takes: type and recipients", "providers", name, key)
		}
	}
	if entry["type"] != "age" {
		return refused("is not age", "providers", name, "type")
	}
	if entry["recipients"] == nil {
		return refused("holds no recipients", "providers", name)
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
			return refused("is none that a secret takes: provider and value, or default", "secrets", name, key)
		}
		if _, ok := entry[key].(string); !ok {
			return refused("is no string", "secrets", name, key)
		}
	}
	provider, _ := entry["provider"].(string)
	def, refers := entry["default"].(string)
	switch {
	case refers && len(entry) > 1:
		return refused("stands beside a provider or a value, as fnox set leaves it: take one of them out", "secrets", name, "default")
	case refers && !references.MatchString(def):
		return refused("holds more than ${NAME} references", "secrets", name, "default")
	case !refers && len(entry) != 2:
		return refused("holds no provider with its value, and no default", "secrets", name)
	}
	f.secrets[name] = secret{provider: provider, refs: reference.FindAllString(def, -1)}
	return nil
}
