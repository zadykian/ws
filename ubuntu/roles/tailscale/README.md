# tailscale

The `tailscale` role puts a host on a tailnet, Tailscale's network of nodes under one policy. A
host is a node, tagged `tag:ws-host`, and a device of the tailnet reaches it from any network.

The role is a host's: mise's package, `tailscale`, and the unit of [its spec](units.toml.tmpl),
whose line sits in `mise.host.toml` alone ([The frame](../frame/README.md)). A guest runs no
tailscaled.

| Unit | What it does |
| --- | --- |
| `state/tailscale-ufw` | Lets UDP 41641 in ([The port](#the-port)). |

## The package

The package comes from Tailscale's own apt repository, `pkgs.tailscale.com`. mise takes its key
only where the key's primary fingerprint is the one that `mise.host.toml` pins, so that a changed
key fails the run. The package's postinst enables and starts `tailscaled`, which runs logged out.
mise's service line keeps it running.

## The port

`tailscaled` listens on UDP 41641, by `/etc/default/tailscaled`. The unit lets it in from any
address, so that a device reaches the host directly where a NAT allows it. A device behind a NAT
that blocks it reaches the host through Tailscale's relays. TCP 22 stays open to any address, as
the [host's firewall](../security/README.md#the-hosts-firewall) says.

## The policy

[policy.hujson](policy.hujson) is the tailnet's policy. ws never sends it: the maintainer pastes
it into the console's access controls ([the runbook](../../runbook.md)).

- `autogroup:admin` owns `tag:ws-host`, so an admin may make the OAuth client that joins a host
  under the tag.
- One grant lets `autogroup:member` reach each port of a host. SSH stays sshd's, by key.
- A host reaches nothing. No rule has a tag as its source. `acls` is an empty list, so that the
  allow-all default of a policy with no `acls` does not apply.
- `cache-network-maps` is on for the tag, where the tailnet's plan grants it. A host then keeps
  its network map while the control server is down.

The policy holds no account, as the file is public.
