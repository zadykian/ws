package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// miseSides are the sides of mise's config: MISE_ENV, the directory mise runs in, and the
// platforms that the side's lock holds.
var miseSides = []struct{ env, dir, platforms string }{
	{"host", "ubuntu/host", "linux-x64,linux-arm64"},
	{"guest", "ubuntu/guest", "linux-x64,linux-arm64"},
	{"macos", "macos", "macos-arm64"},
}

// miseTarget names mise's release file for the machine that runs the tool.
func miseTarget() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64":
		return "linux-x64", nil
	case "linux/arm64":
		return "linux-arm64", nil
	case "darwin/arm64":
		return "macos-arm64", nil
	}
	return "", fmt.Errorf("mise has no release that ws pins for %s/%s", runtime.GOOS, runtime.GOARCH)
}

// fetchMise downloads the mise that ws pins into dir, checked against its pinned sum, and returns
// its binary.
func (t *tree) fetchMise(ctx context.Context, dir string) (string, error) {
	target, err := miseTarget()
	if err != nil {
		return "", err
	}
	return t.fetchMiseFrom(ctx, target, t.mise.URL(target), dir)
}

// fetchMiseFrom downloads mise's archive for target from url, checks it and unpacks its binary.
func (t *tree) fetchMiseFrom(ctx context.Context, target, url, dir string) (string, error) {
	resp, err := t.gh.open(ctx, url)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	archive, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(archive)
	if got := hex.EncodeToString(sum[:]); got != t.mise.Sums[target] {
		return "", fmt.Errorf("mise %s for %s has the SHA-256 %s, not the pinned %s", t.mise.Version, target, got, t.mise.Sums[target])
	}
	zr, err := zstd.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", err
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("mise %s's archive holds no bin/mise", t.mise.Version)
		}
		if err != nil {
			return "", err
		}
		if _, rest, _ := strings.Cut(strings.TrimPrefix(h.Name, "./"), "/"); rest != "bin/mise" || h.Typeflag != tar.TypeReg {
			continue
		}
		bin := filepath.Join(dir, "mise")
		f, err := os.OpenFile(bin, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700) //nolint:gosec // a file of the run's own temp dir
		if err != nil {
			return "", err
		}
		_, err = io.Copy(f, io.LimitReader(tr, 512<<20))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return bin, err
	}
}

