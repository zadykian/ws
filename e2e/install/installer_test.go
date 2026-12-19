package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zadykian/ws/internal/e2e"
)

// aside is where a case moves /usr/local/bin, and reset moves it back from.
const aside = "/usr/local/bin.aside"

// installer runs install.sh against the releases that url serves from tmp/serve.
type installer struct {
	root, tmp, url string
}

// install runs install.sh as root with the settings, from a stdin that is a pipe, as curl's is.
func (in installer) install(ctx context.Context, settings ...string) e2e.Result {
	args := append([]string{"env", "WS_RELEASES_URL=" + in.url}, settings...)
	return e2e.Cmd{Args: asRoot(append(args, "sh", in.root+"/install.sh")...), Stdin: strings.NewReader("\n")}.Run(ctx)
}

// installOn runs install.sh as install does, with a fake uname that answers the system and the
// machine first on its PATH. Its Result holds stderr in its stdout, as 2>&1 joins them.
func (in installer) installOn(ctx context.Context, system, machine string) (e2e.Result, error) {
	dir := filepath.Join(in.tmp, "fake", system+"-"+machine)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return e2e.Result{}, err
	}
	uname := fmt.Sprintf("#!/bin/sh\ncase $1 in\n-s) echo %s ;;\n-m) echo %s ;;\nesac\n", system, machine)
	if err := os.WriteFile(filepath.Join(dir, "uname"), []byte(uname), 0o755); err != nil { //nolint:gosec // root runs it as uname
		return e2e.Result{}, err
	}
	args := asRoot("env", "PATH="+dir+":"+os.Getenv("PATH"), "WS_RELEASES_URL="+in.url, "sh", in.root+"/install.sh")
	return e2e.Cmd{Args: args, Stdin: strings.NewReader("\n"), Show: io.Discard}.Run(ctx), nil
}

// reset removes what a run of install.sh leaves, and puts back what a case changed in /usr/local,
// so that each case starts as a new machine.
func (in installer) reset(ctx context.Context) error {
	if _, err := os.Stat(aside); err == nil {
		if err := run(ctx, asRoot("rm", "-rf", bin)...); err != nil {
			return err
		}
		if err := run(ctx, asRoot("mv", aside, bin)...); err != nil {
			return err
		}
	}
	if err := run(ctx, asRoot("chown", "0:0", "/usr/local", bin)...); err != nil {
		return err
	}
	if err := run(ctx, asRoot("chmod", "755", "/usr/local", bin)...); err != nil {
		return err
	}
	left, err := filepath.Glob(downloads)
	if err != nil {
		return err
	}
	return run(ctx, asRoot(append([]string{"rm", "-rf", ws}, left...)...)...)
}

// releases writes the releases that the server serves: stubs of ws for each target, which print
// their release and target, and the releases that install.sh must refuse.
func (in installer) releases() error {
	for _, release := range []string{"v0.2.0", "v0.3.0", "v0.4.0-rc.1", "v0.5.0", "v0.6.0", "v0.7.0"} {
		if err := os.MkdirAll(in.download(release), 0o750); err != nil {
			return err
		}
	}
	for _, target := range []string{"linux-amd64", "linux-arm64", "darwin-arm64"} {
		for _, release := range []string{"v0.2.0", "v0.3.0", "v0.4.0-rc.1"} {
			if err := in.stub(release, target, release); err != nil {
				return err
			}
		}
	}
	for _, release := range []string{"v0.2.0", "v0.3.0", "v0.4.0-rc.1"} {
		if err := in.sums(release); err != nil {
			return err
		}
	}
	// A release whose sums are not its file's, and one that lists a file that it lacks.
	if err := in.stub("v0.5.0", "linux-amd64", "v0.5.0"); err != nil {
		return err
	}
	zeros := strings.Repeat("0", 64) + "  ws-linux-amd64\n"
	if err := os.WriteFile(filepath.Join(in.download("v0.5.0"), "ws.sha256"), []byte(zeros), 0o600); err != nil {
		return err
	}
	sums, err := os.ReadFile(filepath.Join(in.download("v0.2.0"), "ws.sha256"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(in.download("v0.6.0"), "ws.sha256"), sums, 0o600); err != nil { //nolint:gosec // the test's own temp dir
		return err
	}
	// A release whose ws prints another version, with sums that fit it.
	if err := in.stub("v0.7.0", "linux-amd64", "v0.0.1"); err != nil {
		return err
	}
	if err := in.sums("v0.7.0"); err != nil {
		return err
	}
	return in.latest("v0.2.0")
}

// download is the directory of the release.
func (in installer) download(release string) string {
	return filepath.Join(in.tmp, "serve", "download", release)
}

// latest makes release the one that /latest redirects to.
func (in installer) latest(release string) error {
	return os.WriteFile(filepath.Join(in.tmp, "serve", "latest"), []byte(release+"\n"), 0o600)
}

// stub writes the release's stub of ws for the target, which prints version as ws version.
func (in installer) stub(release, target, version string) error {
	text := fmt.Sprintf("#!/bin/sh\ncase $1 in\nversion) echo %s ;;\ntarget) echo %s ;;\nesac\n", version, target)
	return os.WriteFile(filepath.Join(in.download(release), "ws-"+target), []byte(text), 0o600)
}

// sums writes the release's ws.sha256 for the stubs in its directory, as sha256sum ws-* does.
func (in installer) sums(release string) error {
	files, err := filepath.Glob(filepath.Join(in.download(release), "ws-*"))
	if err != nil {
		return err
	}
	var lines strings.Builder
	for _, file := range files {
		data, err := os.ReadFile(file) //nolint:gosec // a stub this test wrote
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(&lines, "%s  %s\n", hex.EncodeToString(sum[:]), filepath.Base(file))
	}
	return os.WriteFile(filepath.Join(in.download(release), "ws.sha256"), []byte(lines.String()), 0o600)
}

// installed fails unless /usr/local/bin/ws is root's, 0755, and prints want as its version and
// target.
func installed(ctx context.Context, want string) error {
	mode := e2e.Run(ctx, asRoot("stat", "-c", "%u:%g %a", ws)...)
	if err := e2e.Equal(mode.Text(), "0:0 755"); err != nil {
		return fmt.Errorf("ws is not 0:0 and 755: %w", err)
	}
	got := e2e.Run(ctx, ws, "version").Text() + " " + e2e.Run(ctx, ws, "target").Text()
	if err := e2e.Equal(got, want); err != nil {
		return fmt.Errorf("ws is not the stub %s: %w", want, err)
	}
	return nil
}

// nothingInstalled fails where a refused run left ws or a download in /usr/local/bin.
func nothingInstalled() error {
	if _, err := os.Stat(ws); !errors.Is(err, os.ErrNotExist) {
		return errors.New("a refused install left ws")
	}
	if err := nothingLeft(); err != nil {
		return fmt.Errorf("a refused install left a download: %w", err)
	}
	return nil
}

// refused returns nil where the command exited by itself with a code other than 0, and else an
// error that opens with what.
func refused(r e2e.Result, what string) error {
	if r.Code == 0 {
		return errors.New(what)
	}
	if r.Code < 0 {
		return fmt.Errorf("%s: %w", what, r.Exits(1))
	}
	return nil
}

// says fails unless the command's stderr matches the pattern, as grep -q reads it.
func says(r e2e.Result, pattern, what string) error {
	if !regexp.MustCompile(pattern).MatchString(r.Stderr) {
		return fmt.Errorf("%s: got stderr %q, want a match of %q", what, r.Stderr, pattern)
	}
	return nil
}
