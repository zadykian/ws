# ikeward

The `ikeward` role keeps the server on an IKEv2 VPN with
[ikeward](https://github.com/zadykian/ikeward), from a client profile that hwdsl2's `ikev2setup.sh`
makes. It turns forwarding on for the WireGuard peers it names, so that they reach the VPN through the
server too. The role is seven
units of [its spec](units.toml.tmpl), whose lines sit in `mise.guest.toml`
([The frame](../frame/README.md)). The check, the install and the wait stay Go, as
`ws ubuntu guest ikeward check`, `install` and `wait`, which the units run.

| Unit | What it does |
| --- | --- |
| `guard/ikeward` | Runs `ikeward check`, which fails where the run's secrets hold no profile. |
| `binary/ikeward` | Keeps `/usr/local/sbin/ikeward` the pinned release's binary. |
| `file/ikeward-journal` | Writes a drop-in of `strongswan.service` that has journald drop a line with a token's shape ([The journal](#the-journal)). |
| `file/ikeward-sysctl` | Writes `/etc/sysctl.d/99-ikeward.conf` for the peers, and removes it where none is listed. |
| `state/ikeward-sysctl` | Puts the file's value in force where IPv4 forwarding is off. |
| `state/ikeward-install` | Runs `ikeward install` where `ikeward install --check` finds it due. |
| `state/ikeward-status` | Runs `ikeward wait` where `ikeward wait --check` finds it due. |

Each unit is off without `WS_IKEWARD_PROFILE`, by `when = { set = ... }`
([when](../../../engine/core/kind/README.md#the-specs)), and says so in a line. The VPN and the file
then stay as they are.

## The profile

ikeward reads two of the profile's files, `NAME.p12` and `NAME.sswan`, as
[its page on the profile](https://github.com/zadykian/ikeward/blob/v0.3.0/docs/profile.md) says.
They hold the client's key, so they stay out of this repository, in the server's fnox profile of
the secrets, `fnox.HOSTNAME.toml` ([The profile's inputs](#the-profiles-inputs)). The role's
variables go in the machine's `values.yml` ([Values](../../../README.md#running-it-again)):

```yaml
WS_IKEWARD_PROFILE: /root/vpn/vpnclient    # vpnclient.p12 and vpnclient.sswan
WS_IKEWARD_DNS: 10.20.0.53                 # the remote network's resolver
WS_IKEWARD_DOMAINS: [example.internal]     # the domains whose names go to it alone
WS_IKEWARD_FLOORS: [10.20.0.0/16]          # the ranges kept off the uplink from boot on
WS_IKEWARD_FORWARD_FROM: [10.99.0.2]       # the WireGuard peers, the Mac at .2 of its slot: any one turns forwarding on
```

`WS_IKEWARD_PROFILE` is an absolute path, less the extension, that names the files `install` writes.
The values go to `ikeward install`'s flags: `--dns`, a `--domain` for each domain and a `--floor`
for each range. A profile needs the resolver and a domain, and each peer is an IPv4 address: ws
refuses other values as it reads them, before anything changes. The floors may be left out.
ikeward's [Set up](https://github.com/zadykian/ikeward/blob/v0.3.0/README.md#set-up) says what each
means. `--probe` stays ikeward's default, the first domain. `--mobileconfig` is left out: ikeward
reads it only where neither of the other files holds the CA, which `ikev2setup.sh` always puts in
the `.p12`.

### The profile's inputs

The profile is three of mise's secret inputs, which `mise.secrets.toml` declares
([Secret inputs](../frame/README.md#secret-inputs)). mise writes no file of them: the secrets task's
fnox sets them in the run's env, and ws's `ikeward check` and `install` read them there. A run
state keeps them for ws's own commands alone, so ikeward's files rest nowhere but in ikeward's own
install.

| Input | What it holds |
| --- | --- |
| `WS_IKEWARD_P12` | The `.p12` in base64, as `base64 <vpnclient.p12` prints it, its lines wrapped or not. |
| `WS_IKEWARD_SSWAN` | The `.sswan`, whole. |
| `WS_IKEWARD_PASSWORD` | The `.p12`'s password, empty where it has none. |

The profile is one server's. So its values go in the server's own fnox file, `fnox.HOSTNAME.toml`,
by `fnox -P HOSTNAME set NAME --provider host`, the value on standard input. That runs in a clone
of the secrets repository, whose `main` takes the change by a pull request. `ws macos secrets
init` declares the three empty in the shared `fnox.toml`, and the server's fnox profile wins over it
under `-P HOSTNAME` ([The task](../secrets/README.md#the-task)). Then remove the plain files, which
hold the client's key, and run the secrets task.

- A run of the task sets the three, empty where the server has no profile.
- A run without the task, as CI's `server` bootstrap, sets none: the guard passes, the install
  leaves the VPN alone, and the wait waits for none where `ikeward status` fails. Each says so.
- A `.p12` that is not base64 fails the guard, which names `WS_IKEWARD_P12` alone.

## A run

- `guard/ikeward` runs `ikeward check`, which fails where `WS_IKEWARD_PROFILE` is set, and the run
  sets the profile's inputs but either file's empty. The binary and the forwarding's file wait on
  it, so the run stops before anything changes, and a plan shows the guard's failure.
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

## Forwarding

`WS_IKEWARD_FORWARD_FROM` names the WireGuard peers, and any one turns forwarding on. It names
each by its address in the tunnel, as `WS_TUNNEL_PEERS` gives it. ikeward's NAT rule gives what
they send the address the VPN assigned. For them, the role writes
`/etc/sysctl.d/99-ikeward.conf`, `net.ipv4.ip_forward = 1`, and puts it in force. Docker turns
forwarding on as it starts, but the file does so at boot without Docker. A run removes the file
where no peer is listed.

No rule names a peer: a guest holds no filter, and the `docker` role keeps the FORWARD policy at
accept ([The forward policy](../docker/README.md#the-forward-policy)). So with forwarding on, every
peer of `wg0` reaches the VPN, listed or not,
as ikeward's page on
[NAT](https://github.com/zadykian/ikeward/blob/v0.3.0/docs/nat.md#networks-the-server-forwards)
says. Under a host, the tunnel ends on the host. Its ingress ACL admits the listed peers to any
destination, and any other peer to the guest's own addresses alone
([The ingress ACL](../incus/README.md#the-ingress-acl)). A server's values.yml sends the VPN's
networks and domains into the tunnel, as `WS_TUNNEL_NETWORKS` and `WS_RESOLVERS`
([the server's file](../../../macos/values/README.md#the-servers-file)). A private repository's script
may do it instead
([Routes and resolvers of another repository](../../../macos/README.md#routes-and-resolvers-of-another-repository)).

## The plan

`mise bootstrap plan` runs each unit's check: `ikeward install --check` writes the files and runs
`ikeward install --dry-run` all the same, then removes them. Where the binary is still to download,
the install's check fails, as it has no binary to ask, and the install shows as due.

## By hand

The role never removes the VPN. Without `WS_IKEWARD_PROFILE`, it leaves the VPN and the file as
they are. ikeward's
[Stop and uninstall](https://github.com/zadykian/ikeward/blob/v0.3.0/README.md#stop-and-uninstall)
says how to stop it or remove it. The VPN's server, and the profile `ikev2setup.sh` makes there,
are set up by hand.
