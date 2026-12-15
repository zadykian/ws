# The Mac

The Mac's side sets up the Mac that works on ws's servers. It covers its end of the cable, ssh to
each server and its guests, and Touch ID for sudo. It sets up git, lazygit, Zed, Fresh, Rex, the
shell, the apps and the secrets' tools. `ws macos setup` runs mise's bootstrap over the roles in [`roles/`](roles),
as the server's side does with its own.

## Use

### Setup

1. Take the runbook's steps before setup, which install ws ([the runbook](runbook.md)).
2. Run `ws macos setup` as yourself, in a terminal. It asks for sudo's password where a change
   needs root, and opens Apple's dialog for the command line tools where they are missing. Its
   first run logs gh in, in the browser ([GitHub](runbook.md#github)). After it, Touch ID answers
   sudo in Terminal.app ([sudo](roles/sudo/README.md)).
3. Log Tailscale's app in, then run `ws macos setup` again, so that ssh takes each host's address
   on the tailnet ([The node](roles/tailscale/README.md#the-node)).
4. Add each server after setup, as its seward writes the key that the server's answers name
   ([A new server](../README.md#a-new-server)).

`--plan` and `--in-place` work as on the server ([The server's runbook](../ubuntu/runbook.md)).

### What the Mac reports

- `ws macos doctor` says whether the running Mac works ([The doctor](#the-doctor)).
- `ws macos setup --plan` shows what setup and the units would change, the preferences, the Dock,
  the login items and the dotfiles included.
- `ws macos servers list` shows each server's link on the tailnet, and the address that its names
  under `NAME.internal` resolve to, so a missing or stale entry of the tailnet's DNS shows.
- `ws macos servers check` logs in to each server's host and its guest `main`, with no prompt.
- `ws macos cable --check` warns of a cable's service that is disabled, which no bootstrap shows.

### The doctor

`ws macos doctor` runs, as yourself, the checks that the roles hold as mise's `[doctor.checks]`.
It prints `PASS`, `FAIL` with its hint, or `SKIP` for each, and exits 1 where one fails or times
out. It changes nothing and asks no sudo. `--json` prints mise's report, as on the server
([doctor](../ubuntu/roles/doctor/README.md#use)). Run it when something is off.

| Check | Mise file | Fails where |
| --- | --- | --- |
| `values` | the root's | a server's `values.yml`, or the Mac's own, holds a bad or missing key |
| `tailnet` | tailscale | the Mac's node is not up within 10 s |
| `agent` | ssh | seward's agent lists not both keys of `ws-auth.pub` and `ws-sign.pub` |
| `servers` | ssh | ssh with `BatchMode` fails to log in to a host or its `main` |

mise shows a check's hint alone, so the hint names the read to run by hand:
`ws macos values check` or `ws macos servers check`, each of which prints a line for each
problem. Whether the Mac differs from the tree stays `ws macos setup --plan`'s question, and a step
by hand, as FileVault, the runbook's.

### The servers' values

ws is public and names no server, so each server's values go in a file on the Mac alone
([The Mac's values](values/README.md)). `--server NAME` picks the server that a `ws macos` command
acts on, and may be left out where the Mac has one.

### The cable

The cable runs from the display's 2.5GbE adapter to ws's port, with no router between.

1. Set up ws's end first ([cable](../ubuntu/roles/cable/README.md)).
2. Find the adapter's network service by `networksetup -listallnetworkservices`. Set it as
   `WS_CABLE_SERVICE` in the file of the one server that the cable reaches, and ws's interface as
   `WS_CABLE_INTERFACE`.
3. Run `ws macos setup`. The service gets `10.77.0.2/30`, with no router.
4. Docked, check that the uplink keeps the default route:

   ```sh
   route -n get default | grep interface
   ```

   It must name the uplink's device, which `networksetup -listnetworkserviceorder` pairs with its
   service. Where it names the adapter's, move the adapter's service below the uplink's: Set Service
   Order, in the menu of System Settings › Network.
5. To measure the cable, install iperf3 on ws, and let its port in on the cable for the run alone
   ([The host's firewall](../ubuntu/roles/security/README.md#the-hosts-firewall)):

   ```sh
   ufw allow in on CABLE_INTERFACE to 10.77.0.1 port 5201 proto tcp
   iperf3 -s -B 10.77.0.1
   ufw delete allow in on CABLE_INTERFACE to 10.77.0.1 port 5201 proto tcp
   ```

   Run `iperf3 -c 10.77.0.1` on the Mac, then with `-R`. `ethtool CABLE_INTERFACE` on ws must show
   2500Mb/s.

The cable's command replaces every setting of its service. Emptying the key leaves them: run
`sudo networksetup -setdhcp SERVICE` to give the service DHCP again. Where the command cannot set
the service, it stops. Then set it by hand: in System Settings › Network, the service › Details ›
TCP/IP, configure IPv4 manually at `10.77.0.2`, mask `255.255.255.252`, with no router. Or empty the
key, which leaves the service alone.

## Limits

- Setup runs as the user. It refuses a tree in `/opt/ws`, or a directory above it, that another
  user owns or others may write: mise would run that tree's config as the user.
- A run that changes nothing asks no password. A file in the home that the user may not change
  stops the run, as sudo would leave root's files where the user's go.
- A `mise.local.toml` in `/opt/ws/macos` replaces a check of its name. CI's job writes one. On a
  Mac, setup's checkout of a tag removes it, as it keeps the tag's tree clean.
- Failed logins ban the Mac's address on a server for an hour.
  `ssh -o HostName=ADDRESS -o Port=PORT host.NAME` from another address reaches the host, and
  `fail2ban-client set sshd unbanip BANNED` there lifts the ban of the Mac's address BANNED.

## See also

- [The runbook](runbook.md): the Mac's steps by hand.
- [The Mac's frame](roles/frame/README.md): how a role sits in mise's config.
- [The Mac's checks](checks/README.md): the trials that only a real Mac settles.
