package incus

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// Every guest gets the host's file of git's servers before its setup, which writes git's routes
// from it. Every guest's git proxy holds the servers' tokens.
func TestEveryGuestGetsGitsServers(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte(sourcesGuests + "WS_IKEWARD_PROFILE: /root/vpn/c\nWS_IKEWARD_DNS: 10.20.0.53\n" +
		"WS_IKEWARD_DOMAINS: [example.internal]\nWS_IKEWARD_FLOORS: [10.20.0.0/16]\n")
	h, err := values.LoadHost(m, "/etc/ws/values.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Incus.Guests) < 2 {
		t.Fatalf("%d guests, want two at least", len(h.Incus.Guests))
	}
	want := Pushed{M: m, From: "/etc/ws/git-proxy/git-servers.toml", To: "/etc/ws/git-proxy/git-servers.toml", Mode: "0644", Optional: true}
	for _, g := range h.Incus.Guests {
		pushed, setup := -1, -1
		for i, s := range SetUp(m, g, release, false, &effecttest.Out{}) {
			switch s := s.(type) {
			case Pushed:
				if s.From == want.From {
					pushed = i
					w := want
					w.Guest = g.Name
					if s != w {
						t.Errorf("%s: push = %+v, want %+v", g.Name, s, w)
					}
				}
			case Setup:
				setup = i
			}
		}
		if pushed < 0 || pushed > setup {
			t.Errorf("%s: servers' push at %d, setup at %d; want it before", g.Name, pushed, setup)
		}
	}
}
