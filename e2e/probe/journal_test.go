package probe

import "testing"

func TestTheLastForwardToSyslogWins(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, config, want string
	}{
		{"one", "[Journal]\nForwardToSyslog=no\n", "ForwardToSyslog=no"},
		{"a drop-in after the main file", "[Journal]\n#ForwardToSyslog=yes\nForwardToSyslog=yes\n" +
			"# /etc/systemd/journald.conf.d/ws.conf\n[Journal]\n  ForwardToSyslog=no\n", "  ForwardToSyslog=no"},
		{"a comment alone", "[Journal]\n#ForwardToSyslog=no\n", ""},
	} {
		if got := lastLine(c.config, forward); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
