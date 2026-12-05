# tailscale

The `tailscale` role puts a host on a tailnet, Tailscale's network of nodes under one policy. A
host is a node, tagged `tag:ws-host`, and a device of the tailnet reaches it from any network.

The role is a host's: mise's package, `tailscale`, and the two units of [its spec](units.toml.tmpl),
whose lines sit in `mise.host.toml` alone ([The frame](../frame/README.md)). A guest runs no
tailscaled.

| Unit | What it does |
| --- | --- |
| `state/tailscale-ufw` | Lets UDP 41641 in ([The port](#the-port)). |
| `state/tailscale-up` | Runs `ws ubuntu host tailscale up`, which joins the node ([The command](#the-command)). |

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

## The input

The OAuth client's secret is the host's input `WS_TAILSCALE_AUTHKEY`, which `mise.secrets.toml`
declares ([Secret inputs](../frame/README.md#secret-inputs)). It sits in the host's fnox profile,
and empty where the host has no client. The secrets task's run alone sets it. No file of mise's
holds it, and ws's own command reads it from the run's env. The runbook gives the steps by hand
([The tailnet](../../runbook.md#the-tailnet)).

The secret is the client's, `tskey-client-...`. It never expires, and the node that it joins
holds no key that expires, as a node under a tag has none. An auth key would last 90 days at most.
The client may create auth keys, with the tag `tag:ws-host`, which the policy's `tagOwners` names.

## The command

The unit `state/tailscale-up` runs `ws ubuntu host tailscale up` where `up --check` finds it due.
The unit is off without the key. The command says so and plans nothing in a run without the
secrets task, as CI's, and on a host that has no client yet.

The command reads the node by `tailscale status --json` and `tailscale debug prefs`. It runs
`tailscale up` where the node is logged out or holds no tag, and `tailscale set` where a joined
node's settings are others. The settings are the role's:

- `--netfilter-mode=off`: tailscaled adds no rule of its own to the host's netfilter.
- `--accept-dns=false`: the host keeps its resolver.
- `--accept-routes=false`: the host takes no route from a peer.
- `--auto-update=false`, by `set` alone: a new tailnet starts with auto-update on, and mise
  moves the package to the repository's latest.

`up` takes the key by `--auth-key=file:`, from `/run/ws-tailscale/authkey`, mode 0600 in a
directory of 0700, which it removes after, whether `up` fails or not. The file holds the key with
`?ephemeral=false&preauthorized=true`: an OAuth client's key makes an ephemeral node unless it says
not. No argument, line or error holds the key. `--reset` keeps the call whole, as `up` refuses
a call that omits a setting that the node holds.

## The policy

[policy.hujson](policy.hujson) is the tailnet's policy. ws never sends it: the maintainer pastes
it into the console's access controls ([The tailnet](../../runbook.md#the-tailnet)).

- `autogroup:admin` owns `tag:ws-host`, so an admin may make the OAuth client that joins a host
  under the tag.
- One grant lets `autogroup:member` reach each port of a host. SSH stays sshd's, by key.
- A host reaches nothing. No rule has a tag as its source. `acls` is an empty list, so that the
  allow-all default of a policy with no `acls` does not apply.
- `cache-network-maps` is on for the tag, where the tailnet's plan grants it. A host then keeps
  its network map while the control server is down.

The policy holds no account, as the file is public.
