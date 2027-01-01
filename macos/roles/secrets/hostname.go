package secrets

import (
	"fmt"

	"github.com/zadykian/ws/engine/core/kind"
)

// CheckHostname refuses a hostname that is not one DNS label, which titles the host's deploy key.
// Each server's name that values.IsName takes passes, as servers add gives it to the host.
func CheckHostname(h string) error {
	if !kind.IsDNSLabel(h) {
		return fmt.Errorf("the hostname %q is refused: run hostnamectl hostname NAME on that host, "+
			"NAME one label of up to 63 lowercase letters, digits and -, with no - at either end", h)
	}
	return nil
}
