# The tailnet and the guests

This page of the [incus](README.md) role says how a device of the tailnet reaches a host's guests.
The [tailscale](../tailscale/README.md#the-routes) role joins the host and advertises the route. This role gives
each guest an address in it.

## The host's slot

`WS_SLOT` in the host's file, 0 to 15, is the host's slot H. The host advertises its subnet,
`10.99.H.0/24`, to the tailnet ([tailscale](../tailscale/README.md)). A host with guests
needs the key. The load fails and names it where the key is missing. H differs from the slot of
`WS_TUNNEL_ADDRESS`, wg0's, and from the slot of each guest's own tunnel. Two hosts of one tailnet
take two slots, which the maintainer keeps apart by hand.

## A guest's address in it

Guest G holds `10.99.H.G`, G the last byte of its address on the bridge. The values refuse a last
byte of 0 or 255, and two guests with one, as a bridge wider than a /24 allows. The address is a
second route on the guest's NIC, beside the tunnel's `10.99.N.1/32`, and a second address of its
`eth0`, in the seed. So a new guest or a fork needs no new route on the host: the /24 is advertised
whole. Until the tunnel goes, the guest keeps both.

The seed is the create's alone. So the plan refuses a guest that Incus holds with a seed that lacks
the address, as it refuses one whose tunnel slot changed
([A guest's instance](README.md#a-guests-instance)). The table of sources owns the address as the
guest's, so a reply leaves from it.

## What reaches it

The tailnet's packets arrive on `tailscale0`, with their own source, as `--snat-subnet-routes=false`
leaves the packet alone. The unit `state/incus-ufw` routes `tailscale0` out `incusbr0`. A rule for an
interface that is not up yet is no fault, and it stays idle where no node joined. A guest's replies
leave by tailscaled's table 52.

`ws-ingress` allows `100.64.0.0/10` to each guest's address on the bridge and its address in the
slot. It allows the host's bridge address to the same two, on TCP 22 alone, for an ssh jump through
the host. Each NIC drops the rest. The table of sources drops what Docker's bridges forward into
`incusbr0`, as Docker masquerades a container as the bridge's address
([the table](README.md#the-table-of-sources)).

The egress ACL drops `100.64.0.0/10`, so a guest starts no connection to a device. The ACL tracks a
connection, so the guest's replies pass. CI's `host` job shows it for the host's ssh to a guest, and
only a real tailnet shows it for a device's.

## The guests' names

`/etc/hosts` on the host names each guest `GUEST.HOST` at its address in the host's slot, HOST being
`/etc/hostname`. So `ssh GUEST.HOST` finds the guest, and a jump through the host reaches it. The
unit `file/incus-hosts` writes the file whole, with the stock lines of localhost and IPv6, and keeps
the old file beside it. It fails where `/etc/hostname` is empty. A run that adds or removes a guest
changes the names.

cloud-init writes `/etc/hosts` again at each boot, from its template, where user data or vendor data
asks it to. A setting in `/etc/cloud/cloud.cfg.d` loses to both, so none turns that write off. So
the unit `file/incus-cloud-hosts` writes the same file to `/etc/cloud/templates/hosts.debian.tmpl`,
where the machine has that directory, and keeps the old one beside it. Whichever asks, the boot
writes the same names. Both units run where `WS_SLOT` is set, and before the guests launch.
