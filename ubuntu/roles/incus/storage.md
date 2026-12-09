# A guest's storage

This page of the [incus](README.md) role says how the pool holds a guest's disk, its Docker data and
its claude files.

The pool counts each volume's quota by `refquota` and reserves it by `refreservation`, and a restore
of an older snapshot drops the newer ones, as ZFS restores the latest alone:
`volume.zfs.use_refquota`, `volume.zfs.reserve_space` and `volume.zfs.remove_snapshots`. So a
guest's snapshots stay out of its disk quota. The profile takes a daily snapshot of each guest,
which expires after two weeks, as a schedule with no expiry keeps every snapshot. Docker's data is the
guest's own volume, as below.

A guest's disk stays within its quota, and the pool keeps that much for it alone, so no other
guest's snapshots take it. Its snapshots sit outside the quota, in the space that no guest
reserves. The guests' snapshots share that space with the claude volumes, which a guest and its
forks write to. ZFS takes a snapshot only where that space holds as much as the guest's data. So a
full pool fails the next snapshot and a write to a claude volume, but none to a disk or a Docker
volume. Incus fails to create a guest whose quota the pool cannot reserve: the quotas together must
fit in the pool.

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

## The claude volume

Each guest of the list has a second custom volume, `NAME-claude`, for claude's transcripts, memory
and login. The guest and each fork of its tree mount it at `/var/lib/ws/claude` as their device
`claude`, and no other guest sees it
([claude](../claude/README.md#shared-with-the-forks)).

The volume is `security.shifted`, as the guest and its forks each map ids of their own, and Incus
attaches a volume to instances of different maps only so. Its files stay root's on disk. It has
no size, so the pool bounds it, and no snapshot schedule. The device has no `dependent` key, so a
snapshot, a copy or a delete of an instance leaves the volume out. `ws ubuntu host guests remove
NAME` deletes it after the guest, and Incus refuses that while a fork still names it. A rerun then
removes the forks left, and the volume after them.
