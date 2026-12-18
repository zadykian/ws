package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// cacheRef is the build cache's repository in the host's registry, as main reaches it.
	cacheRef = "127.0.0.1:14400/ci/cache"
	// cacheTags is the list of the cache's tags, from the registry on the host.
	cacheTags = "http://127.0.0.1:14400/v2/ci/cache/tags/list"
	// buildBound bounds a build in main, which pulls its base image.
	buildBound = 5 * time.Minute
	// wipeBound bounds a run of the registry's wipe.
	wipeBound = 2 * time.Minute
	// fillBound bounds the noise that fills a dataset past its mark, some GiB.
	fillBound = 5 * time.Minute
)

// cachedDockerfile is the build of buildCached: its RUN step alone is the build's own.
const cachedDockerfile = "FROM docker.io/library/busybox:latest\nRUN echo built >/stamp\n"

// runStep matches the line of BuildKit's plain progress that numbers cachedDockerfile's RUN step.
var runStep = regexp.MustCompile(`^#([0-9]+) \[[^]]*\] RUN echo built`)

// buildCache checks the build cache's registry after the mirrors' cases: main pushes BuildKit's
// cache to its device and reads it back. The wipe's unit empties a dataset past its mark alone
// (.github/workflows/README.md#the-registry-cases).
func buildCache(t *testing.T) {
	const dir = "/var/lib/registry/cache"
	e2e.Check(t, "the cache's registry runs and listens on its port alone", servesAlone("ws-registry@cache.service", 14400))
	e2e.Check(t, "the cache's unit writes its own dataset alone",
		printing(dir, "systemctl", "show", "--property", "ReadWritePaths", "--value", "ws-registry@cache.service"))
	e2e.Check(t, "the cache's dataset is a ZFS mount", printing("zfs", "findmnt", "-n", "-o", "FSTYPE", dir))
	e2e.Check(t, "main's device registry-cache connects to its port as its id", registryDevice("registry-cache", 14400))
	e2e.Must(t, "main pushes a build cache and reads it back", buildCached)
	e2e.Check(t, "the registry holds the cache's repository", tagged)
	// The wipe's unit does nothing under the mark: the cache of the build stays.
	e2e.Check(t, "the wipe's timer is enabled", ran("systemctl", "is-enabled", "--quiet", "ws-registry-wipe.timer"))
	e2e.Must(t, "a run of the wipe under the mark keeps the cache", func(ctx context.Context) error {
		if err := wipe(ctx); err != nil {
			return err
		}
		return tagged(ctx)
	})
	// A dataset past the mark is emptied whole. The mount stays, and its registry answers again.
	e2e.Must(t, "the wipe empties the cache's dataset past the mark", wipesPastTheMark(dir, "ws/registry/cache"))
	e2e.Check(t, "the cache's registry answers again, with the repository gone", func(ctx context.Context) error {
		if err := e2e.Poll(ctx, registryUpBound, e2e.Step, answers(14400)); err != nil {
			return err
		}
		return printing("404", "curl", "--silent", "--max-time", "10", "--output", "/dev/null", "--write-out", "%{http_code}", cacheTags)(ctx)
	})
	e2e.Must(t, "the wipe empties the mirrors' dataset past the mark", wipesPastTheMark("/var/lib/registry/mirrors", "ws/registry/mirrors"))
	e2e.Check(t, "each mirror answers again", func(ctx context.Context) error {
		for port := 14401; port <= 14403; port++ {
			if err := e2e.Poll(ctx, registryUpBound, e2e.Step, answers(port)); err != nil {
				return err
			}
		}
		return nil
	})
	wipeUnderBuild(t)
}

// tagged holds where the registry lists the tag latest of the cache's repository.
func tagged(ctx context.Context) error {
	tags, err := text(ctx, "curl", "--silent", "--fail", "--max-time", "10", cacheTags)
	if err != nil {
		return err
	}
	if !strings.Contains(tags, `"latest"`) {
		return fmt.Errorf("the cache's tags: got %q, want one \"latest\"", tags)
	}
	return nil
}

// wipe runs the registry's wipe once.
func wipe(ctx context.Context) error {
	return e2e.Cmd{Args: []string{"systemctl", "start", "ws-registry-wipe.service"}, Bound: wipeBound}.Run(ctx).Exits(0)
}

// buildCached runs in main. A first build exports its cache to the registry and the local cache
// goes. A second build, from the registry alone, must find its RUN step cached. The base image may
// stay in the store, so any other CACHED step proves nothing.
func buildCached(ctx context.Context) error {
	dir, err := buildDir(ctx, cachedDockerfile)
	if dir != "" {
		defer e2e.Run(context.WithoutCancel(ctx), inMain("rm", "-rf", dir)...)
	}
	if err != nil {
		return err
	}
	first := e2e.Cmd{Args: inMain("docker", "buildx", "build", "--quiet", "--cache-to", "type=registry,ref="+cacheRef+",mode=max", dir),
		Bound: buildBound}
	if err := first.Run(ctx).Exits(0); err != nil {
		return err
	}
	if err := e2e.Run(ctx, inMain("docker", "builder", "prune", "--all", "--force")...).Exits(0); err != nil {
		return err
	}
	// Show joins the progress, which BuildKit writes to stderr, to stdout, as 2>&1 does.
	second := e2e.Cmd{Args: inMain("docker", "buildx", "build", "--progress=plain", "--cache-from", "type=registry,ref="+cacheRef, dir),
		Bound: buildBound, Show: io.Discard}
	r := second.Run(ctx)
	if err := r.Exits(0); err != nil {
		return err
	}
	return stepCached(r.Stdout)
}

