package cli

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// before fails the test where a unit of first does not run ahead of every unit of then, in the
// host's order. SigNoz's units are the host's alone.
func before(t *testing.T, first string, then ...string) {
	t.Helper()
	beforeOn(t, "host", first, then...)
}

// beforeOn is before in the order of a side.
func beforeOn(t *testing.T, side, first string, then ...string) {
	t.Helper()
	names := specLines(t, side, sideValues(t)[side])
	i := slices.Index(names, first)
	for _, n := range then {
		if j := slices.Index(names, n); i < 0 || j < 0 || i > j {
			t.Errorf("%s at %d, %s at %d; want %s first", first, i, n, j, first)
		}
	}
}

// The collector's units run after signoz's units, so that SigNoz's retention is set before the
// collector sends.
func TestOtelcolRunsAfterSignoz(t *testing.T) {
	t.Parallel()
	before(t, "state/signoz-password", "deb/otelcol")
	before(t, "state/signoz-sync", "deb/otelcol")
	before(t, "deb/otelcol", "service/otelcol")
}

// claude's units follow rustup by their after, and git's routes, which a marketplace's host may
// need, by their names: a unit names one unit in its after.
func TestClaudeRunsAfterGitsRoutes(t *testing.T) {
	t.Parallel()
	for _, first := range []string{"state/devtools-rustup", "state/git-routes"} {
		beforeOn(t, "guest", first, "state/claude-install", "state/claude-plugins")
	}
}

// Rex's setup adds its hook to claude's settings. So it runs after each of claude's units that
// writes the file, and a second run's plan finds the hook in place.
func TestRexSkillRunsAfterClaudesSettings(t *testing.T) {
	t.Parallel()
	for _, first := range []string{"state/claude-settings", "state/claude-telemetry", "state/claude-plugins"} {
		beforeOn(t, "guest", first, "state/rex-skill")
	}
}

// root's systemd sets SHELL from passwd at its start, which a Rex pane may take. So root's login
// shell turns to zsh before the linger starts that systemd.
func TestLoginShellIsSetBeforeRootLingers(t *testing.T) {
	t.Parallel()
	beforeOn(t, "guest", "state/shell-login", "state/rex-linger", "state/rex-server")
}

// The links into the tree's volume stand in ~/.claude, which the telemetry's write makes.
func TestClaudeShareRunsAfterTelemetry(t *testing.T) {
	t.Parallel()
	beforeOn(t, "guest", "state/claude-telemetry", "state/claude-share")
	beforeOn(t, "guest", "state/claude-share", "state/claude-plugins")
}

// The skills run after the share, so that the home they write into is the one the links stand in.
func TestClaudeSkillRunsAfterTheShare(t *testing.T) {
	t.Parallel()
	for _, skill := range []string{"file/claude-skill-fork", "file/claude-skill-review-round", "file/claude-skill-review-ask"} {
		beforeOn(t, "guest", "state/claude-share", skill)
		beforeOn(t, "guest", skill, "state/claude-plugins")
	}
}

// A read takes a unit as pending where a unit it waits on, by its chain of after, has changes. The
// collector starts after SigNoz's sync, so its chain holds it.
func TestOtelcolWaitsOnSignoz(t *testing.T) {
	t.Parallel()
	e := kind.Env{M: effecttest.NewMachine(), U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: sideValues(t)["host"], Side: "host", Self: selfPath}
	chain, err := kind.Closure(loadSpecs(t, e), []string{"service/otelcol"})
	if err != nil {
		t.Fatal(err)
	}
	if names := kind.Names(chain); !slices.Contains(names, "deb/otelcol") || !slices.Contains(names, "state/signoz-sync") {
		t.Errorf("service/otelcol's chain is %q, want deb/otelcol and state/signoz-sync in it", names)
	}
}

// Root grows to 2B before SigNoz's image takes its B of root: the installer's root is too small.
func TestLVMRunsBeforeSignozVolume(t *testing.T) {
	t.Parallel()
	before(t, "state/incus-lvm", "state/signoz-volume")
}

// Root grows before each unit of Docker's: daemon.json takes its limits from root's size.
func TestLVMRunsBeforeDocker(t *testing.T) {
	t.Parallel()
	before(t, "state/incus-lvm", "state/docker-routes", "service/docker")
}

