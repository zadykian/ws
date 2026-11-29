# ikeward

The `ikeward` role keeps a host on an IKEv2 VPN with
[ikeward](https://github.com/zadykian/ikeward), from a client profile that hwdsl2's `ikev2setup.sh`
makes. One VPN serves a host, and no guest holds its key or runs it
([The guests](#the-guests)). The role is five units of [its spec](units.toml.tmpl) on a host,
whose lines sit in `mise.host.toml`, and two on a guest, in `mise.guest.toml`
([The frame](../frame/README.md)). The check, the install and the wait stay
Go, as `ws ubuntu host ikeward check`, `install` and `wait`, which the units run.

| Unit | What it does |
| --- | --- |
| `guard/ikeward` | Runs `ikeward check`, which fails where the run's secrets hold no profile. |
| `binary/ikeward` | Keeps `/usr/local/sbin/ikeward` the pinned release's binary. |
| `file/ikeward-journal` | Writes a drop-in of `strongswan.service` that has journald drop a line with a token's shape ([The journal](#the-journal)). |
| `state/ikeward-install` | Runs `ikeward install` where `ikeward install --check` finds it due. |
| `state/ikeward-status` | Runs `ikeward wait` where `ikeward wait --check` finds it due. |
| `file/ikeward-link` | A guest's: eth0's route-only `.`, so that the VPN's resolver takes no other name, on the guest of `WS_PRIVATE_NETWORK` alone ([The guests](#the-guests)). |
| `file/ikeward-resolved` | A guest's: the VPN's resolver for its domains, on the same guest alone. |

Each host's unit is off without `WS_IKEWARD_PROFILE`, by `when = { set = ... }`
([when](../../../engine/core/kind/README.md#the-specs)), and says so in a line. The VPN then stays
untouched.

## The profile

ikeward reads two of the profile's files, `NAME.p12` and `NAME.sswan`, as
[its page on the profile](https://github.com/zadykian/ikeward/blob/v0.3.0/docs/profile.md) says.
They hold the client's key, so they stay out of this repository, in the host's fnox profile of
the secrets, `fnox.HOSTNAME.toml` ([The profile's inputs](#the-profiles-inputs)). The role's
variables go in the host's `/etc/ws/values.yml` ([Values](../../../README.md#running-it-again)),
and a guest's file refuses each as a key that no role of its knows:

```yaml
WS_IKEWARD_PROFILE: /root/vpn/vpnclient    # vpnclient.p12 and vpnclient.sswan
WS_IKEWARD_DNS: 10.20.0.53                 # the remote network's resolver
WS_IKEWARD_DOMAINS: [example.internal]     # the domains whose names go to it alone
WS_IKEWARD_FLOORS: [10.20.0.0/16]          # the ranges kept off the uplink from boot on
```

`WS_IKEWARD_PROFILE` is an absolute path, less the extension, that names the files `install` writes.
The values go to `ikeward install`'s flags: `--dns`, a `--domain` for each domain and a `--floor`
for each range. A profile needs the resolver and a domain: ws refuses a profile without them as it
reads the values, before anything changes. The floors may be left out.
ikeward's [Set up](https://github.com/zadykian/ikeward/blob/v0.3.0/README.md#set-up) says what each
means. `--probe` stays ikeward's default, the first domain. `--mobileconfig` is left out: ikeward
reads it only where neither of the other files holds the CA, which `ikev2setup.sh` always puts in
the `.p12`.

### The profile's inputs

The profile is three of mise's secret inputs, which `mise.keeper.toml` declares
([Secret inputs](../frame/README.md#secret-inputs)). The host's secrets task alone loads them, under
the env `keeper` ([On a host](../secrets/README.md#on-a-host)). mise writes no file of them: the
task's fnox sets them in the run's env, and ws's `ikeward check` and `install` read them there. A run
state keeps them for ws's own commands alone, so ikeward's files rest nowhere but in ikeward's own
install.

| Input | What it holds |
| --- | --- |
| `WS_IKEWARD_P12` | The `.p12` in base64, as `base64 <vpnclient.p12` prints it, its lines wrapped or not. |
| `WS_IKEWARD_SSWAN` | The `.sswan`, whole. |
| `WS_IKEWARD_PASSWORD` | The `.p12`'s password, empty where it has none. |

The profile is one host's. So its values go in the host's own fnox file, `fnox.HOSTNAME.toml`,
by `fnox -P HOSTNAME set NAME --provider host`, the value on standard input. That runs in a clone
of the secrets repository, whose `main` takes the change by a pull request. `ws macos secrets
init` declares the three empty in the shared `fnox.toml`, and the host's fnox profile wins over it
under `-P HOSTNAME` ([The task](../secrets/README.md#the-task)). Then remove the plain files, which
hold the client's key, and run `ws ubuntu host setup --secrets`.

- A run of the task sets the three, empty where the host has no profile.
- A run without the task, as CI's `host` bootstrap, sets none: the guard passes, the install
  leaves the VPN alone, and the wait waits for none where `ikeward status` fails. Each says so.
- A `.p12` that is not base64 fails the guard, which names `WS_IKEWARD_P12` alone.

## A run

- `guard/ikeward` runs `ikeward check`, which fails where `WS_IKEWARD_PROFILE` is set, and the run
  sets the profile's inputs but either file's empty. The binary waits on it, so the run stops
  before anything changes, and a plan shows the guard's failure. The guard waits on
  `service/incus-sources`, so the drop out `ikeward0` is in force before the VPN comes up.
- `binary/ikeward` pins ikeward's version, and the SHA-256 of its binary for each architecture, as
  the release's `ikeward.sha256` gives it. It downloads the binary for the architecture that dpkg
  names into `/usr/local/sbin/ikeward`, where ikeward's `install.sh` would put it, checked against
  the pin, so a wrong sum leaves no file. A new pin replaces it
  ([binary](../../../engine/core/kind/README.md#binary)).
- `ikeward install` writes the two files, which the run's env gives, under their names, into
  `/run/ikeward-profile`, which only root may enter. It removes them once `install` has run, whether
  it failed or not. Where the run's secrets hold no profile, it fails, as the guard does.
- It runs `ikeward install --dry-run` on them, with the password on its standard input, and stops
  where ikeward refuses the profile or a value, with ikeward's error.
- It runs `ikeward install` where the dry run, with `--exit-code`, exits 4: where install would
  install a package, write or remove a file, or take a step. So a new version, a new value or a
  file of ikeward's edited by hand has it run again. So does an install cut short, or a unit of
  ikeward's found stopped. With `--check`, as the run state's check, it fails there instead.
- `ikeward wait` waits about 2 minutes for `ikeward status` to pass, and fails otherwise. A later
  unit may need the VPN, as for a clone from the remote network. A run without the secrets
  installs no VPN, so there it waits for none. With `--check`, as the run state's check, it fails
  where it would wait.

The password goes on `install`'s standard input, into no argument and no output. Where `install`
fails, the run shows ikeward's error, which holds no key and no password. `ikeward status` and
`journalctl -u strongswan.service` show the rest.

## The journal

The VPN's daemon, `strongswan.service`, reads the profile's key and password, so its lines may
quote one. `/etc/systemd/system/strongswan.service.d/ws-tokens.conf` has journald drop each of
its lines that holds a token's shape, by `LogFilterPatterns=`. The patterns are the collector's
([The tokens' shapes](../otelcol/README.md#the-tokens-shapes)). The run writes the drop-in before
the install, and reads systemd's units again, so the daemon's first start has it. A daemon already
running takes it as it next starts. ikeward's own lines are its command's, run by the units, so
the filter is the daemon's alone.

## The guests

The host's table `ws_guest_out` drops every forward out `ikeward0`, a guest's, a container's and a
tunnel's peer's alike. The VPN's guest and its tunnel pass, as below. The host's own packets pass
too ([The table of sources](../incus/README.md#the-table-of-sources)). The role turns no forwarding on.

One guest of a host may reach the VPN's networks, by a switch in its own file on the host, out of
its root's reach:

```yaml
WS_PRIVATE_NETWORK: true            # this guest reaches the floors through the host
WS_IKEWARD_FORWARD_FROM: [10.99.1.2] # and so do these peers of its tunnel
```

The ranges it reaches are the host's `WS_IKEWARD_FLOORS`. The host's load refuses:

- the switch without `WS_IKEWARD_PROFILE`, and a second guest with it, naming both;
- no floor, a floor that overlaps the bridge's subnet, the tunnel's slots `10.99.0.0/20` or the
  cable's `10.77.0.0/30`, and a `WS_IKEWARD_DNS` outside every floor;
- `WS_IKEWARD_FORWARD_FROM` in another guest's file, and an address there that is no peer of the
  guest's tunnel, with a profile or without;
- `WS_PRIVATE_DNS` or `WS_PRIVATE_DOMAINS` in a guest's own file: the host writes them into the
  copy that it pushes to that guest alone.

The host pushes that guest its own file with `WS_PRIVATE_DNS` and `WS_PRIVATE_DOMAINS` after it,
the host's `WS_IKEWARD_DNS` and `WS_IKEWARD_DOMAINS`. The guest's `file/ikeward-resolved` writes
`/etc/systemd/resolved.conf.d/ws-vpn.conf` from them, with `DNS=` and a route-only `~DOMAIN` for
each domain. That `DNS=` is global, and resolved sends a name that no domain routes to the global
server too. So `file/ikeward-link` first adds `Domains=~.` to eth0's netplan network, in
`/etc/systemd/network/10-netplan-eth0.network.d/ws-vpn.conf`, and reloads networkd. eth0 then takes
each other name, and no other name goes to the VPN's resolver. Both files go from any other guest.
What the incus role gives that guest is [The VPN's guest](../incus/private.md), and what its
tunnel's peers take is [The forward](../tunnel/README.md#the-forward).

## The plan

`mise bootstrap plan` runs each unit's check: `ikeward install --check` writes the files and runs
`ikeward install --dry-run` all the same, then removes them. Where the binary is still to download,
the install's check fails, as it has no binary to ask, and the install shows as due.

## By hand

The role never removes the VPN. Without `WS_IKEWARD_PROFILE`, it leaves the VPN untouched. ikeward's
[Stop and uninstall](https://github.com/zadykian/ikeward/blob/v0.3.0/README.md#stop-and-uninstall)
says how to stop it or remove it. The VPN's server, and the profile `ikev2setup.sh` makes there,
are set up by hand.