// stepCached holds where the build's log says CACHED for the step that runs cachedDockerfile's RUN.
func stepCached(log string) error {
	step := ""
	for line := range strings.Lines(log) {
		if m := runStep.FindStringSubmatch(line); m != nil {
			step = m[1]
			break
		}
	}
	if step == "" {
		return errors.New("the second build's log names no step of the RUN")
	}
	for line := range strings.Lines(log) {
		if strings.TrimSuffix(line, "\n") == "#"+step+" CACHED" {
			return nil
		}
	}
	return fmt.Errorf("the second build's log has no line #%s CACHED", step)
}

// pastMark holds where ZFS counts the bytes that the dataset refers to past 80% of its refquota.
func pastMark(dataset string) func(context.Context) error {
	return func(ctx context.Context) error {
		held, quota, err := heldOf(ctx, dataset)
		if err != nil {
			return err
		}
		if held*100 <= quota*80 {
			return fmt.Errorf("%s refers to %d bytes, want more than 80%% of its refquota %d", dataset, held, quota)
		}
		return nil
	}
}

// underMark holds where the dataset refers to 80% of its refquota or less.
func underMark(dataset string) func(context.Context) error {
	return func(ctx context.Context) error {
		held, quota, err := heldOf(ctx, dataset)
		if err != nil {
			return err
		}
		if held*100 > quota*80 {
			return fmt.Errorf("%s refers to %d bytes, past 80%% of its refquota %d", dataset, held, quota)
		}
		return nil
	}
}

// heldOf gives the bytes that the dataset refers to, and its refquota.
func heldOf(ctx context.Context, dataset string) (held, quota int64, err error) {
	got, err := text(ctx, "zfs", "get", "-Hp", "-o", "value", "referenced,refquota", dataset)
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(got)
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("zfs gave %q, want the referenced bytes and the refquota", got)
	}
	if held, err = strconv.ParseInt(fields[0], 10, 64); err != nil {
		return 0, 0, err
	}
	if quota, err = strconv.ParseInt(fields[1], 10, 64); err != nil {
		return 0, 0, err
	}
	return held, quota, nil
}

// wipesPastTheMark is a case that writes noise below dir to 82% of the dataset's refquota, past its
// mark, and runs the wipe's unit, which must empty dir. The refquota is a share of the pool, 5% by
// default.
func wipesPastTheMark(dir, dataset string) func(context.Context) error {
	return func(ctx context.Context) error {
		got, err := text(ctx, "zfs", "get", "-Hp", "-o", "value", "refquota", dataset)
		if err != nil {
			return err
		}
		quota, err := strconv.ParseInt(got, 10, 64)
		if err != nil {
			return fmt.Errorf("the refquota of %s: %w", dataset, err)
		}
		fill := e2e.Cmd{Args: []string{"dd", "if=/dev/urandom", "of=" + dir + "/filler", "bs=1M",
			"count=" + strconv.FormatInt(quota*82/100/mib, 10), "status=none"}, Bound: fillBound}
		if err := fill.Run(ctx).Exits(0); err != nil {
			return err
		}
		if err := e2e.Poll(ctx, 30*time.Second, e2e.Step, pastMark(dataset)); err != nil {
			return err
		}
		if err := wipe(ctx); err != nil {
			return err
		}
		if err := empty("find", dir, "-mindepth", "1", "-maxdepth", "1")(ctx); err != nil {
			return fmt.Errorf("the wipe left %s full: %w", dir, err)
		}
		return printing("zfs", "findmnt", "-n", "-o", "FSTYPE", dir)(ctx)
	}
}

// stepCached finds the RUN step by its number, so a base image's CACHED line passes for none.
func TestStepCached(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, log string
		holds     bool
	}{
		{"a cached RUN step holds", "#4 [1/2] FROM docker.io/library/busybox:latest\n#4 CACHED\n" +
			"#5 [2/2] RUN echo built >/stamp\n#5 CACHED\n", true},
		{"a RUN step that ran fails", "#4 [1/2] FROM docker.io/library/busybox:latest\n#4 CACHED\n" +
			"#5 [2/2] RUN echo built >/stamp\n#5 DONE 0.1s\n", false},
		{"a log with no RUN step fails", "#4 [1/2] FROM docker.io/library/busybox:latest\n#4 CACHED\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if err := e2e.Equal(stepCached(c.log) == nil, c.holds); err != nil {
				t.Errorf("holds: %v, by %v", err, stepCached(c.log))
			}
		})
	}
}
