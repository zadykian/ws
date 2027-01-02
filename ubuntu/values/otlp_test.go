package values

import (
	"testing"

	"github.com/zadykian/ws/ubuntu/handles"
)

// The collector's receiver of the guests and SigNoz's intake are two ports, as the guests' data passes
// the collector's masks first.
func TestTheGuestsReceiverIsNotSigNozsIntake(t *testing.T) {
	t.Parallel()
	if handles.GuestsIntake != "127.0.0.1:4319" || handles.GuestsIntake == SignozIntake {
		t.Errorf("the guests' receiver is %s, SigNoz's intake %s", handles.GuestsIntake, SignozIntake)
	}
}
