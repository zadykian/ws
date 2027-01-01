package secrets

import (
	"fmt"
	"regexp"
	"slices"
)

// hostnameForm is one DNS label, which serves unchanged as a deploy key's title.
var hostnameForm = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// CheckHostname refuses a hostname that is not a DNS label, or that a recipient's label or fnox
// itself takes. The host's secrets task refuses the same, so each refusal here comes before its.
func CheckHostname(h string) error {
	if !hostnameForm.MatchString(h) || slices.Contains([]string{NanoLabel, BackupLabel, FleetLabel, "local", "default"}, h) {
		return fmt.Errorf("the hostname %q is refused: set a hostname of one label at ws, "+
			"lowercase letters, digits and -, other than %s, %s, %s, local and default", h, NanoLabel, BackupLabel, FleetLabel)
	}
	return nil
}
