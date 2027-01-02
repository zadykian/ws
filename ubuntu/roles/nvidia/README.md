# nvidia

The `nvidia` role gives a host with an NVIDIA card the headless driver from Ubuntu's archive, so
that [ws-fans](../fans/README.md) reads the GPU's temperature by `nvidia-smi`. A guest that you
switch on takes the card's userspace, to run on the host's card. On Linux 7.0, nouveau reads no
temperature from the RTX 5080's GB203, and NVIDIA drives it by its open modules alone.

## Use

A host with an NVIDIA display device takes the driver with no value. A cloud VM is a host, so with
a GPU it takes the driver too.

### A guest's card

1. Set the switch, off by default, in the guest's own values, `/etc/ws/guests/NAME/values.yml`
   on the host ([incus](../incus/README.md#the-guests)):

   ```yaml
   WS_NVIDIA_GPU_ENABLED: true
   ```

2. Run `ws ubuntu host setup`. The host gives the guest the card
   ([A guest's instance](../incus/README.md#a-guests-instance)). The guest's setup installs the
   userspace at the version of the host's module, pinned against an upgrade.

### The check

The role adds `gpu` to `ws ubuntu host doctor`, whose verdict the bot hears
([The checks](../doctor/README.md#the-checks)). It runs `ws ubuntu host nvidia check`, which passes
where `nvidia-smi` exits 0 within 20 seconds, as a driver that hangs can hold it for good. While a
new driver waits for its reboot, it fails and names the reboot. So each driver that waits past an
hourly run sends one failure and one recovery. A host without the card passes with a note.

The command takes the driver's module, package and `when` from the unit `state/nvidia-reboot` of
the host's specs, so the check follows a new branch of the driver. Values (`/etc/ws/values.yml`) or
specs that do not load fail the check, on a host without the card too, with the load's error.

Where the kernel runs no driver though the host has rebooted since the install, another reboot mends
nothing: `modprobe nvidia` and `journalctl -k` say why it did not load. Where `nvidia-smi` hangs,
`journalctl -k` holds the driver's error, and a reboot ends the hang.

## Limits

- A new driver loads at the next reboot. Until then, each run warns that a reboot is due, the
  doctor's check `gpu` fails, `nvidia-smi` fails, and ws-fans reads no GPU. An upgrade of the
  driver, which unattended upgrades make, leaves the same until the next reboot.
- After the host's reboot, run the guest's setup again, so that its userspace follows the new
  module. A version that the archive has dropped fails the guest's install, until the host's
  upgrade and reboot mend it.
- Several guests may hold the card at once, time-sliced and with no memory isolation between them.
- Where the host loads no module, a guest's plan with the switch on fails: the card cannot reach
  it.
- The role takes the kernel's modules at the version of each installed `linux-image-generic*`
  flavor, and fails where none of the four is installed.
- Incus waits up to about two minutes at boot for the device nodes, and starts without them where
  the card never shows.
- CUDA, NVIDIA's container toolkit and `nvidia.runtime` are not here.
- No setup checks that Ubuntu's archive still holds every package of the branch. CI's job `host`
  does, after a merge and each night. A host with the card fails its setup where it lacks a package
  that is gone.

## See also

- [doctor](../doctor/README.md), which runs the check `gpu` each hour.
- [fans](../fans/README.md), which reads the GPU's temperature.
- [incus](../incus/README.md), which gives a guest the card.
