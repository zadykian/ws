package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
