// Package tscli runs the command line of Tailscale's app on the Mac, as the user. The app's
// system extension does the work, so the command line needs no root.
package tscli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// CLI is the app's command line, which the cask installs.
const CLI = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"

// Running is the backend state of a node that is logged in and up.
const Running = "Running"

// answerWait bounds a run of the command line. A running node answers at once. An app that was
// never opened, or whose extension is not allowed, gives no answer and never exits.
const answerWait = 5 * time.Second

// run runs the command line. TAILSCALE_BE_CLI makes the binary the command line where no terminal
// is there, as it may open the app's window else. An error names the arguments, never the output,
// as debug prefs prints the node's keys.
func run(ctx context.Context, m effect.Machine, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	out, err := m.Run(ctx, "env", append([]string{"TAILSCALE_BE_CLI=1", CLI}, args...)...)
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("tailscale %s: no answer in %s", args[0], answerWait)
	}
	if err != nil {
		return nil, fmt.Errorf("tailscale %s: %w", args[0], err)
	}
	return out, nil
}

// State is what status --json says of the node.
type State struct {
	// Backend is the node's state: Running, Stopped, NeedsLogin, NoState and others.
	Backend string `json:"BackendState"`
	// Peer holds the other nodes of the tailnet by node key.
	Peer map[string]Peer `json:"Peer"`
}

// Peer is a node of the tailnet as status --json lists it, with the fields that ws reads.
type Peer struct {
	HostName     string   `json:"HostName"`
	TailscaleIPs []string `json:"TailscaleIPs"`
	Tags         []string `json:"Tags"`
	Online       bool     `json:"Online"`
	// CurAddr is the address of the direct path in use, empty where the packets go by a relay or
	// the peer has had none yet.
	CurAddr string `json:"CurAddr"`
}

// Status returns the node's state. It fails where the app is not running or its extension is not
// allowed, as the command line then exits with an error or gives no answer.
func Status(ctx context.Context, m effect.Machine) (State, error) {
	out, err := run(ctx, m, "status", "--json")
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(out, &s); err != nil {
		return State{}, fmt.Errorf("tailscale status --json prints no JSON: %w", err)
	}
	return s, nil
}

// Prefs are the node's settings that ws reads.
type Prefs struct {
	// RouteAll is --accept-routes, and CorpDNS is --accept-dns.
	RouteAll bool `json:"RouteAll"`
	CorpDNS  bool `json:"CorpDNS"`
}

// ReadPrefs returns the node's settings by debug prefs.
func ReadPrefs(ctx context.Context, m effect.Machine) (Prefs, error) {
	out, err := run(ctx, m, "debug", "prefs")
	if err != nil {
		return Prefs{}, err
	}
	var p Prefs
	if err := json.Unmarshal(out, &p); err != nil {
		return Prefs{}, fmt.Errorf("tailscale debug prefs prints no JSON: %w", err)
	}
	return p, nil
}

// Set runs tailscale set with args, which change the named settings alone.
func Set(ctx context.Context, m effect.Machine, args ...string) error {
	_, err := run(ctx, m, append([]string{"set"}, args...)...)
	return err
}
