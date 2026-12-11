# The VPN's guest

One guest of a host may reach the VPN's networks, the host's `WS_IKEWARD_FLOORS`, by
`WS_IKEWARD_VIA_HOST` in its own file on the host. ikeward's page says which values it takes and
what the host's load refuses ([The guests](../ikeward/README.md#the-guests)). This page says what
the incus role gives that guest.

## Its ACL

That guest's NIC takes `ws-egress-vpn,ws-ingress` in place of `ws-egress,ws-ingress`, and both
defaults stay at drop. `ws-egress-vpn` drops what `ws-egress` drops less the floors: ws computes the
private ranges less the floors as prefixes. Incus puts every drop of an ACL before its allows, so
an allow of a floor beside a drop of `10.0.0.0/8` would never match. A floor of `10.20.0.0/16`
gives `10.0.0.0/12`, `10.16.0.0/14`, `10.21.0.0/16`, `10.22.0.0/15`, `10.24.0.0/13`, `10.32.0.0/11`,
`10.64.0.0/10` and `10.128.0.0/9`. A floor that is a range whole, as `172.16.0.0/12`, takes it out.
The host's own addresses in a floor stay dropped, each as a `/32`. `state/incus-acl` makes the ACL
on every host, and with no profile it drops what `ws-egress` does.

## The way out

Ahead of its drop out `ikeward0`, `ws_guest_out` accepts what leaves by `ikeward0` from an address
of the set `vpn4`, as it comes in by the bridge. The file fills the set with that guest's address.
The fork service adds each running fork whose root ancestor is that guest, at any depth. A fork has
its parent's egress whole, `ws-egress-vpn` too, and `owned4` keeps each to its own address. An
accept ends this chain alone, so ufw still decides, and the bridge's route rule passes the guest
([ufw](README.md#ufw)). Any other packet from the bridge to a floor drops, so a LAN inside a floor
stays shut. Every other forward out `ikeward0` still drops.

That drop names no guest, as a NIC keeps its ACL until `state/incus-guests`, long after
`service/incus-sources` reloads the table. So a guest that was private keeps `ws-egress-vpn` for a
while, and its packet to a LAN inside a floor drops all the same. The guest made private reaches a
floor by `ikeward0` once the table reloads, where its old `ws-egress` passes it.

ikeward's rules look up the main table, then its table 220, which routes each range that the VPN
grants through `ikeward0`, above the floors' unreachable routes. So while the VPN is down, a
packet to a floor fails with "No route to host", and none leaves by the uplink. ikeward's NAT gives
what leaves by `ikeward0` the address that the VPN assigned.
