# tailscale

The `tailscale` role puts a host on a tailnet, Tailscale's network of nodes under one policy. A
host is a node, tagged `tag:ws-host`, and a device of the tailnet reaches it from any network.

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
