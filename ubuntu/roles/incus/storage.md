# A guest's storage

This page of the [incus](README.md) role says how the pool holds a guest's disk and its Docker data.

The pool counts each volume's quota by `refquota` and reserves it by `refreservation`, and a restore
of an older snapshot drops the newer ones, as ZFS restores the latest alone:
`volume.zfs.use_refquota`, `volume.zfs.reserve_space` and `volume.zfs.remove_snapshots`. So a
guest's snapshots stay out of its disk quota. The profile takes a daily snapshot of each guest,
which expires after two weeks, as a schedule with no expiry keeps every snapshot. Docker's data is the
guest's own volume, as below.

A guest's live data stays within its quota, and the pool keeps that much for it alone, so no other
guest's snapshots take it. Its snapshots sit outside the quota, in the space that no guest
reserves, which the guests' snapshots share. ZFS takes a snapshot only where that space holds as
much as the guest's data, so a full pool fails the next snapshot, never a guest's write. Incus fails
to create a guest whose quota the pool cannot reserve: the quotas together must fit in the pool.

## The Docker volume

Each guest's Docker data sits on a custom volume of its own, `NAME-docker`, of the size of its
`docker` value. The instance mounts it at `/var/lib/docker` as its device `docker`, and the guest's
containerd keeps its root there too ([docker](../docker/README.md#where-the-data-lives)). So a clone
of the guest takes the root and leaves Docker's data.

The pool reserves the volume's size, as it does a guest's disk, so the quotas together must fit in
the pool. The volume has no snapshot schedule, and the device is no `dependent` one: a snapshot of
the instance leaves the volume out. Docker's data can be pulled or built again. A named volume's
data, as a database's, is Docker's data too, so the snapshots leave it out.

A change of `docker` resizes the volume by an edit, and `ws ubuntu host guests remove NAME` deletes
it with the guest.
