package kind

import (
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"strings"
)

// loginKey is a line of authorized_keys that lets a login in: its number and its key, the type, the
// base64 and any comment.
type loginKey struct {
	line int
	key  string
}

// loginKeys returns each line of the file that lets a login in, and how many keys it holds that a
// forced command takes over.
func loginKeys(keys []byte) (logins []loginKey, forced int) {
	n := 0
	for line := range strings.Lines(string(keys)) {
		n++
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		switch opts, key, valid := keyOptions(line); {
		case !valid:
		case slices.ContainsFunc(opts, isCommand):
			forced++
		default:
			logins = append(logins, loginKey{n, key})
		}
	}
	return logins, forced
}

// fingerprintOf is the SHA-256 of a key's data, as ssh-keygen -l prints it, or "" where its base64
// does not decode.
func fingerprintOf(key string) string {
	data, err := base64.StdEncoding.DecodeString(strings.Fields(key)[1])
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// isCommand reports whether the option is command="...": the name is not case sensitive.
func isCommand(opt string) bool {
	name, _, _ := strings.Cut(opt, "=")
	return strings.EqualFold(name, "command")
}

// keyOptions reads a line of authorized_keys as sshd does. The options come before the key type and
// are split by commas. A value may be quoted, with a quote escaped by a backslash inside it. A line
// that starts with a key type has none. key is the rest of the line. It reports false for a line
// that holds no key after its options, or whose quote is not closed.
func keyOptions(line string) (opts []string, key string, valid bool) {
	if isKeyType(line) {
		return nil, line, hasBlob(line)
	}
	var cur strings.Builder
	quoted := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quoted && c == '\\' && i+1 < len(line) && line[i+1] == '"':
			cur.WriteString(`\"`)
			i++
		case c == '"':
			quoted = !quoted
			cur.WriteByte(c)
		case !quoted && (c == ' ' || c == '\t'):
			rest := strings.TrimSpace(line[i:])
			return append(opts, cur.String()), rest, isKeyType(rest) && hasBlob(rest)
		case !quoted && c == ',':
			opts, cur = append(opts, cur.String()), strings.Builder{}
		default:
			cur.WriteByte(c)
		}
	}
	return nil, "", false
}

// isKeyType reports whether the text starts with a key type, such as ssh-ed25519, ecdsa-sha2-nistp256
// or sk-ssh-ed25519@openssh.com.
func isKeyType(text string) bool {
	return strings.HasPrefix(text, "ssh-") || strings.HasPrefix(text, "ecdsa-") || strings.HasPrefix(text, "sk-")
}

// hasBlob reports whether a key type is followed by the key itself.
func hasBlob(line string) bool { return len(strings.Fields(line)) >= 2 }
