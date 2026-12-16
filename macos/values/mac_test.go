package values

import (
	"reflect"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestParseMac(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, text string
		want       Mac
		errs       []Error
	}{
		{"no line", "", Mac{VPN: true}, nil},
		{"the VPN off", "WS_VPN: false\n", Mac{VPN: false}, nil},
		{"the VPN on", "WS_VPN: true\n", Mac{VPN: true}, nil},
		{"an empty value", "WS_VPN:\n", Mac{VPN: true}, nil},
		{"another word", "WS_VPN: no\n", Mac{VPN: true}, []Error{{1, "WS_VPN=no is not true or false"}}},
		{"a server's key", "WS_SLOT: 1\n", Mac{VPN: true}, []Error{{1, "unknown key WS_SLOT"}}},
		{"the key twice", "WS_VPN: false\nWS_VPN: true\n", Mac{VPN: false},
			[]Error{{2, "WS_VPN is set already, on line 1"}}},
		{"a list", "WS_VPN: [false]\n", Mac{VPN: true}, []Error{{1, "WS_VPN takes one value, not a list or a table"}}},
	} {
		got, errs := ParseMac(tt.text)
		if got != tt.want || !reflect.DeepEqual(errs, tt.errs) {
			t.Errorf("%s: ParseMac = %+v, %v; want %+v, %v", tt.name, got, errs, tt.want, tt.errs)
		}
	}
}

func TestLoadMacTakesTheDefaultsWithNoFile(t *testing.T) {
	t.Parallel()
	if mac, err := LoadMac(effecttest.NewMachine(), MacFile); err != nil || !mac.VPN {
		t.Errorf("LoadMac with no file = %+v, %v; want the VPN on", mac, err)
	}
}

func TestLoadMacNamesTheFileOfARefusal(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[MacFile] = []byte("WS_VPN: off\n")
	if _, err := LoadMac(m, MacFile); err == nil || !strings.Contains(err.Error(), MacFile+", line 1: WS_VPN=off") {
		t.Errorf("LoadMac = %v, want the refusal in the file's words", err)
	}
}

// values check reads the Mac's own file beside the servers'.
func TestCheckReadsTheMacsFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[MacFile] = []byte("WS_VPN: maybe\n")
	if err := Check(m, "/etc/ws/servers"); err == nil || !strings.Contains(err.Error(), "WS_VPN=maybe") {
		t.Errorf("Check = %v, want the Mac's file refused", err)
	}
}
