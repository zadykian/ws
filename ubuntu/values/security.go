package values

import (
	"fmt"
	"regexp"
)

// macKeyForm is a key's SHA-256 as ssh-keygen -l prints it: unpadded base64 of 32 bytes.
var macKeyForm = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// check refuses a fingerprint of another form than ssh-keygen -l prints. An empty one passes here,
// and the lockout guard fails it, so that the values' other keys still load.
func (s Security) check() error {
	if s.MacKeyFingerprint != "" && !macKeyForm.MatchString(s.MacKeyFingerprint) {
		return fmt.Errorf("WS_SECURITY_MAC_KEY_FINGERPRINT %q is no SHA-256 fingerprint: "+
			"set it to the Mac key's, as ssh-keygen -l prints it", s.MacKeyFingerprint)
	}
	return nil
}
