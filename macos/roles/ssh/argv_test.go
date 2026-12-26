package ssh

import (
	"strings"
	"testing"
)

// Each line is an ssh as ps prints it: a word of its own for each part of an argument with spaces.
func TestSessionOfReadsWhatAnSSHDoesWithTheSocket(t *testing.T) {
	t.Parallel()
	first, rides, none := session{rides: true, shares: true}, session{rides: true}, session{}
	for _, c := range []struct {
		args string
		want session
	}{
		{"srv", first},
		{"root@db.srv ls -la", first},
		{"-tt srv", first},
		{"-l root -W [main.srv]:22 host.srv", first},
		{"-NL 3301:127.0.0.1:3301 host.srv", first},
		{"-o SendEnv=GIT_PROTOCOL srv git-upload-pack 'x'", first},
		{"-o BatchMode=yes -o HostName=203.0.113.7 -o Port=22 host.srv", first},
		{"-o HostName=box.example.com host.srv", first},
		{"-oControlMaster=auto srv", first},
		{"srv echo -G -o ControlPath=none", first},

		// scp and sftp ride a connection, and make none.
		{"-x -oPermitLocalCommand=no -oControlMaster=no -oForwardAgent=no -s -- srv sftp", rides},
		{"-oForwardX11 no -oControlMaster no -s -- srv sftp", rides},
		{"-o ControlMaster = no srv", rides},
		{"srv -o ControlMaster=no", rides},

		{"-G srv", none},
		{"-T -G -F /tmp/x/new host.srv", none},
		{"-O check srv", none},
		{"-Oexit srv", none},
		{"-qO exit srv", none},
		{"srv -O exit", none},
		{"-o ControlPath=none srv", none},
		{"-o controlpath /tmp/s srv", none},
		{"-S none srv", none},
		{"-M srv", none},
		{"-oControlMaster=yes srv", none},
		// ssh changes these after its config, and so the name of the socket.
		{"DB.srv", none},
		{"root@DB.srv", none},
		{"-o HostName=Box.example.com host.srv", none},
		{"-o HostName=010.0.0.1 host.srv", none},
		{"-o HostName=2001:DB8::1 host.srv", none},
	} {
		if got := sessionOf(strings.Fields(c.args)); got != c.want {
			t.Errorf("sessionOf(%q) = %+v, want %+v", c.args, got, c.want)
		}
	}
}
