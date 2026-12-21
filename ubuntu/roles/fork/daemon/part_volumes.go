package daemon

import (
	"context"
	"slices"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// volumesPart gives a fork each shared volume of its listed guest, which every fork of the tree
// mounts. The create has checked by holdVolumes that the guest and the parent hold each. A fork's
// removal leaves the volumes.
func volumesPart() Part {
	return Part{
		Name: "volumes",
		Copy: func(_ context.Context, plan *CopyPlan, _ Fork) error {
			for _, v := range sharedVolumes() {
				plan.Set(v.Device, "source", v.Name(plan.Guest.Name))
			}
			return nil
		},
	}
}

// holdVolumes fails, with its fix, where the guest or the parent holds no device of a shared volume.
// Incus refuses a key of a device that the copied parent lacks, as a fork that predates the volume
// does.
func holdVolumes(guest, parent Node) error {
	for _, v := range sharedVolumes() {
		if _, held := guest.Devices[v.Device]; !held {
			return fail("no-volume", wire.ExitSoftware, "the guest %s holds no device %s: run ws ubuntu host setup on the host", guest.Name, v.Device)
		}
		if _, held := parent.Devices[v.Device]; !held {
			return fail("no-volume", wire.ExitSoftware, "the fork %s predates the %s: cut from %s, or remove the fork and cut it again",
				parent.Name, v.Words, guest.Name)
		}
	}
	return nil
}

// sharedVolumes returns the volumes of a guest that its forks mount too.
func sharedVolumes() []incusrole.GuestVolume {
	return slices.DeleteFunc(incusrole.GuestVolumes(), func(v incusrole.GuestVolume) bool { return !v.Shared })
}
