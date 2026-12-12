package secrets_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// The Mac names the server lab, whose host key hostKey its known_hosts holds where known is set.
// Each profile of profiles holds its own label's key, and the server answers ssh with its hostname,
// server. fnox.toml holds no host's label, so a label there names nothing.
func TestHostname(t *testing.T) {
	for name, tt := range map[string]struct {
		profiles             [][2]string
		shared, server, want string
		known, asks          bool
	}{
		"a name that differs":    {profiles: [][2]string{{"ws-a", hostKey}}, server: "ws-b", want: "ws-a", known: true},
		"no label of the key":    {profiles: [][2]string{{"ws-a", otherHost}}, server: "ws-c", want: "ws-c", known: true, asks: true},
		"two labels of the key":  {profiles: [][2]string{{"ws-a", hostKey}, {"ws-b", hostKey}}, server: "ws-c", want: "ws-c", known: true, asks: true},
		"no entry for lab":       {profiles: [][2]string{{"ws-a", hostKey}}, server: "ws-c", want: "ws-c", asks: true},
		"a label of no profile":  {profiles: [][2]string{{"nano", hostKey}}, server: "ws-a", known: true},
		"a label of fnox.toml":   {shared: `ws-a = "` + hostKey + `"` + "\n", server: "ws-c", want: "ws-c", known: true, asks: true},
		"a server of no profile": {server: "Lab Server", known: true, asks: true},
		"a server that fails":    {known: true, asks: true},
		"no fnox.toml":           {shared: "-", server: "ws-a", known: true},
	} {
		m := cloneable()
		m.Dirs[cloneDir] = 0o755
		m.Files[knownHosts] = []byte("host.lab " + hostKey + "\n")
		m.Results[findLine] = effecttest.Result{Out: []byte("host.lab " + hostKey + "\n"), Err: exitOne()}
		if tt.known {
			m.Results[findLine] = effecttest.Result{Out: []byte("host.lab " + hostKey + "\n")}
		}
		if tt.shared != "-" {
			m.Files[cloneDir+"/"+secrets.SharedFile] = []byte(sprintf(startText, tt.shared))
		}
		for _, p := range tt.profiles {
			m.Files[cloneDir+"/"+secrets.ProfileFile(p[0])] = []byte(sprintf(profileText, p[0]+` = "`+p[1]+`"`+"\n"))
		}
		asked := false
		ask := func(context.Context) (string, error) {
			asked = true
			if tt.server == "" {
				return "", errors.New("ssh: connect to host lab: refused")
			}
			return tt.server, nil
		}
		got, err := open(t, m).Hostname(context.Background(), "/h", "lab", ask)
		if got != tt.want || (err == nil) != (tt.want != "") || asked != tt.asks {
			t.Errorf("%s: Hostname = %q, %v, asked %t; want %q, asked %t", name, got, err, asked, tt.want, tt.asks)
		}
	}
}
