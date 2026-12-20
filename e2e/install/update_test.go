package install

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// TestUpdate runs ws update as root, from builds of this tree. The releases are stubs that record a
// call of ubuntu guest setup, which is all that ws update runs of the new ws. A real setup
// is the trial's to run (#1385). An update leaves a stub, which runs no update, so each case
// installs a build again. No case asks for the release that ws has already, as that runs the
// build's own setup. TestUpdateOfTheReleaseAloneRunsSetup of engine/cli tries it.
//
//nolint:paralleltest // the cases share one machine
func TestUpdate(t *testing.T) {
	e2e.Gate(t)
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := (machine{bin: bin, miserc: miserc}).guard(t, os.Getenv, root); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	up := updater{tmp: tmp, log: filepath.Join(tmp, "setup.log")}
	if err := up.builds(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := up.releases(); err != nil {
		t.Fatal(err)
	}
	up.url = serve(t, tmp)
	if err := writeMiserc(t.Context()); err != nil {
		t.Fatal(err)
	}
	e2e.Must(t, "1. A release's ws moves to the latest and runs its setup", up.latest)
	e2e.Must(t, "2. A trial's build is replaced, which ends the trial", up.trial)
	e2e.Must(t, "3. --version takes a pre-release, which the latest release is never", up.preRelease)
	e2e.Must(t, "4. A release older than this ws is refused, unless --version names it", up.older)
	e2e.Must(t, "5. A wrong sum and a missing release are refused, and ws stays as it was", up.wrongSum)
	e2e.Must(t, "6. A machine with no miserc has run no setup, so the update runs none", up.noMiserc)
	if os.Geteuid() != 0 {
		e2e.Must(t, "7. A user is refused before any download", up.user)
	}
}

// The cases below run ws update where it must refuse, and leave its code and message to
// engine/cli's tests, which prove each. A case checks the ws and the setups that a refusal leaves.

func (up updater) latest(ctx context.Context) error {
	if err := up.updated(ctx, "v0.1.0", nil, "v0.2.0"); err != nil {
		return err
	}
	return nothingLeft()
}

func (up updater) trial(ctx context.Context) error {
	if err := up.updated(ctx, "trial", nil, "v0.2.0"); err != nil {
		return err
	}
	return nothingLeft()
}

func (up updater) preRelease(ctx context.Context) error {
	if err := up.updated(ctx, "v0.1.0", []string{"--version", "0.4.0-rc.1"}, "v0.4.0-rc.1"); err != nil {
		return err
	}
	// A real pre-release is after the latest release, which is then refused.
	return up.kept(ctx, "v0.4.0-rc.1", nil)
}

func (up updater) older(ctx context.Context) error {
	if err := up.kept(ctx, "v2.0.0", nil); err != nil {
		return err
	}
	return up.moved(ctx, []string{"--version", "0.2.0"}, "v0.2.0")
}

func (up updater) wrongSum(ctx context.Context) error {
	return up.kept(ctx, "v0.1.0", [][]string{{"--version", "0.5.0"}, {"--version", "0.7.0"}})
}

func (up updater) noMiserc(ctx context.Context) error {
	if err := run(ctx, asRoot("rm", "-f", miserc)...); err != nil {
		return err
	}
	if err := up.install(ctx, "v0.1.0"); err != nil {
		return err
	}
	if err := up.update(ctx).Exits(0); err != nil {
		return err
	}
	if err := isWs(ctx, "v0.2.0"); err != nil {
		return err
	}
	if err := up.setups(""); err != nil {
		return err
	}
	if err := nothingLeft(); err != nil {
		return err
	}
	return writeMiserc(ctx)
}

func (up updater) user(ctx context.Context) error {
	if err := up.install(ctx, "v2.0.0"); err != nil {
		return err
	}
	_ = e2e.Run(ctx, "env", "WS_RELEASES_URL="+up.url, ws, "update")
	if err := isWs(ctx, "v2.0.0"); err != nil {
		return err
	}
	return nothingLeft()
}

// updated installs the build, then runs ws update with args as moved does.
func (up updater) updated(ctx context.Context, build string, args []string, want string) error {
	if err := up.install(ctx, build); err != nil {
		return err
	}
	return up.moved(ctx, args, want)
}

// moved runs ws update with args, which must move ws to want and run want's setup alone.
func (up updater) moved(ctx context.Context, args []string, want string) error {
	if err := up.update(ctx, args...).Exits(0); err != nil {
		return err
	}
	if err := isWs(ctx, want); err != nil {
		return err
	}
	return up.setups(want + " ubuntu guest setup")
}

// kept installs the build and runs ws update with each of runs, or once with no argument where
// runs is nil. Each must keep the build, run no setup and leave no download.
func (up updater) kept(ctx context.Context, build string, runs [][]string) error {
	if err := up.install(ctx, build); err != nil {
		return err
	}
	if runs == nil {
		runs = [][]string{nil}
	}
	for _, args := range runs {
		_ = up.update(ctx, args...)
	}
	if err := isWs(ctx, build); err != nil {
		return err
	}
	if err := up.setups(""); err != nil {
		return err
	}
	return nothingLeft()
}
