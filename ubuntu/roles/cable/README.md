# cable

The `cable` role sets up the host's end of a cable to the Mac: a fixed address on one port, from a
netplan file of its own. The Mac then reaches the host over a link of its own, outside the router.

## Use

1. Plug the Mac's dock into a port of the host.
2. Name that port in `/etc/ws/values.yml` on the host, as `ip link` names it:

   ```yaml
   ---
   WS_CABLE_INTERFACE: enp5s0
   ```

3. Run `ws ubuntu host setup`.
4. Set up the Mac's end, as [The cable](../../../macos/README.md#the-cable) says.

An empty `WS_CABLE_INTERFACE`, the default, removes the file and the address. A host without the
port, as a cloud VM, keeps neither.

## Limits

- The run stops where the port looks like an uplink: it carries a default route, or holds a DHCP
  lease outside the cable's subnet. The file would turn DHCP off there and cut the host off.
- The run stops where netplan's files would hand the port to another entry: a `match:` or a name
  of another entry that fits the port. A `match:` on the port's own entry must name its MAC address,
  or a name without a glob.
- The cable needs systemd-networkd. The run stops where netplan hands the port to NetworkManager,
  as on Ubuntu Desktop.
- A networkd file of another source, in `/etc/systemd/network`, goes unchecked.
- A reload sets up every link that netplan names again, the uplink too. The uplink keeps its
  address, as networkd asks its DHCP server for the same lease.
- A reload puts in force the cable's file alone. An edit of another netplan file waits for
  `netplan apply`.
- ufw lets SSH in on any interface, so sshd takes every login that a key opens over the cable too
  ([The host's firewall](../security/README.md#the-hosts-firewall)). avahi answers on the port, so
  the Mac finds the host at `NAME.local` with the router off
  ([The host's name](../base/README.md#the-hosts-name)).

## See also

- `ws ubuntu host cable --help`: the checks that the role's units run.
- [The frame](../frame/README.md): how a role's mise files and units run.
