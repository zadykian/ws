package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// fileList is go list's template of a package's files, a line each. Its own tests' files are there,
// as deadcode's second run reports them for a package that serves tests.
const fileList = `{{$dir := .Dir}}{{range .GoFiles}}{{$dir}}/{{.}}
{{end}}{{range .TestGoFiles}}{{$dir}}/{{.}}
{{end}}`

// toolPath builds go.mod's deadcode and returns its path. It takes the host's environment, as go
// tool builds a tool for GOOS, and a binary of the other system cannot run here.
func toolPath(stderr io.Writer) (string, error) {
	cmd := exec.Command("go", "tool", "-n", "deadcode")
	cmd.Stderr = stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go tool -n deadcode: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// unreached returns the functions of the patterns' packages that no program reaches on Linux nor on
// the Mac, the two systems that ws runs on.
func unreached(tool string, patterns []string, stderr io.Writer) ([]function, error) {
	var platforms []platform
	for _, goos := range []string{"linux", "darwin"} {
		p, err := read(goos, tool, patterns, stderr)
		if err != nil {
			return nil, fmt.Errorf("GOOS=%s: %w", goos, err)
		}
		platforms = append(platforms, p)
	}
	return join(platforms...), nil
}

// read runs go list under goos, then deadcode from the programs alone, then deadcode with the tests
// over the packages that serve them.
func read(goos, tool string, patterns []string, stderr io.Writer) (platform, error) {
	files, err := builtFiles(goos, patterns, stderr)
	if err != nil {
		return platform{}, err
	}
	programs, err := reported(goos, tool, append([]string{"-json"}, patterns...), stderr)
	if err != nil {
		return platform{}, err
	}
	tests, err := reported(goos, tool, append([]string{"-json", "-test", "-filter", support.String()}, patterns...), stderr)
	if err != nil {
		return platform{}, err
	}
	return newPlatform(files, programs, tests), nil
}

// builtFiles returns the files that goos builds, tests included, by their paths from the working
// directory, as deadcode names them.
func builtFiles(goos string, patterns []string, stderr io.Writer) (map[string]bool, error) {
	out, err := output(goos, stderr, "go", append([]string{"list", "-f", fileList}, patterns...)...)
	if err != nil {
		return nil, err
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for path := range strings.Lines(string(out)) {
		if path = strings.TrimSpace(path); path == "" {
			continue
		}
		rel, err := filepath.Rel(wd, path)
		if err != nil {
			return nil, err
		}
		files[rel] = true
	}
	return files, nil
}

// reported runs deadcode, which exits with 0 where it reports a function too.
func reported(goos, tool string, args []string, stderr io.Writer) ([]pkg, error) {
	out, err := output(goos, stderr, tool, args...)
	if err != nil {
		return nil, err
	}
	var pkgs []pkg
	if err := json.Unmarshal(out, &pkgs); err != nil {
		return nil, fmt.Errorf("deadcode's output: %w", err)
	}
	return pkgs, nil
}

// output runs the command for goos and returns its output. ws builds without cgo, which the other
// system's packages would want a C compiler for.
func output(goos string, stderr io.Writer, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...) //nolint:gosec // go or its deadcode, on the gate's own patterns
	cmd.Env = append(cmd.Environ(), "GOOS="+goos, "CGO_ENABLED=0")
	cmd.Stderr = stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(name), err)
	}
	return out, nil
}
