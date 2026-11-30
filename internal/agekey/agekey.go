// Package agekey holds the forms that both sides read of a host's secrets key: its recipient and the
// fingerprint that setup prints and the Mac compares.
package agekey

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
)

// SecretsKeyPub is the host's file of its secrets key's recipient, which anyone may read.
const SecretsKeyPub = "/var/lib/ws/secrets-key/secrets-key.pub" //nolint:gosec // a path, no credential

// Recipient is the form of an age X25519 recipient: age1 and 58 characters of bech32's set.
var Recipient = regexp.MustCompile(`^age1[02-9ac-hj-np-z]{58}$`)

// Fingerprint is SHA256: and the unpadded base64 of the recipient's text's SHA-256, as ssh-keygen
// shows a key's. A person compares two by eye where a recipient is too long to.
func Fingerprint(recipient string) string {
	sum := sha256.Sum256([]byte(recipient))
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}
