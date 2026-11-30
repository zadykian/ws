package ikeward

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/tunnel"
	"github.com/zadykian/ws/macos/roles/tunnel/plan"
)

// Show prints ikeward's VPN, the networks that each loaded tunnel daemon yields, and the guard's
// reading for name, the server of the keys. nameErr says why none is known. It returns 0 on, 5 off,
// and 1 for any other status, which is failing: the VPN may be on with a check that fails. It
// returns 1 too where it warns of a server that answers while ikeward is not off, or where the
// yield and ikeward disagree.
func (s Switch) Show(ctx context.Context, name string, nameErr error) (int, error) {
	out, err := s.M.RunRoot(ctx, ikewardinstall.Binary, "status")
	code, vpn, label := 1, "failing", "failing"
	switch status := exitOf(err); {
	case status == 0:
		code, vpn, label = 0, "on", "on"
	case status == statusOff:
		code, vpn, label = statusOff, "off", "off"
	case status > 0:
		label = fmt.Sprintf("failing, as its status exits %d", status)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "ikeward: %s\n", label)
	if text := strings.TrimSpace(string(out)); text != "" {
		fmt.Fprintln(&b, text)
	}
	if code == 1 {
		mend, merr := s.mend()
		if merr != nil {
			return 1, merr
		}
		fmt.Fprintf(&b, "ikeward status: %v: %s\n", err, mend)
	}
	yields, err := s.yields(ctx)
	if err != nil {
		return 1, err
	}
	b.WriteString(yieldLines(yields))
	warns, err := s.guardLines(ctx, &b, name, nameErr, code != statusOff, vpn)
	if err != nil {
		return 1, err
	}
	if code == 0 {
		for _, idle := range yields.idle {
			warns = append(warns, "ikeward is on, and the tunnel daemon of "+idle+" has taken no yield: "+
				"the routes and ikeward's floors compete: run ws macos ikeward off, then on")
		}
	} else {
		for _, y := range yields.nets {
			warns = append(warns, "ikeward is "+vpn+", and the tunnel daemon of "+y.name+" yields "+y.nets+
				" still: "+yieldAdvice(code))
		}
	}
	for _, w := range warns {
		fmt.Fprintf(&b, "warning: %s\n", w)
	}
	if len(warns) > 0 {
		code = 1
	}
	_, err = fmt.Fprint(s.Out, b.String())
	return code, err
}

// yieldAdvice is what to run where a daemon yields while ikeward is not on. A failing ikeward may
// name its off and route delete for a reject at a floor. That reject is the daemon's, and either
// would send its network in clear. Off names no reject, so it needs no such advice.
func yieldAdvice(code int) string {
	if code == statusOff {
		return "run ws macos ikeward off"
	}
	return "the reject routes there are the daemons', which ws macos ikeward off alone removes: " +
		"not ikeward's own off, and not route delete"
}

// guardLines writes the guard's reading to b. While ikeward is not off, held, it returns the warning
// of a reading that shows a path: the server answers, and takes turns with ikeward on one address.
// The VPN's own words are vpn.
func (s Switch) guardLines(ctx context.Context, b *strings.Builder, name string, nameErr error,
	held bool, vpn string) ([]string, error) {
	if nameErr != nil {
		fmt.Fprintf(b, "guard: not read: %v\n", nameErr)
		return nil, nil
	}
	r, err := Guard(ctx, s.M, name)
	if err != nil {
		return nil, err
	}
	verdict := "passes"
	if !r.Passes {
		verdict = "refuses"
	}
	fmt.Fprintf(b, "guard: %s %s: %s\n", name, verdict, r.Why)
	if held && r.Tier != "" {
		return []string{fmt.Sprintf("%s answers by its %s path while ikeward is %s: it holds the profile's "+
			"certificate, so the two take turns on one address and the Mac's VPN goes silent: run ws macos "+
			"ikeward off", name, r.Tier, vpn)}, nil
	}
	return nil, nil
}

// yielded is a loaded daemon's name with the rejects its state names as yielded.
type yielded struct {
	name string
	nets string
}

// yieldState is what the loaded daemons' states show: who holds rejects at the yield, and who
// has a state that took no yield. A daemon with no state is in its first round, and shows neither.
// A daemon with no network under the yield takes it and holds none.
type yieldState struct {
	loaded []string
	nets   []yielded
	idle   []string
}

// yields reads the state of each loaded tunnel daemon. A missing state is a daemon in its first round.
func (s Switch) yields(ctx context.Context) (yieldState, error) {
	var ys yieldState
	names, err := tunnel.Installed(s.M)
	if err != nil {
		return ys, err
	}
	for _, name := range names {
		d := tunnel.For(name)
		if !tunnel.Loaded(ctx, s.M, d.Label) {
			continue
		}
		ys.loaded = append(ys.loaded, name)
		text, err := s.M.ReadFile(d.State)
		first := errors.Is(err, fs.ErrNotExist)
		if err != nil && !first {
			return ys, fmt.Errorf("cannot read the state of %s's tunnel daemon: %w", name, err)
		}
		st, err := plan.ParseState(string(text))
		if err != nil {
			return ys, fmt.Errorf("%s: %w", d.State, err)
		}
		if len(st.Yielded) > 0 {
			ys.nets = append(ys.nets, yielded{name, plan.JoinNets(st.Yielded)})
		}
		if !first && len(st.Yield) == 0 {
			ys.idle = append(ys.idle, name)
		}
	}
	return ys, nil
}

// yieldLines is the report's lines of the yield, a line to each daemon that yields.
func yieldLines(ys yieldState) string {
	switch {
	case len(ys.loaded) == 0:
		return "yield: no tunnel daemon is loaded\n"
	case len(ys.nets) == 0:
		return "yield: none\n"
	}
	var b strings.Builder
	for _, y := range ys.nets {
		fmt.Fprintf(&b, "yield: %s %s\n", y.name, y.nets)
	}
	return b.String()
}
