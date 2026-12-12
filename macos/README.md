# The Mac

The Mac's side sets up the Mac that works on ws's servers. It covers its end of the cable, ssh to
each server and its guests, git, Zed, Rex, the shell, the apps and the secrets' tools. `ws macos setup`
runs mise's bootstrap over the roles in [`roles/`](roles), as the server's side does with its own.

## Use

### Setup

1. Take the runbook's steps before setup, which install ws ([the runbook](runbook.md)).
2. Run `ws macos setup` as yourself. It asks for sudo's password where a change needs root, and
   opens Apple's dialog for the command line tools where they are missing.
3. Add each server by `ws macos servers add NAME`, after setup, as its seward writes the key that
   the server's answers name ([Answers](runbook.md#answers)).
4. Log Tailscale's app in, then run `ws macos setup` again, so that ssh takes each host's address
   on the tailnet ([The node](roles/tailscale/README.md#the-node)).
5. Run `ws macos secrets init` once. Then, for each host, send it the fleet key
   ([The fleet key](../ubuntu/roles/secrets/README.md#the-fleet-key)), and run
   `ws macos secrets add HOST` ([The secrets on the Mac](roles/secrets/README.md)).

`--plan` and `--in-place` work as on the server ([The server's runbook](../ubuntu/runbook.md)).

### What the Mac reports

- `ws macos setup --plan` shows what setup and the units would change, the preferences, the Dock,
  the login items and the dotfiles included.
- `ws macos servers list` shows each server's link on the tailnet.
- `ws macos cable --check` warns of a cable's service that is disabled, which no bootstrap shows.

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
- Failed logins ban the Mac's address on ws for an hour. `ssh -o HostName=ADDRESS -o Port=PORT ws`
  from another address reaches ws, and `fail2ban-client set sshd unbanip ADDRESS` there lifts the
  ban.

## See also

- [The runbook](runbook.md): the Mac's steps by hand.
- [The Mac's frame](roles/frame/README.md): how a role sits in mise's config.
- [The Mac's checks](checks/README.md): the trials that only a real Mac settles.
