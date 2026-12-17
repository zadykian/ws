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

// forkMark holds the cases of the mark and claude's rules that a create leaves, and of Rex's units
// that the mark keeps off. A fork runs no Rex server, as main's keeps running.
func forkMark(t *testing.T) {
	dropping(t, "m1")
	ctx := t.Context()
	user := []string{"systemctl", "--user", "-M", "root@"}
	e2e.Must(t, "main makes its fork m1", booting(inMain("/usr/local/bin/fork", "--label", "m1", "--", "true")...))
	m1, err := labelled(ctx, "m1")
	halt(t, err)
	e2e.Must(t, "main lists m1", named(m1, "main lists no fork of the label m1"))
	e2e.Must(t, "m1 runs", booting(inMain(ws, "ubuntu", "guest", "fork", "start", m1)...))
	e2e.Must(t, "m1 makes a fork m2", booting(inMain(ws, "ubuntu", "guest", "fork", "exec", m1, "--",
		"/usr/local/bin/fork", "--label", "m2", "--", "true")...))
	m2, err := childOf(ctx, m1)
	halt(t, err)
	e2e.Must(t, "main lists m2 below m1", named(m2, "main lists no fork below "+m1))
	e2e.Must(t, "m2 runs", booting(inMain(ws, "ubuntu", "guest", "fork", "start", m2)...))

	e2e.Check(t, "m1 holds the mark with its own name", marked(m1))
	e2e.Check(t, "m2 holds the mark with its own name, not m1's", marked(m2))
	e2e.Check(t, "main holds no mark", exits(1, inAt("main", "test", "-e", "/etc/ws/fork")...))
	e2e.Check(t, "m1 holds claude's rules of a fork", ruled(m1))
	e2e.Check(t, "m2 holds claude's rules of a fork", ruled(m2))
	e2e.Check(t, "main holds no rules of a fork", exits(1, inAt("main", "test", "-e", "/root/.claude/rules/ws-fork.md")...))

	e2e.Check(t, "root's manager in m1 starts within 2 minutes", func(ctx context.Context) error {
		return e2e.Poll(ctx, 2*time.Minute, 2*time.Second, func(ctx context.Context) error {
			state := e2e.Run(ctx, inAt(m1, append(user, "is-system-running")...)...).Text()
			if state != "running" && state != "degraded" {
				return fmt.Errorf("got root's manager %q, want running or degraded", state)
			}
			return nil
		})
	})
	e2e.Check(t, "root's rex.socket in m1 is skipped by its condition", skipped(m1, "rex.socket"))
	e2e.Check(t, "root's rex.socket in m1 stays enabled", shows("enabled", inAt(m1, append(user, "is-enabled", "rex.socket")...)...))
	e2e.Must(t, "starting root's rex.service in m1 exits 0", ran(inAt(m1, append(user, "start", "rex.service")...)...))
	e2e.Check(t, "root's rex.service in m1 is skipped by its condition", skipped(m1, "rex.service"))
	e2e.Check(t, "m1 holds no Rex server, and its status exits 1", exits(1, inAt(m1, "rex", "server", "status")...))
	var ls e2e.Result
	e2e.Check(t, "REX_AUTOSTART=0 makes rex ls in m1 exit 4", func(ctx context.Context) error {
		ls = e2e.Run(ctx, inAt(m1, "env", "REX_AUTOSTART=0", "rex", "ls")...)
		return ls.Exits(4)
	})
	e2e.Check(t, "its error names the variable", func(context.Context) error {
		if !strings.Contains(ls.Stderr, "REX_AUTOSTART") {
			return fmt.Errorf("got rex ls's stderr %q, want one that names REX_AUTOSTART", ls.Stderr)
		}
		return nil
	})
	e2e.Check(t, "m1 still holds no server", exits(1, inAt(m1, "rex", "server", "status")...))
	e2e.Check(t, "m1 holds no server socket", exits(1, inAt(m1, "test", "-S", "/run/user/0/rex/server.sock")...))

	e2e.Check(t, "main holds both drop-ins", dropIns)
	e2e.Must(t, "a second rex server install in main exits 0", ran(inAt("main", "env", "XDG_RUNTIME_DIR=/run/user/0", "rex", "server", "install")...))
	e2e.Check(t, "main still holds both drop-ins", dropIns)
	e2e.Check(t, "main's rex.socket is active", shows("active", inAt("main", append(user, "is-active", "rex.socket")...)...))
	e2e.Check(t, "REX_AUTOSTART=0 makes rex ls in main exit 0, the unit's server being there",
		exits(0, inAt("main", "env", "REX_AUTOSTART=0", "rex", "ls")...))
	e2e.Check(t, "main's rex.service is active", shows("active", inAt("main", append(user, "is-active", "rex.service")...)...))
	e2e.Check(t, "the host's plan exits 0", hostPlan)
}

