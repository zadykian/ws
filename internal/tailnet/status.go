package tailnet

import (
	"encoding/json"
	"errors"
	"time"
)

// Running is the backend state of a node that is logged in and up.
const Running = "Running"

// Status is the part of `tailscale status --json` that ws reads.
type Status struct {
	// BackendState is the node's state: Running, Stopped, NeedsLogin, NoState and others.
	BackendState string
	Self         struct {
		Tags []string
		// PrimaryRoutes are the routes that the tailnet serves by this node: those the admin
		// approved. A route that the node advertises and the admin has not approved is missing.
		PrimaryRoutes []string
		// ExitNodeOption is whether the tailnet serves the node as an exit node: it offers one, and
		// the admin approved it.
		ExitNodeOption bool
	}
	// Peer holds the other nodes of the tailnet by node key.
	Peer map[string]Peer
}

// Peer is a node of the tailnet as status --json lists it.
type Peer struct {
	HostName     string
	TailscaleIPs []string
	Tags         []string
	Online       bool
	// CurAddr is the address of the direct path in use, empty where the packets go by a relay or
	// the peer has had none yet.
	CurAddr string
	// LastSeen is when the control server last saw the node. Tailscale lists it for an offline node
	// alone, so it reads as the zero time where none comes.
	LastSeen time.Time
}

// ParseStatus reads the output of status --json. A client that is logged out may exit non-zero and
// say its state in JSON all the same, so the JSON counts and runErr does not. Without JSON it fails
// with runErr alone, where the run failed, and with no byte of the output.
func ParseStatus(out []byte, runErr error) (Status, error) {
	var s Status
	if err := json.Unmarshal(out, &s); err != nil {
		if runErr != nil {
			return Status{}, runErr
		}
		return Status{}, errors.New("tailscale status --json gave no JSON")
	}
	return s, nil
}

// Prefs is the part of `tailscale debug prefs` that ws reads. The output holds the node's keys
// too, and nothing here prints it. ParsePrefs requires CorpDNS and RouteAll alone: the other
// settings are the host's, and a pointer finds one that the output lacks.
type Prefs struct {
	// CorpDNS is --accept-dns and RouteAll is --accept-routes.
	CorpDNS       bool
	RouteAll      bool
	NetfilterMode *int
	NoSNAT        *bool
	// AdvertiseRoutes are the prefixes that the node offers the tailnet, null where it offers none.
	AdvertiseRoutes []string
	AdvertiseTags   []string
	AutoUpdate      struct{ Apply json.RawMessage }
}

// ParsePrefs reads the output of debug prefs. A pref that is missing is no setting that holds, so
// it fails, as a client that omits one would plan a set at every run.
func ParsePrefs(out []byte) (Prefs, error) {
	// The two outer fields shadow the embedded ones of the same name, so that a missing one is nil.
	var w struct {
		Prefs
		CorpDNS, RouteAll *bool
	}
	if err := json.Unmarshal(out, &w); err != nil {
		return Prefs{}, errors.New("tailscale debug prefs gave no JSON")
	}
	if w.CorpDNS == nil || w.RouteAll == nil {
		return Prefs{}, errors.New("tailscale debug prefs lacks CorpDNS or RouteAll")
	}
	p := w.Prefs
	p.CorpDNS, p.RouteAll = *w.CorpDNS, *w.RouteAll
	return p, nil
}
