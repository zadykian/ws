# ikeward

The `ikeward` role keeps a host on an IKEv2 VPN with
[ikeward](https://github.com/zadykian/ikeward), from a client profile that hwdsl2's `ikev2setup.sh`
makes. One VPN serves a host. No guest holds its key or runs it, and one guest may reach its
networks through the host.

## Use

### The profile

1. Set the role's values in the host's `/etc/ws/values.yml`
   ([Values](../../../README.md#running-it-again)):

   ```yaml
   WS_IKEWARD_PROFILE: /root/vpn/vpnclient    # vpnclient.p12 and vpnclient.sswan
   WS_IKEWARD_DNS: 10.20.0.53                 # the remote network's resolver
   WS_IKEWARD_DOMAINS: [example.internal]     # the domains whose names go to it alone
   WS_IKEWARD_FLOORS: [10.20.0.0/16]          # the ranges kept off the uplink from boot on
   ```

   `WS_IKEWARD_PROFILE` is an absolute path, less the extension, and empty by default, which sets
   up no VPN. A profile needs the resolver and a domain; the floors may be left out. ikeward's
   [Set up](https://github.com/zadykian/ikeward/blob/v0.3.0/README.md#set-up) says what each
   means.
2. Put the profile's inputs in the host's fnox file, below.
3. Remove the profile's plain files, which hold the client's key.
4. Run `ws ubuntu host setup --secrets`.

### The profile's inputs

The profile reaches the run as three of mise's secret inputs
([Secret inputs](../frame/README.md#secret-inputs)), which the host's secrets task alone loads
([The task](../secrets/README.md#the-task)):

| Input | What it holds |
| --- | --- |
| `WS_IKEWARD_P12` | The `.p12` in base64, as `base64 <vpnclient.p12` prints it. |
| `WS_IKEWARD_SSWAN` | The `.sswan`, whole. |
| `WS_IKEWARD_PASSWORD` | The `.p12`'s password, empty where it has none. |

They are one host's, so they go in its own `fnox.HOSTNAME.toml`. In a clone of the secrets'
repository, run `fnox -P HOSTNAME set NAME --provider host` for each, the value on standard input,
and land the change on its `main` by a pull request.

### The guests

One guest of a host may reach the VPN's networks, the host's `WS_IKEWARD_FLOORS`, by a switch in
its own file on the host, out of its root's reach. The switch is off by default:

```yaml
WS_IKEWARD_VIA_HOST: true # this guest reaches the floors through the host
```

The host writes its `WS_IKEWARD_DNS` and `WS_IKEWARD_DOMAINS` into the copy of the file that it
pushes to that guest. The guest sends the domains' names to the VPN's resolver, and every other
name out eth0. The incus role gives the rest of that guest
([The VPN's guest](../incus/README.md#the-vpns-guest)).

### The status

`ws ubuntu host ikeward status` runs `ikeward status` once and prints none of its standard
output. Where it fails, it prints the failure with ikeward's error output, and exits 1. A host
without `WS_IKEWARD_PROFILE` passes with a note. The doctor's check `ikeward` runs it, and the check
`guests` fails a guest that holds the VPN ([doctor](../doctor/README.md)).

## Limits

- Without `WS_IKEWARD_PROFILE`, each of the host's units says so and leaves the VPN untouched. The
  role never removes the VPN: ikeward's
  [Stop and uninstall](https://github.com/zadykian/ikeward/blob/v0.3.0/README.md#stop-and-uninstall)
  says how. The VPN's server, and the profile that `ikev2setup.sh` makes there, are set up by hand.
- A run without the secrets task, as CI's `host` bootstrap, holds no profile: it installs no VPN
  and waits for none.
- A run installs again where ikeward's dry run finds a change: a new version, a new value, or a
  file of ikeward's edited by hand. It then waits about 2 minutes for `ikeward status` to pass.
- A plan runs the install's dry run too. Where the binary is still to download, the install shows
  as due.
- Every forward out `ikeward0` drops, but the VPN's guest's
  ([The table of sources](../incus/README.md#the-table-of-sources)). The host refuses the switch
  without `WS_IKEWARD_PROFILE`, on a second guest, or with no floor. It refuses a floor that
  overlaps the bridge, the hosts' slots, the cable or the tailnet, and a resolver outside every
  floor.

### The daemon's drop-ins

The VPN's daemon, `strongswan.service`, reads the profile's key and password, so its lines may
quote one. journald drops each of its lines that holds a token's shape, by the collector's
patterns ([The tokens' shapes](../otelcol/README.md#the-tokens-shapes)). A daemon already running
takes the filter as it next starts. ikeward's own lines are its command's, and keep no filter.

A second drop-in gives the daemon the OOM score -500, under the guests'
([incus](../incus/README.md#the-host-before-the-guests)). Both come before the install, so its
first start takes them, and no run restarts the VPN for them.

## See also

- ikeward's [README](https://github.com/zadykian/ikeward/blob/v0.3.0/README.md) and
  [its page on the profile](https://github.com/zadykian/ikeward/blob/v0.3.0/docs/profile.md).
- [The frame](../frame/README.md), and the help of `ws ubuntu host ikeward`.
