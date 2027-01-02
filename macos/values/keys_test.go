package values

import (
	"strings"
	"testing"
)

func TestHostSlot(t *testing.T) {
	t.Parallel()
	for slot, want := range map[string]string{"": "10.99.0.0/21", "0": "10.99.0.0/21", "1": "10.99.8.0/21", "15": "10.99.120.0/21"} {
		if got := (Conf{Slot: slot}).HostSlot().Net().String(); got != want {
			t.Errorf("slot %q: subnet %s, want %s", slot, got, want)
		}
	}
}

func TestForms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		conf Conf
		want string
	}{
		{Conf{}, ""},
		{Conf{Slot: "0", PublicAddress: "vm.example.com", PublicSSHPort: "22"}, ""},
		{Conf{Slot: "15", PublicAddress: "203.0.113.7", PublicSSHPort: "65535"}, ""},
		{Conf{Slot: "16"}, `WS_SLOT="16"` + slotForm},
		{Conf{Slot: "07"}, `WS_SLOT="07"` + slotForm},
		{Conf{Slot: "-1"}, `WS_SLOT="-1"` + slotForm},
		{Conf{Slot: "+1"}, `WS_SLOT="+1"` + slotForm},
		{Conf{PublicAddress: "a_b"}, `WS_PUBLIC_ADDRESS="a_b" is not a host name or an IPv4 address`},
		{Conf{PublicSSHPort: "0"}, `WS_PUBLIC_SSH_PORT="0" is not a port, 1 to 65535`},
		{Conf{PublicSSHPort: "65536"}, `WS_PUBLIC_SSH_PORT="65536" is not a port, 1 to 65535`},
	}
	for _, tt := range tests {
		switch errs := tt.conf.forms(); {
		case tt.want == "" && len(errs) != 0:
			t.Errorf("%+v: refused: %+v", tt.conf, errs)
		case tt.want != "" && (len(errs) != 1 || errs[0].Msg != tt.want || !strings.HasPrefix(tt.want, errs[0].Key+"=")):
			t.Errorf("%+v: %+v, want %q", tt.conf, errs, tt.want)
		}
	}
}
