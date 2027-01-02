package tailnet_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/tailnet"
)

func TestParseStatusTakesJSONOfANonZeroExit(t *testing.T) {
	t.Parallel()
	s, err := tailnet.ParseStatus([]byte(`{"BackendState":"NeedsLogin"}`), errors.New("exit status 1"))
	if err != nil || s.BackendState != "NeedsLogin" {
		t.Errorf("ParseStatus = %+v, %v; want the state, with no error", s, err)
	}
}

func TestParseStatusFailsWhereNoJSONComes(t *testing.T) {
	t.Parallel()
	run := errors.New("tailscale status: no answer in 5s")
	_, err := tailnet.ParseStatus([]byte("privkey:made-up-leak not json"), run)
	if !errors.Is(err, run) || err.Error() != run.Error() {
		t.Errorf("ParseStatus error = %v; want the run's error alone, with none of the output", err)
	}
	_, err = tailnet.ParseStatus([]byte("privkey:made-up-leak not json"), nil)
	if err == nil || err.Error() != "tailscale status --json gave no JSON" {
		t.Errorf("ParseStatus error = %v; want one that says no JSON, with none of the output", err)
	}
}

func TestParseStatusReadsSelfAndPeers(t *testing.T) {
	t.Parallel()
	s, err := tailnet.ParseStatus([]byte(`{"BackendState":"Running","Self":{"Tags":["`+tailnet.HostTag+`"]},`+
		`"Peer":{"k":{"HostName":"h","TailscaleIPs":["100.64.0.7"],"Tags":["`+tailnet.HostTag+`"],"Online":true,"CurAddr":"1.2.3.4:5"}}}`), nil)
	if err != nil || s.BackendState != tailnet.Running || s.Self.Tags[0] != tailnet.HostTag {
		t.Fatalf("ParseStatus = %+v, %v", s, err)
	}
	if p := s.Peer["k"]; p.HostName != "h" || !p.Online || p.CurAddr == "" || p.TailscaleIPs[0] != "100.64.0.7" {
		t.Errorf("peer = %+v", p)
	}
}

// PrimaryRoutes is read from Tailscale's own key, which lists an approved route alone.
func TestParseStatusReadsTheRoutesThatTheNodeServes(t *testing.T) {
	t.Parallel()
	s, err := tailnet.ParseStatus([]byte(`{"BackendState":"Running","Self":{"PrimaryRoutes":["10.99.24.0/21"]}}`), nil)
	if err != nil || len(s.Self.PrimaryRoutes) != 1 || s.Self.PrimaryRoutes[0] != "10.99.24.0/21" {
		t.Errorf("ParseStatus = %+v, %v; want the route", s, err)
	}
}

// LastSeen is read from Tailscale's own key and form, an RFC 3339 time, so a rename fails here.
func TestParseStatusReadsLastSeenOfAPeer(t *testing.T) {
	t.Parallel()
	s, err := tailnet.ParseStatus([]byte(`{"Peer":{"k":{"Online":false,"LastSeen":"2026-12-05T10:30:00.5Z"}}}`), nil)
	want := time.Date(2026, time.December, 5, 10, 30, 0, 500_000_000, time.UTC)
	if err != nil || !s.Peer["k"].LastSeen.Equal(want) {
		t.Errorf("ParseStatus = %+v, %v; want LastSeen %v", s, err, want)
	}
}

func TestParsePrefsRefusesAMissingPref(t *testing.T) {
	t.Parallel()
	for name, out := range map[string]string{
		"RouteAll": `{"CorpDNS":false}`,
		"CorpDNS":  `{"RouteAll":true}`,
		"both":     `{}`,
		"null":     `{"CorpDNS":null,"RouteAll":null}`,
	} {
		if _, err := tailnet.ParsePrefs([]byte(out)); err == nil || !strings.Contains(err.Error(), "CorpDNS or RouteAll") {
			t.Errorf("%s: ParsePrefs error = %v; want a refusal that names the two", name, err)
		}
	}
}

func TestParsePrefsFailsWhereNoJSONComes(t *testing.T) {
	t.Parallel()
	_, err := tailnet.ParsePrefs([]byte("PrivateNodeKey-made-up"))
	if err == nil || strings.Contains(err.Error(), "made-up") {
		t.Errorf("ParsePrefs error = %v; want one with none of the output", err)
	}
}

func TestParsePrefsReadsTheTwoSettingsAndLeavesTheRestOptional(t *testing.T) {
	t.Parallel()
	p, err := tailnet.ParsePrefs([]byte(`{"RouteAll":true,"CorpDNS":false,"Config":{"PrivateNodeKey":"x"}}`))
	if err != nil || !p.RouteAll || p.CorpDNS || p.NetfilterMode != nil || p.NoSNAT != nil {
		t.Errorf("ParsePrefs = %+v, %v; want RouteAll alone and no host pref required", p, err)
	}
	p, err = tailnet.ParsePrefs([]byte(`{"RouteAll":false,"CorpDNS":true,"NetfilterMode":2,"NoSNAT":true,` +
		`"AdvertiseRoutes":["10.99.24.0/21"],"AdvertiseTags":["tag:x"],"AutoUpdate":{"Apply":false}}`))
	if err != nil || *p.NetfilterMode != 2 || !*p.NoSNAT || p.AdvertiseRoutes[0] != "10.99.24.0/21" ||
		p.AdvertiseTags[0] != "tag:x" || string(p.AutoUpdate.Apply) != "false" {
		t.Errorf("ParsePrefs = %+v, %v", p, err)
	}
}
