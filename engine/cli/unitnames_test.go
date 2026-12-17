package cli_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
)

// The source of file/b is missing, so that loading the specs fails: a read that prints a state loads none.
var namesSpecs = map[string]string{
	"r/units.toml.tmpl": fileUnit("a", "/etc/a", "") + fileUnit("b", "/etc/b", ""), "r/a": "1\n",
}

func TestUnitReadNamesOnlyPlansNone(t *testing.T) {
	t.Parallel()
	e, _ := unitEnv(t, namesSpecs)
	e = clitest.WithEnv(e, map[string]string{"WS_UNIT_NAMES_ONLY": "1"})
	status, stdout, stderr := runUnit(e, "read", "--whole-plan", "file/a", "file/b")
	want := "file/a\tunread: WS_UNIT_NAMES_ONLY=1\nfile/b\tunread: WS_UNIT_NAMES_ONLY=1\n"
	if status != 0 || stdout != want || stderr != "" {
		t.Errorf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
}

func TestUnitReadPlansWithoutTheVariable(t *testing.T) {
	t.Parallel()
	e, _ := unitEnv(t, map[string]string{"r/units.toml.tmpl": fileUnit("a", "/etc/a", ""), "r/a": "1\n"})
	_, stdout, stderr := runUnit(e, "read", "file/a")
	if strings.Contains(stdout, "unread") || !strings.HasPrefix(stdout, "file/a\tcreate ") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}
