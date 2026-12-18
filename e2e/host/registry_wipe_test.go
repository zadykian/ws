package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// bigRef is check 25's repository in the build cache's registry, as main reaches it.
	bigRef = "127.0.0.1:14400/ws-check-25"
	// bigBuildBound bounds check 25's build of an image over 2 GiB and the push of its cache.
	bigBuildBound = 10 * time.Minute
	// spaceBound bounds the wait for the cache's space after the wipe.
	spaceBound = 2 * time.Minute
	// bigDockerfile is check 25's build: a layer of 2304 MiB of noise, past the cache's 2 GiB, which
	// no compression shrinks.
	bigDockerfile = "FROM docker.io/library/busybox:latest\nRUN dd if=/dev/urandom of=/big bs=1M count=2304\n"
)

// wipeUnderBuild holds check 25 of the real machine's forks: a wipe of the build cache under a
// build leaves the next build whole. The cache takes 2 GiB. A build
// over it pushes its cache, the wipe runs as the push passes the mark, and the next build passes.
func wipeUnderBuild(t *testing.T) {
	saved := t.TempDir() + "/values.yml"
	halt(t, e2e.Run(t.Context(), "cp", valuesFile, saved).Exits(0))
	e2e.Must(t, "25 the wipe under a build", func(ctx context.Context) error {
		err := wipedBuild(ctx)
		// The cache's size goes back by a setup, whatever the case's end.
		back, cancel := context.WithTimeout(context.WithoutCancel(ctx), setupBound+e2e.Bound)
		defer cancel()
		if cp := e2e.Run(back, "cp", saved, valuesFile).Exits(0); cp != nil {
			return errors.Join(err, cp)
		}
		return errors.Join(err, applies(back))
	})
}

// wipedBuild sets the cache to 2 GiB, runs the build that pushes past it, wipes the cache under
// the push, and runs the next build.
func wipedBuild(ctx context.Context) error {
	if err := e2e.Run(ctx, "sh", "-c", "echo 'WS_REGISTRY: {cache: 2GiB}' >>"+valuesFile).Exits(0); err != nil {
		return err
	}
	if err := applies(ctx); err != nil {
		return fmt.Errorf("the setup with a cache of 2 GiB: %w", err)
	}
	defer e2e.Run(context.WithoutCancel(ctx), inMain("docker", "builder", "prune", "--all", "--force")...)
	big, err := buildDir(ctx, bigDockerfile)
	defer e2e.Run(context.WithoutCancel(ctx), inMain("rm", "-rf", big)...)
	if err != nil {
		return err
	}
	done := make(chan e2e.Result, 1)
	go func() {
		done <- e2e.Cmd{Args: inMain("docker", "buildx", "build", "--quiet", "--cache-to", "type=registry,ref="+bigRef+",mode=max", big),
			Bound: bigBuildBound}.Run(ctx)
	}()
	var build *e2e.Result
	mark := e2e.Poll(ctx, bigBuildBound, e2e.Step, func(ctx context.Context) error {
		select {
		case r := <-done:
			build = &r
			return nil
		default:
		}
		return pastMark("ws/registry/cache")(ctx)
	})
	if build != nil {
		return fmt.Errorf("the build ended before its push passed the cache's mark: %w", build.Exits(0))
	}
	if mark != nil {
		return errors.Join(mark, (<-done).Exits(0))
	}
	wiped := e2e.Cmd{Args: []string{ws, "ubuntu", "host", "registry", "wipe"}, Bound: wipeBound}.Run(ctx).Exits(0)
	// The build may fail, as its push lost the cache: it must end.
	if r := <-done; r.Code < 0 {
		return errors.Join(wiped, fmt.Errorf("the build under the wipe did not end: %w", r.Exits(0)))
	}
	if wiped != nil {
		return wiped
	}
	// ZFS frees the removed files' blocks over the transaction groups after the wipe, and a write
	// meanwhile exceeds the refquota. The runbook's next build came minutes later.
	if err := e2e.Poll(ctx, spaceBound, e2e.Step, underMark("ws/registry/cache")); err != nil {
		return fmt.Errorf("the cache's space after the wipe: %w", err)
	}
	next, err := buildDir(ctx, cachedDockerfile)
	defer e2e.Run(context.WithoutCancel(ctx), inMain("rm", "-rf", next)...)
	if err != nil {
		return err
	}
	return e2e.Cmd{Args: inMain("docker", "buildx", "build", "--quiet", "--cache-to", "type=registry,ref="+bigRef+",mode=max", next),
		Bound: buildBound}.Run(ctx).Exits(0)
}

// buildDir makes a directory in main that holds the Dockerfile, and gives its path, empty where
// mktemp failed. cat reads its input as given. Install's /dev/stdin would open the pipe again, and
// main refuses that, as the pipe's owner, the host's root, maps to no user in main.
func buildDir(ctx context.Context, dockerfile string) (string, error) {
	dir, err := text(ctx, inMain("mktemp", "-d")...)
	if err != nil {
		return "", err
	}
	write := e2e.Cmd{Args: inMain("sh", "-c", `umask 022 && cat >"$1"`, "sh", dir+"/Dockerfile"), Stdin: strings.NewReader(dockerfile)}
	return dir, write.Run(ctx).Exits(0)
}