// named is a case that holds where a fork's name, which a lookup gave, is set.
func named(name, none string) func(context.Context) error {
	return func(context.Context) error {
		if name == "" {
			return errors.New(none)
		}
		return nil
	}
}

// exits is a case whose command exits code.
func exits(code int, args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return e2e.Run(ctx, args...).Exits(code) }
}

// shows is a case whose command prints want, whatever its exit code.
func shows(want string, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := e2e.Equal(e2e.Run(ctx, args...).Text(), want); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
		}
		return nil
	}
}

// marked is a case that holds where the instance holds /etc/ws/fork with its own name, 0444, root's.
func marked(at string) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := prints(ctx, at, inAt(at, "cat", "/etc/ws/fork")...); err != nil {
			return err
		}
		return prints(ctx, "444 root root", inAt(at, "stat", "-c", "%a %U %G", "/etc/ws/fork")...)
	}
}

// ruled is a case that holds where the instance holds claude's rules of a fork, ws's file, 0444,
// root's.
func ruled(at string) func(context.Context) error {
	const rules = "/root/.claude/rules/ws-fork.md"
	return func(ctx context.Context) error {
		first, err := text(ctx, inAt(at, "head", "-n", "1", rules)...)
		if err != nil {
			return err
		}
		if !strings.Contains(first, "Written by github.com/zadykian/ws") {
			return fmt.Errorf("got the first line %q of %s, want ws's", first, rules)
		}
		return prints(ctx, "444 root root", inAt(at, "stat", "-c", "%a %U %G", rules)...)
	}
}

// skipped is a case that holds where root's systemd in the instance skips the unit: the unit stays
// inactive by its condition, and ws's drop-in is read. A condition never checked says no too, with
// a zero timestamp, so the timestamp shows that systemd checked it.
func skipped(at, unit string) func(context.Context) error {
	show := func(ctx context.Context, property string) string {
		return e2e.Run(ctx, inAt(at, "systemctl", "--user", "-M", "root@", "show", "--value", "--property="+property, unit)...).Text()
	}
	return func(ctx context.Context) error {
		if err := shows("inactive", inAt(at, "systemctl", "--user", "-M", "root@", "is-active", unit)...)(ctx); err != nil {
			return err
		}
		if err := e2e.Equal(show(ctx, "ConditionResult"), "no"); err != nil {
			return fmt.Errorf("%s's ConditionResult: %w", unit, err)
		}
		if checked := show(ctx, "ConditionTimestampMonotonic"); checked == "" || checked[0] < '1' || checked[0] > '9' {
			return fmt.Errorf("got %s's ConditionTimestampMonotonic %q, want one past zero", unit, checked)
		}
		if paths := show(ctx, "DropInPaths"); !strings.Contains(paths, "ws-fork.conf") {
			return fmt.Errorf("got %s's DropInPaths %q, want ws-fork.conf among them", unit, paths)
		}
		return nil
	}
}

// dropIns holds where main holds the drop-ins of both of root's Rex units.
func dropIns(ctx context.Context) error {
	for _, unit := range []string{"rex.socket", "rex.service"} {
		if err := e2e.Run(ctx, inAt("main", "test", "-e", "/root/.config/systemd/user/"+unit+".d/ws-fork.conf")...).Exits(0); err != nil {
			return err
		}
	}
	return nil
}
