package agekey

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"

	"filippo.io/age"
)

func TestFingerprintIsTheSHA256OfTheRecipientsText(t *testing.T) {
	t.Parallel()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	r := id.Recipient().String()
	sum := sha256.Sum256([]byte(r))
	if got, want := Fingerprint(r), "SHA256:"+base64.RawStdEncoding.EncodeToString(sum[:]); got != want {
		t.Errorf("Fingerprint = %q, want %q", got, want)
	}
	if !Recipient.MatchString(r) {
		t.Errorf("%q is not of the form %s", r, Recipient)
	}
}

func TestRecipientRefusesAnotherForm(t *testing.T) {
	t.Parallel()
	for _, r := range []string{"", "age1", "AGE1" + string(make([]byte, 58)), "age1qqqb" + "qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq",
		"age1" + "qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq\n"} {
		if Recipient.MatchString(r) {
			t.Errorf("%q passes as a recipient", r)
		}
	}
}
