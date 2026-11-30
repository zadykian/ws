package kind

import (
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"strings"
)

// keyLine is a line of authorized_keys that is neither blank nor a comment: its number, and its key
// where the guard reads one, the type, the base64 and any comment. forced is a key behind a forced
// command.
type keyLine struct {
	line   int
	key    string
	forced bool
}

// login reports whether the line lets a login in: it holds a key that no forced command takes over.
func (l keyLine) login() bool { return l.key != "" && !l.forced }

// readKeys returns each line of the file that is neither blank nor a comment.
func readKeys(keys []byte) []keyLine {
	var lines []keyLine
	n := 0
	for line := range strings.Lines(string(keys)) {
		n++
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		l := keyLine{line: n}
		if opts, key, valid := keyOptions(line); valid {
			l.key, l.forced = key, slices.ContainsFunc(opts, isCommand)
		}
		lines = append(lines, l)
	}
	return lines
}

// fingerprintOf is the SHA-256 of a key's data, as ssh-keygen -l prints it, or "" where its base64
// does not decode.
func fingerprintOf(key string) string {
	_, blob := keyFields(key)
	data, err := base64.StdEncoding.DecodeString(blob)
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
	if isKey(line) {
		return nil, line, true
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
			rest := strings.TrimLeft(line[i:], " \t")
			return append(opts, cur.String()), rest, isKey(rest)
		case !quoted && c == ',':
			opts, cur = append(opts, cur.String()), strings.Builder{}
		default:
			cur.WriteByte(c)
		}
	}
	return nil, "", false
}

// keyTypes are the names that OpenSSH 10.2's reader takes as a line's key type, as ssh -Q key-sig
// lists them. A signature algorithm's name counts, as rsa-sha2-512: sshd reads the key after it.
// The reader takes no short name, as RSA, and no other case.
var keyTypes = []string{
	"ssh-ed25519", "ssh-ed25519-cert-v01@openssh.com",
	"sk-ssh-ed25519@openssh.com", "sk-ssh-ed25519-cert-v01@openssh.com",
	"ecdsa-sha2-nistp256", "ecdsa-sha2-nistp256-cert-v01@openssh.com",
	"ecdsa-sha2-nistp384", "ecdsa-sha2-nistp384-cert-v01@openssh.com",
	"ecdsa-sha2-nistp521", "ecdsa-sha2-nistp521-cert-v01@openssh.com",
	"sk-ecdsa-sha2-nistp256@openssh.com", "sk-ecdsa-sha2-nistp256-cert-v01@openssh.com",
	"webauthn-sk-ecdsa-sha2-nistp256@openssh.com",
	"ssh-rsa", "ssh-rsa-cert-v01@openssh.com",
	"rsa-sha2-256", "rsa-sha2-256-cert-v01@openssh.com",
	"rsa-sha2-512", "rsa-sha2-512-cert-v01@openssh.com",
}

// isKey reports whether the text starts with a name of keyTypes, followed by the key itself.
func isKey(text string) bool {
	typ, blob := keyFields(text)
	return blob != "" && slices.Contains(keyTypes, typ)
}

// keyFields splits a key at spaces and tabs, as sshd does: its type, then its base64.
func keyFields(key string) (typ, blob string) {
	i := strings.IndexAny(key, " \t")
	if i < 0 {
		return key, ""
	}
	blob = strings.TrimLeft(key[i:], " \t")
	if j := strings.IndexAny(blob, " \t"); j >= 0 {
		blob = blob[:j]
	}
	return key[:i], blob
}