// runMise runs mise in the side's directory, with an environment built from nothing: its own
// directories under home, the tree trusted, the side's MISE_ENV and the token.
func (t *tree) runMise(ctx context.Context, bin, home, env, dir string, extra []string, args ...string) ([]byte, error) {
	root, err := filepath.Abs(t.root)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, append([]string{"-C", filepath.Join(root, dir)}, args...)...) //nolint:gosec // the pinned mise, checked by its sum
	cmd.Env = append([]string{
		"PATH=/usr/bin:/bin",
		"HOME=" + filepath.Join(home, "home"),
		"MISE_DATA_DIR=" + filepath.Join(home, "data"),
		"MISE_CONFIG_DIR=" + filepath.Join(home, "config"),
		"MISE_CACHE_DIR=" + filepath.Join(home, "cache"),
		"MISE_STATE_DIR=" + filepath.Join(home, "state"),
		"MISE_TRUSTED_CONFIG_PATHS=" + root,
		"MISE_ENV=" + env,
	}, extra...)
	if t.gh.token != "" {
		cmd.Env = append(cmd.Env, "GITHUB_TOKEN="+t.gh.token)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("MISE_ENV=%s mise %s: %w: %s", env, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// outdated is an entry of mise outdated --bump --json: the pin, the newest version or null where
// the pin is the newest, and the config that pins it.
type outdated struct {
	Requested string  `json:"requested"`
	Bump      *string `json:"bump"`
	Source    struct {
		Path string `json:"path"`
	} `json:"source"`
}

// miseTools bumps each side's tools to their newest versions in the roles' mise files, then locks
// each side that moved, which sums the new files.
func (t *tree) miseTools(ctx context.Context) error {
	home, err := os.MkdirTemp("", "pins-mise-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(home) }()
	bin := t.miseBin
	if bin == "" {
		if bin, err = t.fetchMise(ctx, home); err != nil {
			return err
		}
	}
	for _, side := range miseSides {
		out, err := t.runMise(ctx, bin, home, side.env, side.dir, nil, "outdated", "--bump", "--json")
		if err != nil {
			return err
		}
		var tools map[string]outdated
		if err := json.Unmarshal(out, &tools); err != nil {
			return fmt.Errorf("MISE_ENV=%s mise outdated: %w", side.env, err)
		}
		moved, err := t.bumpSide(side.env, tools)
		if err != nil {
			return err
		}
		if !moved {
			continue
		}
		if _, err := t.runMise(ctx, bin, home, side.env, side.dir, []string{"MISE_LOCKED=0"}, "lock", "--platform", side.platforms); err != nil {
			return err
		}
	}
	return nil
}

// bumpSide writes each newer version of a side's tools into the role's file that pins it, and
// reports whether one moved.
func (t *tree) bumpSide(env string, tools map[string]outdated) (bool, error) {
	root, err := filepath.EvalSymlinks(t.root)
	if err != nil {
		return false, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return false, err
	}
	names := make([]string, 0, len(tools))
	for name := range tools {
		names = append(names, name)
	}
	slices.Sort(names)
	files := map[string][]string{}
	var order []string
	for _, name := range names {
		o, id := tools[name], env+":"+name
		if _, held := holds[id]; held || o.Bump == nil || *o.Bump == o.Requested {
			continue
		}
		file, err := filepath.EvalSymlinks(o.Source.Path)
		if err != nil {
			return false, fmt.Errorf("%s: %w", id, err)
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return false, err
		}
		rel = filepath.ToSlash(rel)
		if ok, _ := path.Match("*/roles/*/mise."+env+".toml", rel); !ok || strings.HasPrefix(rel, "../") {
			return false, fmt.Errorf("%s is pinned in %s, which is no role's mise.%s.toml of the tree", id, file, env)
		}
		lines, ok := files[file]
		if !ok {
			text, err := os.ReadFile(file)
			if err != nil {
				return false, err
			}
			lines = strings.Split(string(text), "\n")
			order = append(order, file)
		}
		if files[file], err = bumpTool(lines, name, o.Requested, *o.Bump); err != nil {
			return false, fmt.Errorf("%s in %s: %w", id, rel, err)
		}
		t.r.moves = append(t.r.moves, move{id: id, old: o.Requested, new: *o.Bump})
	}
	for _, file := range order {
		if err := os.WriteFile(file, []byte(strings.Join(files[file], "\n")), 0o644); err != nil { //nolint:gosec // a file of the tree, which git keeps at 0644
			return false, err
		}
	}
	return len(order) > 0, nil
}

var tomlHeader = regexp.MustCompile(`^\s*\[`)

// bumpTool rewrites a tool's pin in [tools]: KEY = "OLD", KEY bare or quoted, or the version line
// of the table [tools."KEY"].
func bumpTool(lines []string, name, old, bump string) ([]string, error) {
	keys := []string{name, fmt.Sprintf("%q", name)}
	pin := regexp.MustCompile(`^\s*(` + regexp.QuoteMeta(keys[0]) + `|` + regexp.QuoteMeta(keys[1]) + `)\s*=\s*"` + regexp.QuoteMeta(old) + `"`)
	version := regexp.MustCompile(`^\s*version\s*=\s*"` + regexp.QuoteMeta(old) + `"`)
	section := ""
	for i, line := range lines {
		if tomlHeader.MatchString(line) {
			section = strings.TrimSpace(line)
			continue
		}
		switch {
		case section == "[tools]" && pin.MatchString(line):
			lines[i] = replacePin(line, pin.FindString(line), old, bump)
			return lines, nil
		case slices.Contains([]string{"[tools." + keys[0] + "]", "[tools." + keys[1] + "]"}, section) && version.MatchString(line):
			lines[i] = replacePin(line, version.FindString(line), old, bump)
			return lines, nil
		}
	}
	return nil, fmt.Errorf("[tools] pins no %s at %s", name, old)
}

// replacePin replaces the quoted old at the end of the line's match with the quoted bump.
func replacePin(line, match, old, bump string) string {
	return strings.TrimSuffix(match, `"`+old+`"`) + `"` + bump + `"` + line[len(match):]
}
