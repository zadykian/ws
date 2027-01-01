package host

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// forkName is the name of a fork of main.
var forkName = regexp.MustCompile(`^main-[0-9]+$`)

// forkCreate holds the cases of create: main makes a labelled fork, and the host checks what the
// copy made.
func forkCreate(t *testing.T) {
	dropping(t, "c1")
	ctx := t.Context()
	e2e.Must(t, "a labelled fork of main runs true", booting(inMain("/usr/local/bin/fork", "--label", "c1", "--", "true")...))
	name, err := labelled(ctx, "c1")
	e2e.Fatal(t, err)
	id, err := text(ctx, "incus", "config", "get", name, "user.ws.uid")
	e2e.Fatal(t, err)
	e2e.Check(t, "the fork is main-N, main's, and holds the label", func(ctx context.Context) error {
		return ofMain(ctx, name)
	})
	e2e.Must(t, "the label again runs true", booting(inMain("/usr/local/bin/fork", "--label", "c1", "--", "true")...))
	e2e.Check(t, "the fork's device fork connects to its own directory as its id",
		devices(name, "fork", "connect", "unix:/run/ws/guests/"+name+"/fork.sock", "security.uid", id))
	e2e.Check(t, "the fork's device ssh-agent connects to main's directory as main's id", devices(name, "ssh-agent",
		"connect", "unix:/run/ws/guests/main/ssh-agent.sock", "security.uid", "900001"))
	e2e.Check(t, "the fork's directory admits its id alone",
		printing("710 0 "+id, "stat", "-c", "%a %u %g", "/run/ws/guests/"+name))
	e2e.Check(t, "the fork's root keeps main's quota and reserves none", func(ctx context.Context) error {
		return quotaOf(ctx, "ws/containers/"+name, "ws/containers/main")
	})
	e2e.Check(t, "the fork's Docker volume is main's size and reserves none", func(ctx context.Context) error {
		return quotaOf(ctx, "ws/custom/default_"+name+"-docker", "ws/custom/default_main-docker")
	})
	e2e.Check(t, "the fork takes the profile ws-fork alone",
		printing("ws-fork", "incus", "list", "^"+name+"$", "--format", "csv", "--columns", "P"))
	e2e.Check(t, "the fork's boot.autostart is unset", empty("incus", "config", "get", "--expanded", name, "boot.autostart"))
	e2e.Check(t, "the fork's hostname is its name", printing(name, "incus", "exec", name, "--", "hostname"))
	e2e.Check(t, "the fork's machine-id is not main's", func(ctx context.Context) error {
		fork, err := text(ctx, "incus", "exec", name, "--", "cat", "/etc/machine-id")
		if err != nil {
			return err
		}
		own, err := text(ctx, inMain("cat", "/etc/machine-id")...)
		if err != nil {
			return err
		}
		if fork == own {
			return fmt.Errorf("got the machine-id %q in the fork and in main, want two", fork)
		}
		return nil
	})
	e2e.Check(t, "a commit in the fork is signed by main's agent", ran("incus", "exec", name, "--", "bash", "-c",
		`cd "$(mktemp -d)" && git init -q && git commit -q -S --allow-empty -m signed && git cat-file commit HEAD | grep -q ^gpgsig`))
	e2e.Check(t, "the fork's Docker holds no image", empty("incus", "exec", name, "--", "docker", "image", "ls", "-q"))
	e2e.Check(t, "main's Docker holds one", func(ctx context.Context) error {
		r := e2e.Run(ctx, inMain("docker", "image", "ls", "-q")...)
		if r.Text() == "" {
			return fmt.Errorf("main's docker image ls -q printed no image, exit %d", r.Code)
		}
		return nil
	})
	// Last, as its container's image goes into the fork's Docker. The fork's own device otlp carries it.
	containerLog(t, name)
}

// ofMain holds where the fork is main-N, main's, and holds the label c1.
func ofMain(ctx context.Context, name string) error {
	if !forkName.MatchString(name) {
		return fmt.Errorf("got the fork %q, want main-N", name)
	}
	if err := prints(ctx, "main", "incus", "config", "get", name, "user.ws.parent"); err != nil {
		return err
	}
	return prints(ctx, "c1", "incus", "config", "get", name, "user.ws.label")
}

// quotaOf holds where the dataset keeps the quota of main's and reserves none.
func quotaOf(ctx context.Context, dataset, mains string) error {
	quota, err := text(ctx, "zfs", "get", "-Hp", "-o", "value", "refquota", mains)
	if err != nil {
		return err
	}
	got, err := text(ctx, "zfs", "get", "-Hp", "-o", "value", "refquota,refreservation", dataset)
	if err != nil {
		return err
	}
	if err := e2e.Equal(strings.ReplaceAll(got, "\n", " "), quota+" 0"); err != nil {
		return fmt.Errorf("%s's refquota and refreservation: %w", dataset, err)
	}
	return nil
}
