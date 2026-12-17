package daemon

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A host run that changed a guest's ACLs leaves a running fork's NIC unchanged, so a reload's check
// names the fork and changes nothing. Once its ACLs are its root's, it names none.
func TestReloadCheckNamesAForkThatLacksItsRootsACLs(t *testing.T) {
	t.Parallel()
	svc, m, part := tablesHost(t, guestACLs, guestACLs, "Running")
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	nic := func(i Instance, acls string) Instance {
		i.Devices = map[string]map[string]string{"eth0": {"type": "nic", "security.acls": acls}}
		return i
	}
	a2 := Instance{Name: "a-2", Status: "Running", Config: map[string]string{KeyID: "900007", KeyParent: "a", KeyBorn: "2026-12-05T10:00:00Z"}}
	for _, tc := range []struct {
		root, fork string
		drift      bool
	}{{guestACLs, oldACLs, true}, {oldACLs, guestACLs, true}, {guestACLs, guestACLs, false}} {
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, nic(guestA(), tc.root), nic(a2, tc.fork))}
		m.Inputs = nil
		reply, err := svc.Reload(t.Context(), true)
		if err != nil || (len(reply.Drift) > 0) != tc.drift || len(m.Inputs) > 0 {
			t.Errorf("%+v: drift %q, nft %q, err %v", tc, reply.Drift, m.Inputs, err)
		}
	}
}
