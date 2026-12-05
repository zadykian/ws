package ikeward

import (
	"context"
	"fmt"
	"strings"

	"github.com/zadykian/ws/internal/ikewardinstall"
)

// Show prints ikeward's VPN. It returns 0 on, 5 off, and 1 for any other status, which is failing:
// the VPN may be on with a check that fails.
func (s Switch) Show(ctx context.Context) (int, error) {
	out, err := s.M.RunRoot(ctx, ikewardinstall.Binary, "status")
	code, label := 1, "failing"
	switch status := exitOf(err); {
	case status == 0:
		code, label = 0, "on"
	case status == statusOff:
		code, label = statusOff, "off"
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
	_, err = fmt.Fprint(s.Out, b.String())
	return code, err
}
