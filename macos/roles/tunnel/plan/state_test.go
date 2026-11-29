package plan

import (
	"reflect"
	"testing"
	"time"
)

func TestStateRoundTrip(t *testing.T) {
	s := State{Tier: TierLAN, Endpoint: "192.168.1.10:51820", Interface: "utun4",
		Since: time.Unix(1_761_900_000, 0), Routes: nets("10.1.0.0/16", "172.16.0.0/12"), LeftOut: nets("192.168.1.0/24"),
		Yield: nets("10.0.0.0/8", "10.30.0.0/16"), Yielded: nets("10.30.0.0/16")}
	want := "tier=lan\nendpoint=192.168.1.10:51820\ninterface=utun4\nsince=1761900000\n" +
		"routes=10.1.0.0/16 172.16.0.0/12\nleft_out=192.168.1.0/24\nyield=10.0.0.0/8 10.30.0.0/16\nyielded=10.30.0.0/16\n"
	if got := s.Encode(); got != want {
		t.Fatalf("encoded %q, want %q", got, want)
	}
	got, err := ParseState(want)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Errorf("parsed %+v, %v; want %+v", got, err, s)
	}
}

func TestParseStateErrors(t *testing.T) {
	for _, in := range []string{"since=soon\n", "routes=10.1.0.0/16 nope\n", "left_out=10.1.0.5\n", "yield=all\n", "yielded=all\n"} {
		if _, err := ParseState(in); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}

func TestTook(t *testing.T) {
	tests := []struct {
		name, yield, yielded string
		want                 []string
		took                 bool
	}{
		{"a yield, with a reject at a network under it", "10.0.0.0/8 10.30.0.0/16", "10.30.0.0/16",
			[]string{"10.0.0.0/8", "10.30.0.0/16"}, true},
		{"a yield, with no network under it", "10.0.0.0/8", "", []string{"10.0.0.0/8"}, true},
		{"a yield that the routes have not read", "", "", []string{"10.0.0.0/8"}, false},
		{"a yield whose reject failed", "", "", []string{"10.30.0.0/16"}, false},
		{"a take-back", "", "", nil, true},
		{"a take-back that keeps a reject", "", "10.0.0.0/8", nil, false},
		{"a yield that keeps a reject it no longer holds", "10.0.0.0/8", "10.30.0.0/16", []string{"10.0.0.0/8"}, false},
	}
	for _, tc := range tests {
		s, err := ParseState("yield=" + tc.yield + "\nyielded=" + tc.yielded + "\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Took(nets(tc.want...)); got != tc.took {
			t.Errorf("%s: Took = %t, want %t", tc.name, got, tc.took)
		}
	}
}
