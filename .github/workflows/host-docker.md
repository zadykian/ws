# The Docker volume case

[docker-volume-checks.sh](../docker-volume-checks.sh) runs the host job's case of `ci`'s Docker
volume ([the volume](../../ubuntu/roles/incus/storage.md#the-docker-volume)), as root on the host,
after [host-checks.sh](../host-checks.sh) finds `ci` running. The runner's pool is 48 GiB, and `ci`
holds `docker: 8GiB` beside its disk of 24 GiB, which the pool reserves whole. What the pool
holds outside its reservations, `ci`'s and the registries' ([host-registry](host-registry.md)),
takes `ci`'s snapshot.

- `ci`'s device `docker` has the source `ci-docker` and the path `/var/lib/docker`.
- The volume's dataset, `ws/custom/default_ci-docker`, holds `refquota` and `refreservation` of
  8 GiB, and `/var/lib/docker` in `ci` is a mount point.
- A container of the pinned image runs in `ci`, and the image's blobs are then under
  `/var/lib/docker/containerd`, in containerd's store on the volume
  ([Where the data lives](../../ubuntu/roles/docker/README.md#where-the-data-lives)).
- After `incus snapshot create`, `ws/containers/ci` has a snapshot and the volume has none, by
  Incus's list and by ZFS's. The case deletes the snapshot.

The case proves two facts that no source settles. One is containerd's overlay on a ZFS volume in an
unprivileged guest. The other is the volume's IDs, with no `security.shifted` on its volume.
