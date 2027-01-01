package guest

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/e2e/probe"
	"github.com/zadykian/ws/internal/e2e"
)

// tree is the checkout that the host pushed into main, whose files the probes compare with.
const tree = "/opt/ws"

// fresh checks ws's Fresh, which takes the host's wrapper and config template
// (ubuntu/roles/fresh/README.md).
func fresh(t *testing.T) {
	t.Helper()
	e2e.Script(t, "Fresh loads its config, and a login shell names it the editor", func(t *testing.T) {
		// Fresh loads a malformed config with its defaults and exits 0, so this reads what it loaded.
		e2e.Check(t, "Fresh loads the config that ws wrote", func(ctx context.Context) error {
			r := e2e.Cmd{Args: []string{"fresh", "--cmd", "config", "show"}}.Run(ctx)
			if err := r.Exits(0); err != nil {
				return err
			}
			return probe.FreshConfig("/root/.config/fresh/config.json", r.Stdout)
		})
		// A login zsh reads /etc/profile.d/ws-editor.sh by ~/.zprofile, which names ws's Fresh the editor.
		e2e.Check(t, "a login shell's editor is ws's Fresh", printing("fresh fresh /usr/local/bin/fresh",
			"env", "-u", "EDITOR", "-u", "VISUAL", "zsh", "-lc", `echo "$EDITOR $VISUAL $(command -v fresh)"`))
	})
}

// claude checks claude's settings as the bootstrap left them (ubuntu/roles/claude/README.md#user-settings).
// Then the toolkit's marketplace and plugins, on for root (internal/claudecfg/README.md#the-toolkit),
// whose unit's check the host's plan to 0 ran before.
func claude(t *testing.T) {
	t.Helper()
	e2e.Check(t, "claude's settings hold the developer set, the choices, the days and the caps",
		func(ctx context.Context) error {
			cores, err := text(ctx, "nproc")
			if err != nil {
				return err
			}
			return probe.ClaudeSettings(tree, "/root", "developer", cores)
		})
	e2e.Check(t, "claude lists the toolkit and its plugins on at user scope", func(ctx context.Context) error {
		return probe.Toolkit(ctx, "/root/.local/bin/claude", "/root", tree)
	})
}

// containersOTLP checks that main's Docker containers send OTLP/gRPC to the bridge's address. A
// socket there leads to the host's collector (ubuntu/roles/otelcol/README.md#dockers-containers).
// The host's cases read in SigNoz what main sent, as SigNoz runs on the host.
func containersOTLP(t *testing.T) {
	t.Helper()
	e2e.Script(t, "a container's OTLP reaches the collector on the bridge address", func(t *testing.T) {
		bridge, err := probe.Bridge(t.Context())
		e2e.Fatal(t, err)
		e2e.Check(t, "a container's OTLP/gRPC export reaches the collector", func(ctx context.Context) error {
			return probe.OTLPTaken(ctx, alpine, bridge)
		})
		e2e.Check(t, "the bridge address has no OTLP/HTTP port", func(ctx context.Context) error {
			return probe.OTLPHTTPShut(ctx, alpine, bridge)
		})
	})
	e2e.Check(t, "9 nothing in this guest listens on SigNoz's port 14317", noIntake)
}

// noIntake holds where no socket of main's listens on the port of SigNoz's intake, which the host's
// collector alone sends to.
func noIntake(ctx context.Context) error {
	listed, err := text(ctx, "ss", "-Hltn")
	if err != nil {
		return err
	}
	for line := range strings.Lines(listed) {
		if fields := strings.Fields(line); len(fields) > 3 && strings.HasSuffix(fields[3], ":14317") {
			return fmt.Errorf("%s listens", fields[3])
		}
	}
	return nil
}
