# The Mac's values

A server of the Mac's is a host: a machine on the LAN or a cloud VM, the two targets that the
server's file's `WS_TARGET` names. Each target sets which of ws's ways the file names, their
defaults, and what a few units do. A guest, a container under a host, has no file on the Mac: the
Mac reaches it through its host.

## The server's file

Each server has a file, root's, `/etc/ws/servers/NAME/values.yml`. The Mac has no values file of its
own. The file of ws, the first server:

```sh
sudo mkdir -p /etc/ws/servers/ws
```

```yaml
WS_SLOT: 0
WS_PUBLIC_KEY: WS_KEY
WS_LAN: 10.88.0.0/23
WS_LAN_ADDRESS: 10.88.1.10
WS_CABLE_SERVICE: USB 10/100/1G/2.5G LAN
WS_REMOTE: ws.example.com
WS_REMOTE_PORT: 22022
WS_TUNNEL_NETWORKS: 10.20.0.0/16 198.51.100.0/24
WS_RESOLVERS: example.internal=10.20.0.53,10.20.0.54
WS_IKEWARD_DNS: 10.30.0.53
WS_IKEWARD_DOMAINS: corp.example lab.corp.example
WS_IKEWARD_FLOORS: 10.30.0.0/16 192.0.2.0/24
```

