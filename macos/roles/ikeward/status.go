package ikeward

import (
	"context"
	"fmt"
	"strings"

	"github.com/zadykian/ws/internal/ikewardinstall"
)

// Show prints ikeward's VPN and the guard's reading for name, the server of the keys. nameErr says
// why none is known. It returns 0 on, 5 off, and 1 for any other status, which is failing: the VPN
// may be on with a check that fails. It returns 1 too where it warns of a server that answers while
// ikeward is not off.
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
	warns, err := s.guardLines(ctx, &b, name, nameErr, code != statusOff, vpn)
	if err != nil {
		return 1, err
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
