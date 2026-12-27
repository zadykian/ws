package check

import (
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"
)

// minRSABits is the shortest RSA key that OpenSSH reads (SSH_RSA_MINIMUM_MODULUS_SIZE).
const minRSABits = 1024

var base64Key = regexp.MustCompile(`^[A-Za-z0-9+/]+=*$`)

// keyTypes are the types of ws's OpenSSH 10.2 (ssh -Q key there).
var keyTypes = map[string]bool{
	"ssh-ed25519": true, "ssh-rsa": true, "sk-ssh-ed25519@openssh.com": true,
	"sk-ecdsa-sha2-nistp256@openssh.com": true,
	"ecdsa-sha2-nistp256":                true, "ecdsa-sha2-nistp384": true, "ecdsa-sha2-nistp521": true,
}

// PublicKey is the type and base64 of the one key that a .pub holds.
type PublicKey struct{ Type, Base64 string }

// String is the key as allowed_signers and GitHub take it: the type, a space and the base64.
func (k PublicKey) String() string { return k.Type + " " + k.Base64 }

// Fingerprint is the key's SHA-256 as ssh-keygen -l and sshd's log print it, or "" where the base64
// does not decode.
func (k PublicKey) Fingerprint() string {
	data, err := base64.StdEncoding.DecodeString(k.Base64)
	if err != nil || len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// ErrCertificate and ErrNotAKey end a sentence that names the file. They are why ParsePub refuses a
// text. LoginKey alone gives ErrKeyData, for a key that was cut short or mistyped, and ErrShortRSA.
var (
	ErrCertificate = errors.New("is a certificate")
	ErrNotAKey     = errors.New("holds no public key alone, as ssh-keygen -y prints one")
	ErrKeyData     = errors.New("holds a key whose data does not read as its type")
	ErrShortRSA    = errors.New("holds an RSA key under 1024 bits, which sshd refuses")
)

// TypeError is a key of a type that ws's OpenSSH lacks, as an ML-DSA key. Its name
// starts with ssh-, ecdsa-sha2- or sk-.
type TypeError struct{ Type string }

func (e TypeError) Error() string {
	return "holds a key of type " + e.Type + ", which ws's OpenSSH lacks"
}

// ParsePub returns the key of a .pub's text: one line that is not blank, in a key type that ws's
// OpenSSH takes, with base64 data. A private key, a text of two keys, a certificate or a type that
// ws lacks fails, with ErrNotAKey, ErrCertificate or a TypeError.
func ParsePub(text string) (PublicKey, error) {
	var fields []string
	lines := 0
	for _, line := range strings.Split(text, "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			fields = f
			lines++
		}
	}
	if lines != 1 || len(fields) < 2 || !base64Key.MatchString(fields[1]) {
		return PublicKey{}, ErrNotAKey
	}
	switch typ := fields[0]; {
	case keyTypes[typ]:
		return PublicKey{typ, fields[1]}, nil
	case strings.HasSuffix(typ, "-cert-v01@openssh.com"):
		return PublicKey{}, ErrCertificate
	case strings.HasPrefix(typ, "ssh-") || strings.HasPrefix(typ, "ecdsa-sha2-") || strings.HasPrefix(typ, "sk-"):
		return PublicKey{}, TypeError{typ}
	}
	return PublicKey{}, ErrNotAKey
}

// LoginKey returns the key of a line that authorized_keys may take: TYPE BASE64 and any comment,
// with one space between, no option and no control character. It reads the key's data too, as sshd
// passes over a line whose data is cut short or whose RSA key is too short. So sshd lets each key that passes log in.
func LoginKey(line string) (PublicKey, error) {
	key, err := ParsePub(line)
	if err != nil {
		return PublicKey{}, err
	}
	if !strings.HasPrefix(line+" ", key.String()+" ") || strings.ContainsFunc(line, unicode.IsControl) {
		return PublicKey{}, ErrNotAKey
	}
	data, err := base64.StdEncoding.DecodeString(key.Base64)
	if err != nil {
		return PublicKey{}, ErrKeyData
	}
	pub, err := ssh.ParsePublicKey(data)
	if err != nil || pub.Type() != key.Type {
		return PublicKey{}, ErrKeyData
	}
	if c, ok := pub.(ssh.CryptoPublicKey); ok {
		if r, ok := c.CryptoPublicKey().(*rsa.PublicKey); ok && r.N.BitLen() < minRSABits {
			return PublicKey{}, ErrShortRSA
		}
	}
	return key, nil
}
