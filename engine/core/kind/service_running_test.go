package kind

import (
	"slices"
	"testing"
)

// RunningServices lists each running service's unit once, in run order, and leaves out one that
// stops or is triggered, and one whose when is off on the machine.
func TestRunningServicesFollowTheRunAndTheWhen(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	m.Files["/etc/present"] = []byte("x")
	units := loadOne(t, e, `
[service.a]
unit = "a.service"
run = "running"

[service.b]
unit = "b.timer"
run = "running"
after = "service/a"

[service.c]
unit = "c.service"
run = "stopped"

[service.d]
unit = "d.service"
run = "triggered"

[service.e]
unit = "e.service"

[service.off]
unit = "off.service"
run = "running"
when = { exists = "/etc/absent" }

[service.unset]
unit = "unset.service"
run = "running"
when = { set = "" }

[service.socket-one]
unit = "s.socket"
run = "running"
when = { exists = "/etc/present" }

[service.socket-other]
unit = "s.socket"
run = "running"
when = { exists = "!/etc/present" }
`, nil)
	got, err := RunningServices(t.Context(), units)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.service", "b.timer", "s.socket"}; !slices.Equal(got, want) {
		t.Errorf("RunningServices = %q, want %q", got, want)
	}
}
