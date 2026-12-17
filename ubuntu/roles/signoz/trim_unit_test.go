package signoz_test

import (
	"os"
	"strings"
	"testing"
)

// The timer runs the trim command as a oneshot service, every ten minutes and after a boot that
// missed it.
func TestTrimTimerRunsTheCommandEveryTenMinutes(t *testing.T) {
	t.Parallel()
	for file, wants := range map[string][]string{
		"files/ws-signoz-trim.service": {"Type=oneshot\n", "ExecStart=/usr/local/bin/ws ubuntu host signoz trim\n"},
		"files/ws-signoz-trim.timer":   {"OnCalendar=*:0/10\n", "AccuracySec=1min\n", "Persistent=true\n", "WantedBy=timers.target\n"},
	} {
		text, err := os.ReadFile(file) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(text), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
	}
}
