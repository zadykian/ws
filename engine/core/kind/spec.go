package kind

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/resource"
)

// base holds the fields that every kind takes. Each kind embeds it, and Load alone reads it.
type base struct {
	// After names the one unit, KIND/NAME, that this one waits on. An after that no spec holds,
	// or a loop, fails the load.
	After string `toml:"after"`
	// When is the machine's facts that the unit needs; without them it plans nothing, and says why.
	When when `toml:"when"`
}

func (b base) waits() string { return b.After }

func (b base) condition() when { return b.When }

// unitKind is one unit's spec, of any kind.
type unitKind interface {
	waits() string
	condition() when
	// parts checks the spec and returns what makes the unit's resources as it plans. dir holds the
	// spec's own files, its templates and sources.
	parts(e Env, dir fs.FS) (func(context.Context) ([]resource.Resource, error), error)
}

// spec is one spec file: a table a kind, and a key under it a unit of that kind. A new kind is a
// field here, of a map to a type that implements unitKind, tagged with the kind's name.
type spec struct {
	File map[string]fileSpec `toml:"file"`
	Deb  map[string]debSpec  `toml:"deb"`
	// Binary is a program of a release, pinned by the SHA-256 of each architecture's file.
	Binary map[string]binarySpec `toml:"binary"`
	// Packages is apt's packages, whose names a template gives.
	Packages map[string]packagesSpec `toml:"packages"`
	// Tree is a directory unpacked from archives, each pinned by the SHA-256 of each architecture's
	// file.
	Tree map[string]treeSpec `toml:"tree"`
	// Dkms is a module's pinned source, which DKMS builds for the running kernel.
	Dkms map[string]dkmsSpec `toml:"dkms"`
	// Service is a systemd unit, with the files that one restart covers.
	Service map[string]serviceSpec `toml:"service"`
	// State is one small state with a cheap check.
	State map[string]stateSpec `toml:"state"`
	// Guard is a check that fails where a later unit would lock the machine out.
	Guard map[string]guardSpec `toml:"guard"`
	// Keys is a user's authorized_keys, whole.
	Keys map[string]keysSpec `toml:"keys"`
	// Compose is a project of Docker Compose, recreated where its files change.
	Compose map[string]composeSpec `toml:"compose"`
	// Credential is an input of the run, sealed by systemd-creds where systemd's units load it.
	Credential map[string]credentialSpec `toml:"credential"`
}

// parse fills the spec's text, named name in errors, with e.Data, pure's funcs, self, side, tool
// and data, and decodes it. specs holds the roles, the spec's own among them. A field that no kind has is an
// error.
func parse(e Env, specs fs.FS, name string, text []byte) (spec, error) {
	funcs := pure()
	// self is the path of the ws that runs the units, for a command of ws in a spec.
	funcs["self"] = func() (string, error) {
		if e.Self == "" {
			return "", errors.New("self: the path of the running ws is unknown")
		}
		return e.Self, nil
	}
	// side is the name of the side that ws unit serves, for a command that the side's group holds.
	funcs["side"] = func() (string, error) {
		if e.Side == "" {
			return "", errors.New("side: ws unit names no side here")
		}
		return e.Side, nil
	}
	// tool is the version that the role's mise files pin for a tool, so that a path into mise's
	// installs follows a bump of [tools].
	funcs["tool"] = toolFunc(e, specs, path.Dir(name))
	// data is a TOML file of the role's directory, as a map, so that both sides' specs read one
	// file of pins that their roles link.
	funcs["data"] = func(file string) (map[string]any, error) {
		return tomlData(specs, path.Dir(name), file)
	}
	filled, err := fill(name, text, funcs, e.Data)
	if err != nil {
		return spec{}, err
	}
	var s spec
	d := toml.NewDecoder(bytes.NewReader(filled))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return spec{}, fmt.Errorf("%s: %w", name, describe(err))
	}
	return s, nil
}

// toolFunc returns the template func tool for the role in dir of specs: the version that one of
// e.ToolsFiles there pins, as mise loads them all.
func toolFunc(e Env, specs fs.FS, dir string) func(string) (string, error) {
	return func(tool string) (string, error) {
		if len(e.ToolsFiles) == 0 {
			return "", errors.New("tool: ws unit names no mise file of the role here")
		}
		var files []string
		for _, f := range e.ToolsFiles {
			files = append(files, path.Join(dir, f))
		}
		return pinned(specs, files, tool)
	}
}

// pinned returns the version that [tools] of one of files pins for tool: a string, or a table's
// version. A missing file pins nothing. A tool in none of them, or in two, fails, as two pins
// of one tool would leave the version to mise's order of its files.
func pinned(specs fs.FS, files []string, tool string) (string, error) {
	var in []string
	var pin any
	for _, file := range files {
		text, err := fs.ReadFile(specs, file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("tool: %w", err)
		}
		var c struct {
			Tools map[string]any `toml:"tools"`
		}
		if err := toml.Unmarshal(text, &c); err != nil {
			return "", fmt.Errorf("tool: %s: %w", file, err)
		}
		if v, ok := c.Tools[tool]; ok {
			in, pin = append(in, file), v
		}
	}
	if len(in) == 0 {
		return "", fmt.Errorf("tool: none of %s pins %s", strings.Join(files, ", "), tool)
	}
	if len(in) > 1 {
		return "", fmt.Errorf("tool: %s is pinned in each of %s; pin it in one", tool, strings.Join(in, ", "))
	}
	switch v := pin.(type) {
	case string:
		return v, nil
	case map[string]any:
		if s, ok := v["version"].(string); ok {
			return s, nil
		}
	}
	return "", fmt.Errorf("tool: %s pins no version of %s", in[0], tool)
}

// tomlData decodes file, a path below the role's directory dir, as TOML. A path that leaves the
// directory is refused, so that a spec reads its own role's files alone.
func tomlData(specs fs.FS, dir, file string) (map[string]any, error) {
	if !fs.ValidPath(file) {
		return nil, fmt.Errorf("data: %q is no path below the role's directory", file)
	}
	text, err := fs.ReadFile(specs, path.Join(dir, file))
	if err != nil {
		return nil, fmt.Errorf("data: %w", err)
	}
	var v map[string]any
	if err := toml.Unmarshal(text, &v); err != nil {
		return nil, fmt.Errorf("data: %s: %w", path.Join(dir, file), err)
	}
	return v, nil
}

// describe says where in the spec go-toml's error lies, as its own text names no field.
func describe(err error) error {
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) {
		var keys []string
		for _, e := range strict.Errors {
			row, _ := e.Position()
			keys = append(keys, fmt.Sprintf("%s (line %d)", strings.Join(e.Key(), "."), row))
		}
		return fmt.Errorf("no kind takes the field %s", strings.Join(keys, ", "))
	}
	var bad *toml.DecodeError
	if errors.As(err, &bad) {
		row, col := bad.Position()
		if key := bad.Key(); len(key) > 0 {
			return fmt.Errorf("%s (line %d, column %d): %w", strings.Join(key, "."), row, col, err)
		}
		return fmt.Errorf("line %d, column %d: %w", row, col, err)
	}
	return err
}

// units returns the spec's units by their names, KIND/NAME, each kind read from its field's tag.
func (s spec) units() map[string]unitKind {
	all := map[string]unitKind{}
	v := reflect.ValueOf(s)
	for i := range v.NumField() {
		kind := v.Type().Field(i).Tag.Get("toml")
		for it := v.Field(i).MapRange(); it.Next(); {
			all[kind+"/"+it.Key().String()] = it.Value().Interface().(unitKind)
		}
	}
	return all
}