The file is YAML, `KEY: value` lines, one a line. The key is at the line's start with its colon
right after it, and the value fits the line, in quotes where YAML needs them. Comments and blank
lines stay. ws reads that form alone. A quoted key, a space before
the colon, a flow map, a value wrapped over lines and a `---` marker are refused, with their line.
`WS_VALUES` names the directory that holds `servers/`, `/etc/ws` if unset. Each key's
meaning is in [The servers' values](../README.md#the-servers-values).

## The check

`ws macos values check` reads each server's file, and names each bad or
missing key with its file, then exits 1. Where all pass, it prints one line. The frame's bootstrap
runs it first ([The check of the values](../roles/frame/README.md#the-check-of-the-values)).

The check, the facts, `ws macos servers`, `remove`, `secrets add`, `values print` and setup ask one
read of every server's file. It works the clashes out once, and gives each server
as accepted or refused, with its refusal. The check, the facts, setup and `remove` refuse on a bad
server's file, `remove NAME` on any but NAME's. `values print` refuses its server for its own file,
for a clash with another's good file. It never refuses for another's. `secrets add` refuses for
the server's own file alone.

## The server's name

`--server NAME` picks the server, and its file is `servers/NAME/values.yml`. A name is a lower-case
letter, then up to 11 lower-case letters, digits and `-`, other than `direct`, `first`, `key` and
`local`. With one server, the flag may be left out. With none, it stops and says to write
`servers/NAME/values.yml`. A name that no file holds sets up a new server, beside the others. With
several and no flag, it refuses and lists them. `WS_SLOT`, from 0 to 15, is the daemon's tunnel
slot. A file with no `WS_SLOT` holds slot 0. Give each server the smallest slot that no other
holds, as the check refuses a clash. `WS_TUNNEL_PORT` is 51820, or 51820 plus the slot behind a
router that another server shares, or the next port up that none of those takes. The default of
`WS_REMOTE_PORT` follows 22022 likewise. A LAN and `WS_TUNNEL_NETWORKS` stay clear of the slots'
`10.99.0.0/20`. A directory of a bad name that holds A server's `values.yml` is refused too. Where
another server's file names a `WS_CABLE_SERVICE`, leave a server's own empty.

## The VPN's keys

`WS_IKEWARD_DNS`, `WS_IKEWARD_DOMAINS` and `WS_IKEWARD_FLOORS` name the networks that ikeward
takes on the Mac, from the profile of the server whose file holds them. No command sets them.

- `WS_IKEWARD_DNS` is the VPN's resolver, a global unicast IPv4 address, as ikeward's install
  refuses a loopback, link-local, multicast or broadcast one, and `0.0.0.0`.
- `WS_IKEWARD_DOMAINS` are the domains whose names go to it, split by blanks, each once and in
  lower case.
- `WS_IKEWARD_FLOORS` are the networks that ikeward holds while on and that the daemons yield,
  split by blanks, each once. Each is clear of the cable's network and the slots', and the
  resolver lies in one. A floor takes every range the VPN grants, as ikeward routes a grant
  inside a floor alone. Each is a /8 to a /31, as ikeward's install refuses the rest, and the
  values' read refuses them before the Nano's touches. A network wider than /8 would take the VPN
  server's own traffic. A /32 has no halves in macOS's one table, so a grant's route would replace
  it: give its /31. The read refuses no floor for a server's own addresses. While the VPN is on,
  a floor takes each address inside it that no narrower route leads to. So a floor over a
  server's `WS_LAN_ADDRESS` that the Mac reaches through its router, or over a `WS_REMOTE` given
  as an address, cuts that path to the server until `off`.

The three come together, each on one line: a YAML list is refused, and a value of blanks alone
counts as none. A domain that the server's own
`WS_RESOLVERS` names too must name `WS_IKEWARD_DNS` there, and so for another server's, as the next
section says. The keys are a server's, never the Mac's.

## What two servers may not share

`mise -C /opt/ws/macos bootstrap` reads every server's file, and refuses a server whose file
takes what another's takes. Each of the two refuses until one changes, in its own file's words:

- `WS_TUNNEL_NETWORKS`: a network that overlaps one of the other's, as a network goes through one
  server's tunnel.
- `WS_RESOLVERS`: a domain the other names, as `/etc/resolver` holds one file a domain.
- `WS_IKEWARD_DNS`: a VPN of its own, as ikeward serves the profile of one server. A domain of
  `WS_IKEWARD_DOMAINS` that the other's `WS_RESOLVERS` names, or the reverse, must name the VPN's
  `WS_IKEWARD_DNS` there. A file that answers a domain both ways is ws's own, and ikeward leaves it.
- `WS_CABLE_SERVICE`: a cable the other names. Leave it empty in all but one server's file: the
  cable reaches that server alone ([the tunnel](../roles/tunnel/README.md#the-cable)).
- `WS_SLOT`: the other's slot, as each server's tunnel is the subnet of its slot.
- `WS_TUNNEL_PORT` and `WS_REMOTE_PORT`: the other's, behind the same `WS_REMOTE`, in any case, as
  the router forwards a port to one server.

A file of another server that is refused fails the frame's check of the values first, then each
unit that reads the servers' files, in a plan too. The error names the server and
`ws macos remove NAME`. The units read every
server's file, and the networks' unit would remove the resolver files of one it cannot read.

## The servers

`ws macos servers` lists each server by name, with its target, slot and tailnet link, as the
user:

```text
NAME  TARGET  SLOT  TAILNET
lab   cloud   1     offline
ws    lan     0     direct
```

The link is that of the node of the ws host NAME on the tailnet
([The hosts' nodes](../roles/tailscale/README.md#the-hosts-nodes)). The app sends to a `direct`
node by a direct path, and to a `relayed` one by a relay. A host reads `offline` where its node
is offline, the tailnet lists none, or the app cannot say.
A server whose file ws refuses shows `-` for its target and slot. Its errors follow the rows, with
exit code 1. A bad name in `servers/` is refused first and alone, with no row. The command takes
no `--server`.

`ws macos remove NAME` takes a server off the Mac, as the user. It refuses the Mac's last
server, as the bootstrap takes a Mac with none for a stray `WS_VALUES` and prunes no daemon. It
takes no `--server`: the argument is the consent. It first takes NAME's host key out of the
secrets ([The secrets](../roles/secrets/README.md#ws-macos-remove)), and stops with the
server whole where that fails. `--skip-secrets` leaves the secrets, and prints the key to drop by
hand. Where NAME's file holds ikeward's keys, it then takes ikeward's profile off, and stops so too
where that fails ([The uninstall](../roles/ikeward/README.md#the-uninstall)). In a file that ws
refuses, a line that passes and names one of the keys counts. A refused line may have held them.
So where the file is unread or holds a refused line, and ikeward holds a profile, remove prints
`ws macos ikeward uninstall` as a line to do by hand. It then deletes `servers/NAME` and NAME's
entry in `known_hosts`, and runs `mise -C /opt/ws/macos bootstrap`, whose units take
NAME's daemon, hosts and routes away. A server that stays and whose file ws refuses, NAME's clashes
aside, stops it before it deletes anything, as those units would fail. A bad name in `servers/`
stops it first and alone. Where the bootstrap fails,
run it again to end the removal. Where NAME held the cable, it prints a line to do by hand: the
cable's service keeps `10.77.0.2`. The server itself is not changed.

## A machine on the LAN

`WS_TARGET=lan`, the default, is a machine at home, behind [The router](../../ubuntu/roles/cable/router.md), with a cable to
the Mac's display, if any:

- `WS_LAN` is the home LAN with the server's segment, `10.88.0.0/23` by default, and
  `WS_LAN_ADDRESS` ws's static lease on the segment, `10.88.1.10`. ssh reads neither: it reaches
  the machine at `NAME.local` ([ssh's hosts](../roles/ssh/README.md#sshs-hosts)).
- `WS_REMOTE` is the router's name on the internet, if any, and `WS_REMOTE_PORT` its forward to
  ws's 22, `22022` by default.
- `WS_CABLE_SERVICE` and `WS_CABLE_PORT` set up the cable ([The cable](../README.md#the-cable)).

## A cloud VM

`WS_TARGET=cloud` is a VM at a provider, reached through the internet alone, and a host with its
guests, as a machine on the LAN is ([The steps by hand](../../ubuntu/runbook.md#the-steps-by-hand)):

- It has no `WS_LAN`.
- The VM's root takes the Mac's key, and the VM holds no user but root: `disable_root: false` and
  `users: []` in its cloud-config, or `userdel -r` of the provider's user.
- `WS_REMOTE` is the VM's name or address, and `WS_REMOTE_PORT` its SSH port, `22` by default. The
  target needs both, and ssh's fallback is that name and port.
- The VM needs a public IPv4 address, as the tunnel takes IPv4 alone.
- The provider's firewall must let in TCP `WS_REMOTE_PORT`, and UDP at the host's tunnel port. That
  is 51820, or the port that `WS_TUNNEL_PORT` sets, which moves wg0's listen port on ws too.
- It has no cable: `WS_CABLE_SERVICE` and `WS_CABLE_PORT` are refused.

## A move to another target

To move the server's file to another target, set `WS_TARGET`, and remove every key of ws's ways:
`WS_LAN`, `WS_LAN_ADDRESS`, `WS_REMOTE`, `WS_REMOTE_PORT`, `WS_CABLE_SERVICE` and `WS_CABLE_PORT`.
An old way would lead to the old machine still. From the LAN to a cloud VM, the router's `WS_REMOTE`
would. The bootstrap refuses a key of another target's ways: `WS_LAN` on a cloud VM, and
`WS_CABLE_SERVICE` or `WS_CABLE_PORT` off the LAN. Then name the new target's
ways. A new machine offers another host key, so run `ssh-keygen -R NAME` first, NAME the server's
name. Then run the bootstrap on ws, as [its runbook](../../ubuntu/runbook.md) says, and
`ws macos setup` again.
