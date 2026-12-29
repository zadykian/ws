# ikeward

The `ikeward` role keeps a host on an IKEv2 VPN with
[ikeward](https://github.com/zadykian/ikeward), from a client profile that hwdsl2's `ikev2setup.sh`
makes. One VPN serves a host. No guest holds its key or runs it. Every guest and fork, and the
tailnet's members, reach its networks through the host.

## Use

### The profile

1. Set `WS_VPN_ENABLED: true` in the `/etc/ws/values.yml` of the one host that runs the VPN.
2. Put the profile's inputs and the VPN's values in the shared values of the secrets, below.
3. Remove the profile's plain files, which hold the client's key.
4. On that host, run `ws ubuntu host setup --secrets`.

### The switch

`WS_VPN_ENABLED`, a key of the host's `/etc/ws/values.yml`
([Values](../../../README.md#running-it-again)), switches the VPN, and is `false` by default. The
fleet's one host that runs the VPN sets it, and runs the VPN where the secrets hold `WS_VPN_SSWAN`.
Any other host with the same secrets sets up nothing and says no error, as does one that sets it
where they hold no `WS_VPN_SSWAN`. Of the second, `ws macos servers enroll` says that the VPN is off.

```yaml
WS_VPN_ENABLED: true    # this host runs the fleet's VPN
```

The secrets task carries the switch to the runs without it: it writes `/etc/ws/vpn.yml`
([The VPN's values](#the-vpns-values)) only where `WS_VPN_ENABLED` is true and `WS_VPN_SSWAN` is
set, and removes it otherwise. A run turns the VPN on where `WS_VPN_ENABLED` is true and the file
stands. Without `WS_VPN_ENABLED: true`, the next run drops the relay, the ACL's opening of the
floors and the guests' resolver, and leaves a running VPN alone ([Limits](#limits)).

### The profile's inputs

The profile reaches the run as two of mise's secret inputs
([Secret inputs](../frame/README.md#secret-inputs)), which the host's secrets task alone loads
([The task](../secrets/README.md#the-task)):

| Input | What it holds |
| --- | --- |
| `WS_VPN_SSWAN` | The `.sswan`, whole. It holds the client's key, in `local.p12`. |
| `WS_VPN_PASSWORD` | The password of that `.p12`, empty where it has none. |

They are shared values of `fnox.toml`, which the fleet key opens on every host. In a clone of the
secrets' repository, run `fnox set NAME --provider age` for each, the value on standard input, and
land the change on its `main` by a pull request. A host's profile may override one.

A repository that holds the profile under the inputs' `WS_IKEWARD_` names takes each but the
`.p12` again under its `WS_VPN_` name, by hand, once, as ws never writes there. So does a host's
file that holds `WS_IKEWARD_DNS`, `WS_IKEWARD_DOMAINS` or `WS_IKEWARD_FLOORS`: the host refuses
those keys there, and `WS_VPN_DNS`, `WS_VPN_DOMAINS` and `WS_VPN_FLOORS`, and names the input that
takes each.

Remove the older names from the secrets' repository before the host's next run, the `.p12`'s too.
The task sets every secret in the run's env, and the run hides its inputs alone from the commands
it starts.

### The VPN's values

The VPN's resolver, domains and floors are three more shared inputs, set as the profile's are:

| Input | What it holds |
| --- | --- |
| `WS_VPN_DNS` | The remote network's resolver, an IPv4 address in a floor. |
| `WS_VPN_DOMAINS` | The domains whose names go to it alone, split by blanks. |
| `WS_VPN_FLOORS` | The IPv4 ranges kept off the uplink from boot on, split by blanks. |

Before the bootstrap, the secrets task runs `ws ubuntu host ikeward values`, which writes them to
`/etc/ws/vpn.yml`, root's alone, as the bootstrap's templates read them. It writes the file where
the switch is on ([The switch](#the-switch)), and removes it otherwise. A run without the task
keeps the file. Before the bootstrap starts, the command refuses a resolver outside every floor and
a value of the wrong form. It refuses a floor that overlaps the hosts' slots or the tailnet too.
The host's load reads the file and checks it again. No message quotes a value.

A client needs the resolver, a domain and a floor, as each guest's resolved takes the first two.
The resolver lies in a floor, as the guests and the tailnet reach the floors alone. ikeward's
[Set up](https://github.com/zadykian/ikeward/blob/main/README.md#set-up) says what each means.

### The fleet's VPN

The VPN's five inputs are shared values, so one client of the VPN's server serves the fleet. That
has three costs:

- Every host that holds the fleet key opens the client's key and its password.
- A removed host keeps what it opened. After `ws macos servers remove NAME`, make a new client at
  the VPN's server, revoke the old one, and set the inputs again
  ([After remove](../../../macos/roles/secrets/README.md#after-remove)).
- A client takes one address of the VPN's pool, so one host alone sets `WS_VPN_ENABLED: true`.
  Nothing keeps a second host that sets it from bringing the same client up.

### The guests

Every guest and fork of a host whose VPN is on reaches the VPN's networks, the host's
`WS_VPN_FLOORS` ([The VPN's floors](../incus/README.md#the-vpns-floors)), and resolves the
VPN's names. The host writes its `WS_VPN_DNS` and `WS_VPN_DOMAINS` into the copy of each
guest's file that it pushes, and refuses both keys in a guest's own file, whatever their values.
The guest sends the domains' names to the VPN's resolver, and every other name out eth0. A fork
keeps its guest's.
Each guest's git proxy dials the floors, so its git reaches a server of `WS_GIT_TOKENS` behind the
VPN ([Git's other servers](../gitproxy/README.md#gits-other-servers)).

No rule of ws's keeps a guest, a fork or a member from a service of the VPN's. The tailnet's
membership and each service's own token guard them. A guest still starts nothing on the tailnet, as
`ws-egress` drops its range ([The bridge's filters](../incus/README.md#the-bridges-filters)).

### The relay

A host whose VPN is on relays the VPN to the tailnet's members. It advertises its
`WS_VPN_FLOORS` beside its slot ([The routes](../tailscale/README.md#the-routes)), and forwards
what comes in on `tailscale0` out `ikeward0`. tailscaled lets in what the policy grants alone
([The policy](../tailscale/README.md#the-policy)). ikeward masquerades whatever leaves `ikeward0`,
so a member's packet reaches the VPN from the host's pool address, and tailscaled masquerades
nothing. A member's device, the Mac or the iPad, then reaches the VPN's networks and the guests
over Tailscale at once. The floors keep its packets off the uplink while the VPN is down, as they
keep the guest's.

No range or domain of the VPN's enters ws, so the console takes two steps by hand, once for a host
and again where its values change:

1. On the Machines page, approve each of the host's floors among its subnet routes, as the policy
   approves the slots alone. `ws ubuntu host tailscale check` names a floor still to approve.
2. On the DNS page, add a nameserver, Custom, at `WS_VPN_DNS`, restricted to each domain of
   `WS_VPN_DOMAINS`. A member's lookup of such a name then goes to the VPN's resolver through
   the host.

### The status

`ws ubuntu host ikeward status` runs `ikeward status` once and prints none of its standard
output. Where it fails, it prints the failure with ikeward's error output, and exits 1. A host
whose VPN is off passes with a note. The doctor's check `ikeward` runs it, and the check
`guests` fails a guest that holds the VPN ([doctor](../doctor/README.md)).

## Limits

- With the VPN off, each of the host's units says so and leaves the VPN untouched. The
  role never removes the VPN: ikeward's
  [Stop and uninstall](https://github.com/zadykian/ikeward/blob/main/README.md#stop-and-uninstall)
  says how. The VPN's server, and the profile that `ikev2setup.sh` makes there, are set up by hand.
- A run without the secrets task holds no profile: it installs no VPN and waits for none.
- A run installs again where ikeward's dry run finds a change: a new version, a new value, or a
  file of ikeward's edited by hand. It then waits about 2 minutes for `ikeward status` to pass.
- A plan runs the install's dry run too. Where the binary is still to download, the install shows
  as due.
- No rule of ws's names a forward out `ikeward0` but the floors' guard. The guests' ACL, ufw and
  Docker decide, so the host's containers reach the VPN too
  ([The guests' way out](../incus/README.md#the-guests-way-out)).

### The daemon's drop-ins

The VPN's daemon, `strongswan.service`, reads the profile's key and password, so its lines may
quote one. journald drops each of its lines that holds a token's shape, by the collector's
patterns ([The tokens' shapes](../otelcol/README.md#the-tokens-shapes)). A daemon already running
takes the filter as it next starts. ikeward's own lines are its command's, and keep no filter.

A second drop-in gives the daemon the OOM score -500, under the guests'
([incus](../incus/README.md#the-host-before-the-guests)). Both come before the install, so its
first start takes them, and no run restarts the VPN for them.

## See also

- ikeward's [README](https://github.com/zadykian/ikeward/blob/main/README.md) and
  [its page on the profile](https://github.com/zadykian/ikeward/blob/main/docs/profile.md).
- [The frame](../frame/README.md), and the help of `ws ubuntu host ikeward`.
