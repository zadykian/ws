package secrets_test

import (
	"strings"
	"testing"
)

// ws writes the VPN's plain values under fnox, before the bootstrap renders its templates.
func TestTaskWritesTheVPNsValuesBeforeTheBootstrap(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	if got := f.log("ws"); got != "ubuntu host ikeward values bootstrap=none\n" {
		t.Errorf("ws ran %q, want the values once, before the bootstrap", got)
	}
	if want := "argv=-P ws-a --if-missing error exec --only WS_A,WS_B -- " + f.prefix + hostWs + " ubuntu host ikeward values\n"; !strings.Contains(f.log("fnox"), want) {
		t.Errorf("fnox's log lacks %q:\n%s", want, f.log("fnox"))
	}
}

// A plan passes --plan, and its exit is 2 where the file would change and the bootstrap finds
// nothing, the bootstrap's own where that is not 0.
func TestTaskPlansTheVPNsValues(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, ws, bootstrap string
		want                int
	}{
		{"nothing due", "0", "0", 0},
		{"the file due", "2", "0", 2},
		{"the bootstrap fails", "2", "1", 1},
	} {
		f := newFixture(t)
		f.env["FAKE_WS"], f.env["FAKE_STATUS"] = tc.ws, tc.bootstrap
		code, out := f.run("plan", "--detailed-exitcode")
		if code != tc.want {
			t.Errorf("%s: the task exits %d, want %d:\n%s", tc.name, code, tc.want, out)
		}
		if got := f.log("ws"); got != "ubuntu host ikeward values --plan bootstrap=none\n" {
			t.Errorf("%s: ws ran %q, want the values' plan", tc.name, got)
		}
		if got := f.log("mise"); !strings.HasSuffix(got, "bootstrap plan --detailed-exitcode\n") {
			t.Errorf("%s: mise ran %q, want the bootstrap's plan", tc.name, got)
		}
	}
}

// A refusal of the values, or a 2 outside a plan, fails the task before the bootstrap.
func TestTaskStopsWhereTheVPNsValuesFail(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"1", "2"} {
		f := newFixture(t)
		f.env["FAKE_WS"] = status
		code, out := f.run()
		f.refused(code, out, "ws ubuntu host ikeward values failed")
	}
}
