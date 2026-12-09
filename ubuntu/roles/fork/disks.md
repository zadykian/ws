# A fork's disks

Where the [fork service](README.md) mounts a fork's root on the host, and how each ancestor of the
fork reads it.

## A fork's disk on the host

Each fork has a directory, `/var/lib/ws/forks/NAME`, with an empty `rootfs` in it.
`/var/lib/ws/forks` is root's and `0700`. The service mounts the fork's root dataset,
`ws/containers/NAME`, there only while an ancestor binds it. Incus sets a dataset's `mountpoint`
each time it mounts a volume, as at a start or an edit of a stopped instance. ZFS then takes
another mount of that dataset down. So no mount of the service's would last, and it takes its own
down once the bind is over. ZFS refuses a second mount of a dataset whose read-only flag differs
from Incus's own. So the dataset mounts read-write, and a bind remount makes the mount point
read-only, `nosuid` and `nodev`. The unit holds no mount namespace of its own, so its mounts are
the host's, which Incus binds. A removal takes a mount that stayed, then the directory, before
Incus deletes the dataset. The parts' reconcile makes a lost directory again and takes down a mount
that a crash left. It removes the mount and directory of a fork that is gone.

## A fork's disk in its ancestors

Each ancestor of a fork, and no other instance, holds a disk device `fork-N`, N the fork's id less
900000. Its source is the directory's `rootfs`, and its keys `path=/forks/NAME`, `readonly=true` and
`shift=true`. So `main` reads `/forks/main-3` and `/forks/main-3-1`, and its root owns their
files, as the fork's root does. A write there fails. The create adds the device to each ancestor,
running or stopped. Its copy takes the parent's devices, so it drops those of the parent's forks
first: a fork sees nothing of its parent's or a sibling's.

The view is live: a reader may meet a file half-written. Git's fetch from such a path is safe, as
git writes an object whole before it names it. Git also restricts the options and hooks that its
server side, upload-pack, runs. Any other git command in a fork's repository there, as `git status`
or `git diff`, runs that repository's config, as `core.fsmonitor`, as the ancestor's root, which
owns the files. So an ancestor fetches a fork's branch, and diffs it in a repository of its own. It
shows the root alone, not the fork's Docker volume, and a stopped fork as a running one. A running
instance binds a disk's source as it takes the device, and keeps that bind once the host's mount is
gone. An instance that starts binds the host's empty `rootfs`, as no mount is there. So as Incus
reports a start, any instance's, the service reads that instance's mounts, `/proc/PID/mountinfo`.
Where they hold no mount of a fork's dataset at `/forks/NAME`, it mounts the root and adds that
device again. The parts' reconcile does so too, as after a boot. It adds a missing device, and
removes each `fork-N` of a fork that is gone from ws's instances. It keeps a gone fork's directory
while a device of it stays, as a stopped ancestor's start fails on a missing source. A host run
edits a guest's devices whole, from its plan's read, so it may undo a device that the service
changed since. The run's `forks reload --check` then fails, and its reload mends the devices. A
removal takes the devices first, as a bind in an ancestor keeps the dataset busy. No reconcile
mounts a fork again or adds its device while its removal is in flight.
