package tailnet_test

import (
	"testing"

	"github.com/zadykian/ws/internal/tailnet"
)

func TestRangeHoldsTheTailnetsAddresses(t *testing.T) {
	t.Parallel()
	if got := tailnet.Range.String(); got != "100.64.0.0/10" {
		t.Errorf("Range = %s", got)
	}
}
