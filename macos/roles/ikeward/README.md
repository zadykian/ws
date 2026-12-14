# ikeward on the Mac

ikeward is the Mac's way to the networks of a server's IKEv2 VPN, from that server's profile. This
role installs strongSwan and ikeward's binary, and starts nothing. The commands of
`ws macos ikeward` set the VPN up and switch it, by hand.

## Use

### The install

1. Write [the VPN's keys](../../values/README.md#the-vpns-keys) in the server's file.
2. Run `ws macos setup`, which installs strongSwan and ikeward.
3. Plug the Nano in, and run `ws macos ikeward install` as yourself. It decrypts the profile from
   the server's secrets, with three touches of the Nano, and installs it.

### The switch

- Run `ws macos ikeward on` and `ws macos ikeward off`.
- Where the VPN seems silent, run `ws macos ikeward status`: nothing of ws watches it.
- After a change of `WS_IKEWARD_FLOORS`, run `off`, then `install`, then `on`.

### The uninstall

Run `ws macos ikeward uninstall`, which turns the VPN off and takes the profile off the Mac. Where
it fails, run it again. The binary and strongSwan stay, as setup installs them.

### A new release of ikeward

`make pins` bumps it with the lock ([The pins](../../../.tools/README.md#the-pins)). By hand:

1. Change the pin in [`mise.macos.toml`](mise.macos.toml).
2. In a copy of the tree, lock it:
   `MISE_ENV=macos MISE_LOCKED=0 mise -C macos lock --platform macos-arm64`. Under the tree's
   setting `locked`, `mise lock` leaves a new pin out.

The server pins its own ikeward, so a release for the Mac changes nothing there.

## Limits

- The binary is `/usr/local/sbin/ikeward`, in a directory of root's that the user cannot write, as
  root runs it. No `PATH` holds it, so name it in full.
- While the Mac's VPN is on, the server that holds the keys, and its guests, may lose the floors,
  as the two VPNs share the profile's address. Turn the Mac's VPN off where the server's is needed.
- macOS's VPN switch in the menu bar knows nothing of strongSwan.
- `install --dry-run` still decrypts, asks sudo and writes the profile's files: it reaches
  ikeward's own dry run.
- A crash in the install leaves root's two files of the profile in `/var/run`, on disk on macOS,
  until the next install. The password is never on disk.
- strongSwan takes the latest bottle, outside the SHA-256 rule
  ([The formulae](../devtools/README.md#the-formulae)).

### Root runs the user's files

ikeward starts Homebrew's charon, and runs swanctl, as root. Their files are the user's, under
`/opt/homebrew`, as Homebrew refuses root. A process of the user's that replaces one can become root
at the next `install` or `on`. The copy of mise's ikeward into `/usr/local/sbin` is such a path too.
This breaks the rule that root runs no file of the user's: a person's command alone runs them.

## See also

- [The Mac's checks](../../checks/README.md): trials 12 to 14 try the switch on a real Mac.
- [ikeward](https://github.com/zadykian/ikeward).
