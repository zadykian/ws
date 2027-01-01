package values

import (
	"testing"

	"github.com/zadykian/ws/ubuntu/handles"
)

// claude sends to the port of the guest's device, which leads to the collector's receiver of the
// guests. SigNoz's intake is another port, as their data passes the collector's masks first.
func TestClaudeSendsToTheGuestsDevice(t *testing.T) {
	t.Parallel()
	if got, want := Default().Claude.TelemetryEnv["OTEL_EXPORTER_OTLP_ENDPOINT"], "http://"+handles.OTLP.Port; got != want {
		t.Errorf("claude sends to %s, want %s", got, want)
	}
	if handles.GuestsIntake != "127.0.0.1:4319" || handles.GuestsIntake == SignozIntake {
		t.Errorf("the guests' receiver is %s, SigNoz's intake %s", handles.GuestsIntake, SignozIntake)
	}
}
