package settings

import (
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
)

var rootUser = account.User{Name: "root", Home: "/root"}

func TestTelemetryPlan(t *testing.T) {
	m := effecttest.NewMachine()
	tel := Telemetry{M: m, User: rootUser, Env: map[string]string{"A": "1"}}
	m.Results[`env -i -C /root HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c umask 022 && mkdir -p "${1%/*}" && cat >"$1" sh `+tel.file().Path()] = effecttest.Result{}
	changes, err := tel.Plan(context.Background())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "create") {
		t.Fatalf("new file: %v %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 1 || m.Files[tel.file().Path()] != nil {
		t.Fatalf("not written as the user through a command: %q", m.Inputs)
	}
	m.Files[tel.file().Path()] = []byte(m.Inputs[0])
	if changes, err = tel.Plan(context.Background()); err != nil || len(changes) != 0 {
		t.Fatalf("second plan: %v %v", changes, err)
	}
}

// claude keeps a session's transcript for the days given, and --check names the key.
func TestTelemetrySetsTheCleanupPeriod(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[rootUser.Home+"/.claude/settings.json"] = []byte(`{"env":{"A":"1"},"cleanupPeriodDays":30}`)
	tel := Telemetry{M: m, User: rootUser, Env: map[string]string{"A": "1"}, CleanupPeriodDays: 14}
	changes, err := tel.Plan(context.Background())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "set: cleanupPeriodDays=14") {
		t.Fatalf("plan: %v %v", changes, err)
	}
	m.Files[tel.file().Path()] = []byte(`{"env":{"A":"1"},"cleanupPeriodDays":14}`)
	if changes, err = tel.Plan(context.Background()); err != nil || len(changes) != 0 {
		t.Fatalf("second plan: %v %v", changes, err)
	}
}

func TestTelemetryRefusesOtherShape(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[rootUser.Home+"/.claude/settings.json"] = []byte(`[]`)
	tel := Telemetry{M: m, User: rootUser, Env: map[string]string{"A": "1"}}
	if _, err := tel.Plan(context.Background()); err == nil {
		t.Fatal("no error")
	}
}
