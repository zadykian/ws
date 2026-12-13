# A guest's fstab holds no entry: Incus mounts its disks, the root before the boot. The cloud
# image's line for / would have systemd-remount-fs remount the root, which a container may not.
