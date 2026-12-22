package host

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// registryUpBound bounds the wait for a registry to answer after its start.
const registryUpBound = time.Minute

// registryMirrors are the mirrors that the default WS_REGISTRY lists, in its order: the Nth at port
// 14400+N and debug port 14500+N. Each image is a small public one, named by its upstream's own docs.
var registryMirrors = []struct{ upstream, image string }{
	{"docker.io", "docker.io/library/hello-world:latest"},
	{"ghcr.io", "ghcr.io/jqlang/jq:latest"},
	{"mcr.microsoft.com", "mcr.microsoft.com/mcr/hello-world:latest"},
}

// mirrors checks the registry's mirrors after main's setup: each serves main's second pull. A pull
// falls back to its upstream where its mirror is down, and a mirror takes no push
// (.github/workflows/host.md#the-registry-cases).
func mirrors(t *testing.T) {
	const dir = "/var/lib/registry/mirrors"
	for i, m := range registryMirrors {
		port := 14401 + i
		e2e.Check(t, m.upstream+"'s mirror runs and listens on its port alone", servesAlone("ws-registry@"+m.upstream+".service", port))
		e2e.Check(t, fmt.Sprintf("main's device registry-mirror-%d connects to its port as its id", i+1),
			registryDevice(fmt.Sprintf("registry-mirror-%d", i+1), port))
	}
	e2e.Check(t, "main holds the host's file of mirrors",
		same("/etc/ws/registry/mirrors.toml", inMain("cat", "/etc/ws/registry/mirrors.toml")...))
	for i, m := range registryMirrors {
		e2e.Must(t, "main's second pull of "+m.image+" is served by "+m.upstream+"'s mirror", pulledTwice(i+1, m.image))
	}
	e2e.Check(t, "the mirrors' dataset is a ZFS mount, which holds each mirror's data", func(ctx context.Context) error {
		if err := prints(ctx, "zfs", "findmnt", "-n", "-o", "FSTYPE", dir); err != nil {
			return err
		}
		r := e2e.Run(ctx, "find", dir+"/ghcr.io", "-mindepth", "1", "-maxdepth", "1")
		if err := r.Exits(0); err != nil {
			return err
		}
		if r.Stdout == "" {
			return fmt.Errorf("%s/ghcr.io holds nothing", dir)
		}
		return nil
	})
	// A mirror that is down costs a pull its fallback: the upstream's own server, after the mirror's.
	ghcr, jq := "ws-registry@"+registryMirrors[1].upstream+".service", registryMirrors[1].image
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) { e2e.Run(ctx, "systemctl", "start", ghcr) })
	e2e.Fatal(t, e2e.Run(t.Context(), "systemctl", "stop", ghcr).Exits(0))
	e2e.Fatal(t, e2e.Run(t.Context(), inMain("docker", "rmi", jq)...).Exits(0))
	e2e.Must(t, "main pulls from ghcr.io where its mirror is down", func(ctx context.Context) error {
		return e2e.Cmd{Args: inMain("docker", "pull", "--quiet", jq), Bound: 2 * time.Minute}.Run(ctx).Exits(0)
	})
	e2e.Fatal(t, e2e.Run(t.Context(), "systemctl", "start", ghcr).Exits(0))
	e2e.Check(t, "the mirror answers again after its start", func(ctx context.Context) error {
		return e2e.Poll(ctx, registryUpBound, e2e.Step, answers(14402))
	})
	// A mirror takes no push, as a proxy refuses every write. Its own answer is a 4xx: a refused
	// connection or a timeout is no refusal.
	e2e.Check(t, "a mirror answers the start of an upload with a client error", func(ctx context.Context) error {
		got, err := text(ctx, "curl", "--silent", "--max-time", "10", "--output", "/dev/null", "--write-out", "%{http_code}",
			"--request", "POST", "http://127.0.0.1:14401/v2/ci/pushed/blobs/uploads/")
		if err != nil {
			return err
		}
		if code, err := strconv.Atoi(got); err != nil || code < 400 || code >= 500 {
			return fmt.Errorf("the mirror's answer to an upload: got %q, want a code of 4xx", got)
		}
		return nil
	})
	e2e.Fatal(t, e2e.Run(t.Context(), inMain("docker", "tag", registryMirrors[0].image, "127.0.0.1:14401/ci/pushed:1")...).Exits(0))
	e2e.Check(t, "a push to a mirror fails", func(ctx context.Context) error {
		push := e2e.Cmd{Args: inMain("docker", "push", "127.0.0.1:14401/ci/pushed:1"), Bound: 2 * time.Minute}
		if err := push.Run(ctx).Refused(); err != nil {
			return fmt.Errorf("a push to a mirror passed: %w", err)
		}
		return nil
	})
}

// servesAlone is a case whose registry's unit is active and listens on its port at the loopback
// alone.
func servesAlone(unit string, port int) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := e2e.Run(ctx, "systemctl", "is-active", "--quiet", unit).Exits(0); err != nil {
			return err
		}
		return listening(port, fmt.Sprintf("127.0.0.1:%d", port))(ctx)
	}
}

// registryDevice is a case whose device of main connects to the registry's port on the host's
// loopback, from the same port in main, as main's id.
func registryDevice(device string, port int) func(context.Context) error {
	address := fmt.Sprintf("tcp:127.0.0.1:%d", port)
	return devices("main", device, "listen", address, "connect", address, "security.uid", "900001")
}

// hits gives the manifests' and blobs' hits that the Nth mirror counts, from its debug server.
func hits(ctx context.Context, n int) (int64, error) {
	vars, err := text(ctx, "curl", "--silent", "--fail", "--max-time", "10", fmt.Sprintf("http://127.0.0.1:%d/debug/vars", 14500+n))
	if err != nil {
		return 0, err
	}
	return hitsIn(vars), nil
}

// pulledTwice is a case that pulls the image in main, removes it and pulls it again, and wants the
// Nth mirror's hits up.
func pulledTwice(n int, image string) func(context.Context) error {
	return func(ctx context.Context) error {
		pull := e2e.Cmd{Args: inMain("docker", "pull", "--quiet", image), Bound: pullBound}
		if err := pull.Run(ctx).Exits(0); err != nil {
			return err
		}
		before, err := hits(ctx, n)
		if err != nil {
			return err
		}
		if err := e2e.Run(ctx, inMain("docker", "rmi", image)...).Exits(0); err != nil {
			return err
		}
		if err := pull.Run(ctx).Exits(0); err != nil {
			return err
		}
		after, err := hits(ctx, n)
		if err != nil {
			return err
		}
		if after <= before {
			return fmt.Errorf("the hits of mirror %d: got %d, want more than %d", n, after, before)
		}
		return nil
	}
}
