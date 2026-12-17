package values

import (
	"testing"

	"github.com/zadykian/ws/ubuntu/handles"
)

// One exporter endpoint on each side. The host's own SigNoz is on loopback. A guest reaches it by
// the socket that its device makes.
func TestTheExportersEndpointFollowsTheSide(t *testing.T) {
	t.Parallel()
	guest, err := Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	host, err := ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ got, want string }{
		"a guest":  {guest.OTLPEndpoint(), "unix:///var/lib/ws/handles/otlp.sock"},
		"the host": {host.OTLPEndpoint(), "127.0.0.1:14317"},
	} {
		if c.got != c.want {
			t.Errorf("%s exports to %s, want %s", name, c.got, c.want)
		}
	}
}

// A guest's sysfs shows the host's hwmon, so only the host reads the sensors.
func TestOnlyTheHostScrapesTheSensors(t *testing.T) {
	t.Parallel()
	guest, _ := Parse(nil)
	host, _ := ParseHost(nil)
	if guest.Sensors() || !host.Sensors() {
		t.Errorf("guest %v, host %v: want the host alone", guest.Sensors(), host.Sensors())
	}
}

// The host's collector takes the guests' data on a port of its own, which their devices connect
// to: SigNoz's intake is another.
func TestOnlyTheHostReceivesTheGuests(t *testing.T) {
	t.Parallel()
	guest, _ := Parse(nil)
	host, _ := ParseHost(nil)
	if guest.ReceivesGuests() || !host.ReceivesGuests() {
		t.Errorf("guest %v, host %v: want the host alone", guest.ReceivesGuests(), host.ReceivesGuests())
	}
	if handles.GuestsIntake != "127.0.0.1:4319" || handles.GuestsIntake == SignozIntake {
		t.Errorf("the guests' receiver is %s, SigNoz's intake %s", handles.GuestsIntake, SignozIntake)
	}
}