// ZFS's floor of ashift holds before the pool's create, as a pool's ashift is fixed for good.
func TestAshiftRunsBeforeThePool(t *testing.T) {
	t.Parallel()
	before(t, "file/incus-zfs", "state/incus-ashift", "state/incus-pool")
	before(t, "state/incus-ashift", "state/incus-pool")
}

// The bridge takes the slot's subnet once no route of the host overlaps it.
func TestTheRoutesAreReadBeforeTheBridge(t *testing.T) {
	t.Parallel()
	before(t, "state/incus-routes", "state/incus-bridge")
}

// The bridge's refusal of a changed slot comes before the ingress ACL, whose allows at the new slot
// would cut the guests off at the old one.
func TestTheBridgeRefusesAChangedSlotBeforeTheIngressACLMoves(t *testing.T) {
	t.Parallel()
	before(t, "state/incus-bridge", "state/incus-ingress")
	before(t, "state/incus-ingress", "state/incus-profile")
}

// SigNoz's project runs on the system's daemon, which docker's units set up.
func TestSignozRunsAfterDocker(t *testing.T) {
	t.Parallel()
	before(t, "service/docker", "compose/signoz")
}

// signoz's route goes in once Caddy runs, which imports it.
func TestSignozRouteRunsAfterCaddy(t *testing.T) {
	t.Parallel()
	before(t, "service/caddy", "file/signoz-route")
}

// signoz's units run in order: the password, the volume and its mount, the project, then the
// sync. ClickHouse's data sits on the mount, which the project starts after.
func TestSignozUnitsRunInOrder(t *testing.T) {
	t.Parallel()
	before(t, "state/signoz-password", "state/signoz-volume")
	before(t, "state/signoz-volume", "service/signoz-volume")
	before(t, "service/signoz-volume", "compose/signoz")
	before(t, "compose/signoz", "state/signoz-sync")
}

// The trim timer starts once SigNoz runs, as its first run asks ClickHouse.
func TestSignozTrimTimerRunsAfterTheProject(t *testing.T) {
	t.Parallel()
	before(t, "compose/signoz", "service/signoz-trim")
}

// The admin's password for acng is a host's unit alone: a guest runs no acng. mise's packages make
// the group and the service before any unit, so the unit's after names the git proxy's last unit.
func TestAptCacheAuthIsTheHostsAlone(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues(t) {
		if has := slices.Contains(specLines(t, side, v), "state/aptcache-auth"); has != (side == "host") {
			t.Errorf("the %s has state/aptcache-auth = %v", side, has)
		}
	}
}

// A guest's socket for the cache starts after the guests' keys. Their unit makes /run/ws/guests
// 0755, and a socket that came first would make it 0700 and shut each guest's proxy out. The
// guests' sockets are ahead of incus's guests, whose apt calls them.
func TestAptCacheSocketsRunAfterTheKeysAndBeforeTheGuests(t *testing.T) {
	t.Parallel()
	before(t, "state/sshagent-keys", "state/aptcache-auth", "file/aptcache-socket", "state/aptcache-guests")
	before(t, "state/aptcache-auth", "file/aptcache-socket")
	before(t, "file/aptcache-socket", "file/aptcache-service")
	before(t, "file/aptcache-service", "file/aptcache-oom")
	before(t, "file/aptcache-oom", "state/aptcache-guests")
	before(t, "state/aptcache-guests", "state/incus-guests")
}

// The fork service's sockets are in the guests' directories, which incus's guests unit makes, and
// the unit that syncs the listeners runs after the service.
func TestForkRunsAfterIncusGuests(t *testing.T) {
	t.Parallel()
	before(t, "state/incus-guests", "service/fork")
	before(t, "service/fork", "state/fork-sync")
}

// The hosts file names the guests before they launch. cloud-init's template takes it first, so a
// boot's own write of the file never undoes ws's.
func TestHostsFileRunsAfterTheTableAndBeforeTheGuests(t *testing.T) {
	t.Parallel()
	before(t, "service/incus-guest-out", "file/incus-cloud-hosts", "file/incus-hosts")
	before(t, "file/incus-cloud-hosts", "file/incus-hosts")
	before(t, "file/incus-hosts", "state/incus-guests")
}

// ufw lets the guests' DHCP in before a guest's first boot, which fails where it gets no answer.
func TestGuestsRunAfterTheirDHCPIsLetIn(t *testing.T) {
	t.Parallel()
	before(t, "state/incus-ufw", "service/incus-guest-out", "state/incus-guests")
}
