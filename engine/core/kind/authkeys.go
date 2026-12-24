package kind

import (
	"slices"
	"strings"
)

// keyLine is a line of authorized_keys that is neither blank nor a comment: its key where the guard
// reads one, the type, the base64 and any comment. options is a key behind any option, and forced
// one behind a forced command.
type keyLine struct {
	key     string
	options bool
	forced  bool
}

// login reports whether the line lets a login in: it holds a key that no forced command takes over.
func (l keyLine) login() bool { return l.key != "" && !l.forced }

// readKeys returns each line of the file that is neither blank nor a comment.
func readKeys(keys []byte) []keyLine {
	var lines []keyLine
	for line := range strings.Lines(string(keys)) {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var l keyLine
		if opts, key, valid := keyOptions(line); valid {
			l.key, l.options, l.forced = key, len(opts) > 0, slices.ContainsFunc(opts, isCommand)
		}
		lines = append(lines, l)
	}
	return lines
}

// isCommand reports whether the option is command="...": the name is not case sensitive.
func isCommand(opt string) bool {
	name, _, _ := strings.Cut(opt, "=")
	return strings.EqualFold(name, "command")
}

// keyOptions reads a line of authorized_keys as sshd does: its options before the key type, and
// the rest of the line as key. It reports false for a line that holds no key after its options, or
// whose quote is not closed.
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
