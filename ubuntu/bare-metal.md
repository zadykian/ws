# A bare-metal server

What a server of your own hardware needs at the machine and at home: its firmware, the installer's
stick, the drive to erase, its network and its first reboot.
[The README's steps](../README.md#a-new-server) say when to take each, and hold the install itself.

## Use

### Before the install

1. In the firmware's settings, turn the TPM on, which a board may call fTPM, PTT or a security
   device. A later change of it loses the host's keys
   ([The keys' reset](runbook.md#the-keys-reset)).
2. There too, set the machine to power on after a power cut. A board may call it Restore on AC Power
   Loss, whose value is then Power On.
3. On the Mac, fetch Ubuntu Server 26.04.1, and check it against the SHA-256 that ws pins:

   ```sh
   curl -fLO https://releases.ubuntu.com/26.04/ubuntu-26.04.1-live-server-amd64.iso
   curl -fsSL https://raw.githubusercontent.com/zadykian/ws/main/internal/iso/ubuntu.sha256 |
       shasum -a 256 -c
   ```

   It must print the file's name and `OK`. On `FAILED`, delete the file and fetch it again.
4. Write it to a USB stick, apart from the one named `CIDATA`. `diskutil list external physical`
   prints each stick: find yours by its size, and put its number in place of N. `dd` erases that disk
   whole:

   ```sh
   diskutil unmountDisk /dev/diskN
   sudo /bin/dd if=ubuntu-26.04.1-live-server-amd64.iso of=/dev/rdiskN bs=4m
   diskutil eject /dev/diskN
   ```

   macOS may say that it cannot read the disk: choose Eject.
5. Write down ws's drive, by [the next section](#the-drive).

### The drive

The installer erases one drive whole, so know ws's by its model, serial and size, never by a name
such as `nvme0n1`, which may move at a boot.

1. On the machine, in the system that it runs now, or in the installer's shell, run
   `lsblk -o NAME,MODEL,SERIAL,SIZE`. At any screen of the installer, Ctrl-Z opens the shell, and
   `exit` goes back. Write down the three of ws's drive. Where two drives share a model, the serial
   alone tells them apart.
2. In the same shell, `ls /dev/tpmrm0` must print that path. Where it finds no such file, the TPM is
   off: turn it on in the firmware first.
3. At the storage screen, the row of a drive under "Use an entire disk" holds its model and serial,
   joined by `_`. Pick the one that you wrote down.
4. At the next screen, open the drive's menu and choose Info, which shows its vendor, model, serial
   and size apart. Where one differs, go back. Nothing is erased until you confirm.

Leave "Encrypt the LVM group with LUKS" off, as by default. An encrypted host waits for a password at
its console at each boot, and ws's host reboots by itself at night, and after a power cut.

### The Wi-Fi

A host on Wi-Fi joins at the installer's network screen, as WPA2 or WPA2/WPA3 mixed. ws keeps no
Wi-Fi password: a new one is an edit of `/etc/netplan/00-installer-config.yaml` and
`netplan apply`, at the console ([wifi](roles/wifi/README.md)). A wired port serves too where it
got an address at the install, as the installer writes no entry for any other.

### The router

Before enroll, a home host's router takes these rules by hand, on RouterOS 7. PUBLIC and PORT are
`WS_PUBLIC_ADDRESS` and `WS_PUBLIC_SSH_PORT`, HOST and ADDRESS the host's lease, LAN its subnet:

```routeros
/ip dhcp-server lease make-static [find host-name=HOST]
/ip firewall nat add chain=dstnat dst-address=PUBLIC protocol=tcp dst-port=PORT \
    action=dst-nat to-addresses=ADDRESS to-ports=22
/ip firewall nat add chain=srcnat src-address=LAN dst-address=ADDRESS protocol=tcp dst-port=22 \
    action=masquerade
/ip firewall nat add chain=dstnat in-interface-list=WAN protocol=udp dst-port=41641 \
    action=dst-nat to-addresses=ADDRESS to-ports=41641
```

- The TCP rule names PUBLIC, not the WAN, so the Mac at home takes it too, and not the router's own
  sshd. The masquerade sends the host's replies back through the router.
- UDP 41641 spares a device behind a hard NAT the relays
  ([The port](roles/tailscale/README.md#the-port)). Or let tailscaled ask for it, as can any device
  of the LAN: `/ip nat-pmp set enabled=yes`, and add `ether1` as `external`, `bridge` as
  `internal`, by `/ip nat-pmp interfaces add`.

The rules outlive the host. A removal deletes them and the static lease, and a move points them at
the new lease:

```routeros
/ip firewall nat remove [find dst-address=PUBLIC dst-port=PORT]
/ip firewall nat remove [find dst-address=ADDRESS dst-port=22 action=masquerade]
/ip firewall nat remove [find dst-port=41641 to-addresses=ADDRESS]
```

### The first reboot

NVIDIA's driver and the fans' key wait for a reboot, and nobody has seen this host come back yet. Take
it at the console, before the host holds any work:

1. Where the setup said that the kernel refused `nct6687`, run
   `mokutil --import /var/lib/shim-signed/mok/MOK.der` as root on the host. It asks for a password of
   your own, which the next step alone takes ([Secure Boot](roles/fans/README.md#secure-boot)).
2. Run `reboot` there. After step 1, the console first shows the MOK manager, for a few seconds:
   press a key, then choose Enroll MOK, Continue and Yes, and type the password. Where it passed by,
   take step 1 again.
3. On the Mac, run `ssh -O exit host.NAME`, which ends the connection that the reboot cut, then
   `ssh host.NAME`, which must log in within a few minutes. Else read the console.
4. As root on the host, `ws ubuntu host setup --plan` must exit 0. Where it exits 2, it names what
   differs: run `ws ubuntu host setup`, then plan again.
5. `ws ubuntu host doctor` must exit 0. A guest may still boot in the first minutes, so run it again
   before you follow a check that fails by its hint
   ([Reading a fail](roles/doctor/README.md#reading-a-fail)).
6. On a host with an NVIDIA card, `nvidia-smi` must print the card. Where it fails,
   `journalctl -k` says why the driver did not load ([The check](roles/nvidia/README.md#the-check)).
7. To give a guest the card, which none takes by default, set `WS_NVIDIA_GPU: true` in the guest's
   values now, and run `ws ubuntu host setup` ([A guest's card](roles/nvidia/README.md#a-guests-card)).
   A guest that has it on takes `ws ubuntu host guests setup GUEST` after each reboot into a new
   driver, as its userspace follows the host's module.
8. Pull the plug once, and put it back. The machine must start with no hand on it, and
   `ssh host.NAME` log in. Where it stays off, step 2 of
   [Before the install](#before-the-install) is not set. Then take steps 4 and 5 again.

## Limits

- The steps are those of an x86_64 machine, as ws pins no other installer.
- A host of your own whose firmware has no TPM keeps its keys by a key on its own drive
  ([sshagent](roles/sshagent/README.md)).

## See also

- [The server's runbook](runbook.md), for a host's later tasks
- [The metal job](../.github/workflows/README.md#the-metal-job), which boots this installer in QEMU
