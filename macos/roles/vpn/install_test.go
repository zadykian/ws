package vpn

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/vpn/vpntest"
)

const (
	tmp       = "/t"
	dir       = tmp + "/ws-vpn"
	file      = dir + "/vpn.mobileconfig"
	noProfile = "There are no configuration profiles installed\n"
	noService = "Available network connection services in the current set (*=enabled):\n"
	shown     = "_computerlevel[1] attribute: profileIdentifier: ws.vpn\n"
)

// clock moves on by each sleep, and ends the context at the sleep that stopAt counts.
type clock struct {
	now    time.Time
	slept  int
	stopAt int
}

func (c *clock) sleep(_ context.Context, d time.Duration) error {
	c.slept++
	if c.slept == c.stopAt {
		return context.Canceled
	}
	c.now = c.now.Add(d)
	return nil
}

// fixture is a Mac with no profile, on a clock that each sleep moves on.
func fixture(t *testing.T) (*effecttest.Machine, Install, *bytes.Buffer, *clock) {
	t.Helper()
	m := effecttest.NewMachine()
	m.Results["profiles list"] = effecttest.Result{Out: []byte(noProfile)}
	m.Results["scutil --nc list"] = effecttest.Result{Out: []byte(noService)}
	m.Results["rm -rf -- "+dir] = effecttest.Result{}
	m.Results["open "+file] = effecttest.Result{}
	var out bytes.Buffer
	k := &clock{now: time.Unix(0, 0)}
	i := Install{M: m, Out: &out, In: strings.NewReader(""), TmpDir: tmp, Network: corp, Sleep: k.sleep,
		Now: func() time.Time { return k.now }}
	return m, i, &out, k
}

// Result is effecttest's, by a shorter name.
type Result = effecttest.Result

func secrets(t *testing.T) Secrets {
	t.Helper()
	return Secrets{P12: vpntest.New(t).P12, Password: []byte(vpntest.Password), Sswan: []byte(vpntest.Sswan)}
}

// password is the one-time password that install printed.
func password(out string) string {
	_, after, _ := strings.Cut(out, "one-time password of its key:\n\n    ")
	p, _, _ := strings.Cut(after, "\n")
	return p
}

func TestInstallOpensTheProfileAndWaitsForIt(t *testing.T) {
	t.Parallel()
	m, i, out, k := fixture(t)
	// The read after the second sleep shows the profile.
	reads := 0
	var seen []byte
	i.Sleep = func(ctx context.Context, d time.Duration) error {
		if reads++; reads == 2 {
			m.Results["profiles list"] = Result{Out: []byte(noProfile + shown)}
			seen = m.Files[file]
		}
		return k.sleep(ctx, d)
	}
	if err := i.Run(t.Context(), secrets(t)); err != nil {
		t.Fatal(err)
	}
	want := []string{"run profiles list", "run scutil --nc list", "run rm -rf -- " + dir, "mkdir " + dir + " 700",
		"write " + file + " 600", "run open " + file}
	if !slices.Equal(m.Calls[:len(want)], want) || m.Calls[len(m.Calls)-1] != "run rm -rf -- "+dir {
		t.Errorf("calls %q, want %q first and the directory's removal last", m.Calls, want)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("install ran sudo: %q", m.Calls)
	}
	top, _ := decode(t, seen).(map[string]any)
	p12, _ := payloads(t, top)["com.apple.security.pkcs12"]["PayloadContent"].([]byte)
	if _, _, _, err := pkcs12.DecodeChain(p12, password(out.String())); err != nil {
		t.Errorf("the printed password opens no .p12 of the profile: %v", err)
	}
	if !strings.Contains(out.String(), `installed ws.vpn, the VPN "ws VPN"`) || k.slept != 2 {
		t.Errorf("printed %q after %d sleeps, want the install after 2", out, k.slept)
	}
}

func TestInstallStopsAfterTheWaitAndRemovesTheFile(t *testing.T) {
	t.Parallel()
	m, i, _, k := fixture(t)
	err := i.Run(t.Context(), secrets(t))
	if err == nil || !strings.Contains(err.Error(), "has not shown in 5m0s") || !strings.Contains(err.Error(), Again) {
		t.Errorf("error = %v, want the wait's end and the command again", err)
	}
	if k.slept != int(Wait/poll) || m.Calls[len(m.Calls)-1] != "run rm -rf -- "+dir {
		t.Errorf("slept %d times, calls %q; want %d and the removal last", k.slept, m.Calls, int(Wait/poll))
	}
}

func TestACtrlCStopsTheWaitAndRemovesTheFile(t *testing.T) {
	t.Parallel()
	m, i, _, k := fixture(t)
	k.stopAt = 3
	err := i.Run(t.Context(), secrets(t))
	if !errors.Is(err, context.Canceled) || m.Calls[len(m.Calls)-1] != "run rm -rf -- "+dir {
		t.Errorf("error %v, calls %q; want the stop and the removal last", err, m.Calls)
	}
}

// Where the profile stands already, the list cannot show the new one: the maintainer's Return ends
// the wait.
func TestAReinstallWaitsForReturn(t *testing.T) {
	t.Parallel()
	for in, ok := range map[string]bool{"\n": true, "": false} {
		m, i, out, k := fixture(t)
		m.Results["scutil --nc list"] = Result{Out: []byte(noService + `* (Disconnected)   0A1B   IPSec   "ws VPN"   [IPSec]` + "\n")}
		i.In = strings.NewReader(in)
		err := i.Run(t.Context(), secrets(t))
		if ok != (err == nil) || k.slept != 0 || !strings.Contains(out.String(), "press Return") {
			t.Errorf("input %q: error %v, %d sleeps, printed %q; want ok %v by the Return alone", in, err, k.slept, out, ok)
		}
		if m.Calls[len(m.Calls)-1] != "run rm -rf -- "+dir {
			t.Errorf("input %q: calls %q, want the removal last", in, m.Calls)
		}
	}
}

func TestInstallRefusesBeforeAnyFile(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(*Install, *Secrets){
		"no TMPDIR":   func(i *Install, _ *Secrets) { i.TmpDir = "" },
		"no resolver": func(i *Install, _ *Secrets) { i.DNS = "" },
		"no .sswan":   func(_ *Install, s *Secrets) { s.Sswan = nil },
	} {
		m, i, _, _ := fixture(t)
		s := secrets(t)
		set(&i, &s)
		if err := i.Run(t.Context(), s); err == nil || len(m.Calls) != 0 {
			t.Errorf("%s: error %v, calls %q; want a refusal before any call", name, err, m.Calls)
		}
	}
}

func TestAFailedOpenRemovesTheFile(t *testing.T) {
	t.Parallel()
	m, i, out, _ := fixture(t)
	m.Results["open "+file] = Result{Err: errors.New("exit status 1")}
	err := i.Run(t.Context(), secrets(t))
	if err == nil || !strings.Contains(err.Error(), Again) || m.Calls[len(m.Calls)-1] != "run rm -rf -- "+dir {
		t.Errorf("error %v, calls %q; want the command again and the removal last", err, m.Calls)
	}
	if strings.Contains(out.String(), "one-time") {
		t.Errorf("printed %q, want no password for a profile that never opened", out)
	}
}
