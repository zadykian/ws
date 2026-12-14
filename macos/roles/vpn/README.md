# The VPN by macOS's own client

The Mac's backup way to the networks of a server's IKEv2 VPN, for when the host or the tailnet is
down. It installs a configuration profile for macOS's own IKEv2 client, built from the VPN's keys
in the server's secrets. The role has no units: setup installs nothing for it.

## The profile

ws builds a System profile, `ws.vpn.NAME`, NAME the server's name on the Mac. A second install
replaces it by that identifier. It holds three payloads:

- the VPN, named `ws NAME` in the menu bar: the `.sswan`'s `remote.addr`, and its `remote.id` and
  `local.id` where it gives them, else the address and the client certificate's name. It proposes
  AES-256-GCM with group 19, which the server takes. Its DNS sends the names of
  `WS_IKEWARD_DOMAINS` to `WS_IKEWARD_DNS` ([the VPN's keys](../../values/README.md#the-vpns-keys));
- the client's key and certificate, in a new `.p12` under a one-time password;
- the CA that signed the client's certificate, from the `.p12` or the `.sswan`'s `remote.cert`, as
  a trusted root.

## Limits

- The profile sets `EnforceRoutes`, so that the VPN's routes win over a LAN's. It holds no floor:
  while the tunnel is down, the VPN's ranges take the default route.
- The switch is by hand, with no on-demand rule, as the Mac and the server share one certificate.
- The `.p12` inside is 3DES's, which Apple's import takes. Its password is random, and never the
  real one: macOS keeps a stored profile obfuscated, not encrypted.
- The CA becomes a root that the Mac trusts for every use.

## See also

- [ikeward on the host](../../../ubuntu/roles/ikeward/README.md), whose VPN profile gives the keys.
