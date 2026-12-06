# tailscale

The `tailscale` role puts a host on a tailnet, Tailscale's network of nodes under one policy. A
host is a node, tagged `tag:ws-host`, and a device of the tailnet reaches it from any network.

The role is a host's: mise's package, `tailscale`, its firewall rule, and the unit
`state/tailscale-up` of [its spec](units.toml.tmpl), whose line sits in `mise.host.toml` alone
([The frame](../frame/README.md)). The unit runs `ws ubuntu host tailscale up`, which joins the node
([The command](#the-command)). A guest runs no tailscaled.

## The package

The package comes from Tailscale's own apt repository, `pkgs.tailscale.com`. mise takes its key
only where the key's primary fingerprint is the one that `mise.host.toml` pins, so that a changed
key fails the run. The package's postinst enables and starts `tailscaled`, which runs logged out.
mise's service line keeps it running.

mise upgrades no package once installed, and the role pins no version. So unattended-upgrades moves
it: [files/52unattended-upgrades-tailscale](files/52unattended-upgrades-tailscale) goes to
`/etc/apt/apt.conf.d/` and allows the repository's origin, `Tailscale`, so each release installs
within a day, as [git's](../base/README.md#git) does. The repository's Release file names that
origin, and a suite for each release's codename, which the pattern takes as the machine's.

## The port

`tailscaled` listens on UDP 41641, by `/etc/default/tailscaled`. The rule `tailscale` of mise's
firewall, in `mise.host.toml`, lets it in from any address, so that a device reaches the host
directly where a NAT allows it. The rule sets no scalar: the backend and the defaults are
[security's](../security/README.md#the-hosts-firewall), and mise merges rules by name. A device
behind a NAT that blocks it reaches the host through Tailscale's relays. Where a home router sends
the port on to the host, such a device reaches it directly too
([The tailnet](../../runbook.md#the-tailnet)). On the Mac, `ws macos servers` then shows the
host's link as `direct`. TCP 22 stays open to any address, as the
[host's firewall](../security/README.md#the-hosts-firewall) says.

The rule has two costs. Its comment in ufw is mise's, `mise:tailscale`. And mise keeps a rule that
leaves the config, so removing this one takes `state = "absent"` first.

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
- `--snat-subnet-routes=false`: the node masquerades no route that it serves, so a guest sees the
  tailnet address of the device that reached it ([The routes](#the-routes)).
- `--advertise-routes=10.99.H.0/24`, where `WS_SLOT` is H: the node offers the host's slot. Without
  `WS_SLOT` the flag is empty, which takes a route away.
- `--auto-update=false`, by `set` alone: a new tailnet starts with auto-update on, so the tailnet's
  console, not the host's config, would decide when the package changes. unattended-upgrades moves
  it ([The package](#the-package)).

`up` takes the key by `--auth-key=file:`, from `/run/ws-tailscale/authkey`, mode 0600 in a
directory of 0700, which it removes after, whether `up` fails or not. The file holds the key with
`?ephemeral=false&preauthorized=true`: an OAuth client's key makes an ephemeral node unless it says
not. No argument, line or error holds the key. `--reset` keeps the call whole, as `up` refuses
a call that omits a setting that the node holds.

## The routes

A host with `WS_SLOT` advertises its slot's `10.99.H.0/24` to the tailnet, and a device of the
tailnet reaches a guest at its address in it ([the guests' addresses](../incus/tailnet.md)). The
role keeps the route and the rest of the node's side:

- The node masquerades nothing. `--netfilter-mode=off` leaves tailscaled no rule to masquerade
  with, so the flag only says it. Replies go back by the route that table 52
  holds for each peer's `100.x/32`, and the host's `ufw` lets the route in and out
  ([incus](../incus/README.md)).
- The policy approves the route by itself, for the range of every slot. A host that advertised
  before the policy held the approval waits for the console's click, or advertises again.
- The host forwards IPv4, which Incus's bridge turns on. tailscaled sets no sysctl.
- tailscaled clamps no MSS, in any mode, and ws clamps none. A trial in a namespace put `tailscale0`
  at 1280 and the bridge at 1500. A guest's 200000 bytes reached a device at 1280, and one at 1500,
  by the kernel's path MTU discovery. Only Incus's ACL for the ICMP error is untried.

## The policy

[policy.hujson](policy.hujson) is the tailnet's policy. ws never sends it: the maintainer pastes
it into the console's access controls ([The tailnet](../../runbook.md#the-tailnet)).

- `autogroup:admin` owns `tag:ws-host`, so an admin may make the OAuth client that joins a host
  under the tag.
- One grant lets `autogroup:member` reach each port of a host, and each address of the slots'
  range, `10.99.0.0/20`. SSH stays sshd's, by key.
- `autoApprovers` approves that range for `tag:ws-host`, so a host's slot needs no click. No exit
  node is approved.
- A host reaches nothing. No rule has a tag as its source. `acls` is an empty list, so that the
  allow-all default of a policy with no `acls` does not apply.
- `cache-network-maps` is on for the tag, where the tailnet's plan grants it. A host then keeps
  its network map while the control server is down.

The policy holds no account, as the file is public.
