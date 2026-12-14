# The VPN by macOS's own client

The Mac's backup way to the networks of the fleet's IKEv2 VPN, for when the host or the tailnet is
down. It installs a configuration profile for macOS's own IKEv2 client, built from the VPN's values
in the shared secrets, which every host's VPN takes too. The role has no units: setup installs
nothing for it.

## Use

### The install

1. Set the VPN's values in the shared secrets, as
   [the host's VPN](../../../ubuntu/roles/ikeward/README.md#the-profiles-inputs) says.
2. Plug the Nano in, and run `ws macos vpn install` as yourself, in the Mac's Terminal. It reads
   five values from the shared secrets, with a touch of the Nano for each, and opens the profile it
   builds, which System Settings takes. No server takes part. It refuses where the Mac's own
   file sets `WS_VPN: false` ([The Mac's own file](../../values/README.md#the-macs-own-file)).
3. In System Settings › General › Device Management, open the profile and press Install. macOS
   asks your password, then the one-time password that install printed.

install waits five minutes at most for the profile to show, and removes its file on every return.
Where the profile stands already, the list cannot tell the new one: press Return once System
Settings shows it installed again.

### The switch

- Run `ws macos vpn on` and `ws macos vpn off`, or switch `ws VPN` in the menu bar. Neither asks
  a password. on waits 30 seconds at most for the VPN to connect, and turns it off again where it
  does not.
- `ws macos vpn status` exits 0 where the VPN is on, 5 where off or where no profile stands, and 1
  while it connects or fails.
- on runs with Tailscale up or down: macOS decides which tunnel takes a route.

### The uninstall

Run `ws macos vpn uninstall`. It asks sudo where the profile stands, and nothing where none does.
`ws macos servers remove NAME` leaves the profile, as no server owns it.

## The profile

ws builds one System profile, `ws.vpn`. A second install replaces it by that identifier. It holds
three payloads:

- the VPN, named `ws VPN` in the menu bar: the `.sswan`'s `remote.addr`, and its `remote.id` and
  `local.id` where it gives them, else the address and the client certificate's name. It proposes
  AES-256-GCM with group 19, which the server takes. Its DNS sends the names of
  `WS_VPN_DOMAINS` to `WS_VPN_DNS`, a global unicast address;
- the client's key and certificate, in a new `.p12` under a one-time password;
- the CA that signed the client's certificate, from the `.p12` or the `.sswan`'s `remote.cert`, as
  a trusted root.

## Limits

- The profile sets `EnforceRoutes`, so that the VPN's routes win over a LAN's. It holds no floor:
  while the tunnel is down, the VPN's ranges take the default route.
- The switch is by hand, with no on-demand rule, as the Mac and the host that runs the VPN share
  one certificate.
- install reads the shared values alone: a host's profile that overrides one changes that host's
  VPN, not the Mac's.
- The `.p12` inside is 3DES's, which Apple's import takes. Its password is random, and never the
  real one: macOS keeps a stored profile obfuscated, not encrypted.
- The CA becomes a root that the Mac trusts for every use.
- install writes the profile in a directory of yours under `$TMPDIR`, as `open` takes a file. A
  crash leaves it there, with the key under the one-time password alone.
- ws reads whether a profile stands by `profiles list` and `scutil --nc list`, and switches it by
  `scutil --nc`, as the user. On a real Mac, whether scutil reaches a System profile's VPN stays
  unproved, as do the approval's prompts and the VPN beside Tailscale's tunnel.

## See also

- [The Mac's checks](../../checks/README.md#the-trials-of-the-vpns-client): trials 12 to 14 try
  the install and the switch on a real Mac.
- [ikeward on the host](../../../ubuntu/roles/ikeward/README.md), whose shared values the profile
  takes, and [the fleet's VPN](../../../ubuntu/roles/ikeward/README.md#the-fleets-vpn), its costs.
