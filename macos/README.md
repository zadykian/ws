# The Mac

The Mac reaches the server, ws, over the cable from the 2.5GbE port of the display it docks at. It
reaches it over the LAN, or elsewhere through the router's port forwards. `mise bootstrap` sets
up its end of the cable ([The cable](#the-cable)), git ([git on the Mac](roles/git/README.md)), one host
for ssh, `ws` ([ssh on the Mac](roles/ssh/README.md)), and Zed ([Zed on the Mac](roles/zed/README.md)). It goes
to ws's address on the tailnet, where that answers, and else to `ws.local` on the LAN, or the
cloud VM's `WS_REMOTE`. The sessions of `ssh ws` and
Zed stay open as the Mac moves between the cable, the LAN and elsewhere, with a pause of a few seconds
([Zed](../ubuntu/roles/zed/README.md#when-the-connection-drops)). To reach ws by hand, give ssh
a direct way: `ssh -o HostName=ADDRESS -o Port=PORT ws`, as sshd takes a login on every interface.
`WS_REMOTE_PORT` and the router's forward stay for that and for setup.

The Mac's side is mise's config and ws's units, as the server's is, which `go test` checks on each
pull request. It runs as the user, with sudo where it needs root. mise clones oh-my-zsh and its
plugins, and the zsh settings load them, with a hook that resets the terminal after a dropped ssh
([zsh](roles/zsh/README.md)). It keeps the display on while on power and stops the App Store's
updates ([power](roles/power/README.md)). It turns the firewall on and has it block all incoming, as the server reaches the
Mac past no router ([the firewall](roles/firewall/README.md)). mise installs Zed, Rex, Tailscale's
app and a font as casks ([rex](roles/rex/README.md), [tailscale](roles/tailscale/README.md)). mise
merges the days, the caps and the guest's choices into claude's settings, and ws adds the
`readonly` set and the toolkit's plugins ([claude](roles/claude/README.md)). mise installs gh, fnox,
age-plugin-yubikey and seward by its lock, with no Homebrew ([the runbook](runbook.md)). ws's units install
.NET's SDKs ([dotnet](roles/dotnet/README.md)). mise installs Go by its lock, and gnupg, ripgrep and other tools as formulae
([devtools](roles/devtools/README.md)). It installs Docker's command line and colima the same way ([docker](roles/docker/README.md)). It sets the
Dock, Finder, windows and sounds as preferences, and the wallpaper to Stone ([desktop](roles/desktop/README.md)). It makes
the built-in keyboard's Caps Lock a Control key, sets the symbolic hotkeys and installs the keyboard
layout ([keyboard](roles/keyboard/README.md)). It installs strongSwan and ikeward, and starts neither ([ikeward](roles/ikeward/README.md)).
`ws macos tailscale set` checks Tailscale's login and sets its routes and DNS ([tailscale](roles/tailscale/README.md#the-node)).
The second run installs the Mac's apps as casks, pins some in the Dock, opens seven at login and
sets Stats's settings ([apps](roles/apps/README.md)). The runbook runs `install.sh`, which puts `ws` in `/usr/local/bin`
from a release, checked against its `ws.sha256` ([Releases](../.github/workflows/release.md)). Write each server's values below
first ([The server's file](values/README.md#the-servers-file)). Then:

```sh
ws macos setup
```

Setup takes the steps before mise ([Setup](#setup)). Then it runs mise's bootstrap, which sets up
every role of the Mac, and once more with the env `apps`, which installs the apps. It runs on the
tree in `/opt/ws`, from the side's run directory, `macos`
([The Mac's frame](roles/frame/README.md)). Its units read as the user, and ask sudo for a change
alone. `ws macos` holds the Mac's commands, darwin alone, which the units
run. The user runs `ws macos secrets init` too, which sets up the secrets repository
([init](roles/secrets/README.md#ws-macos-secrets-init)), and `ws macos secrets add HOST`, which adds
a host's secrets key to it ([add](roles/secrets/README.md#ws-macos-secrets-add)). `ws version`
prints its version.

## Setup

`ws macos setup` runs as the user on macOS on arm64, and refuses root and any other system. The
steps are those of the server's setup, which `internal/setup` holds, with the Mac's paths
([The bootstrap](runbook.md#the-bootstrap)).

- It checks the values before any write, and the guard. A tree in `/opt/ws`, or a directory above
  it or above the plugin, that another user owns or that others may write is refused. mise runs the
  tree's config as the user, and ignores a plugin below such a directory. A directory that a Mac
  lacks, such as `/opt` or `/usr/local/share`, is made root's at 755.
- The command line tools come first, as git needs them: its shim opens Apple's dialog where they
  are missing. Setup runs `xcode-select --install`, not `softwareupdate`, whose marker file and
  labels Apple does not document. A plan with the tools due plans no more.
- mise comes from its release at the version ws pins, and its SHA-256 for `macos-arm64` is in Go
  ([mise.go](../internal/setup/mise.go)). sudo writes the file, once the body matches.
- The tree is root's. Setup reads its tag and status as the user by `git -c
  safe.directory=/opt/ws`, as git refuses a repository that another user owns. It runs git
  through sudo to fetch, check out and clean, and the plugin's link too.
- The bootstrap runs twice, with the env `macos` and then with `-E ws,apps`. A failed cask fails
  setup, with ws's units set up ([The apps' env](roles/frame/README.md#the-apps-env)).
- A second run reads as the user, writes nothing and asks no password. `--in-place` and `--plan`
  work as on the server ([The server's runbook](../ubuntu/runbook.md)).

## What the Mac reports

`ws macos setup --plan` shows what setup and the units would change. It plans mise's bootstrap in
both envs, then runs `mise -E ws,apps bootstrap status --missing --json`, which covers the
preferences, the Dock, the login items and the dotfiles that the plan leaves out. Its exit 1 is a difference,
which has a report in JSON, or an error, which has none, so setup tells them apart and exits 2 for
the difference. `ws macos servers` shows each server's link on the tailnet. A cable's service that
is disabled, which no run turns on, draws a warning from `ws macos cable` and its `--check` alone: a
bootstrap shows no check's output. No unit reads a private key: the key's unit looks for the file alone.

## The servers' values

The repository names no server, so the values go in a YAML file of `KEY: value` lines for each
server, which the script reads without running it. `/etc/ws/servers/ws/values.yml` holds every key
of ws, root's, written through sudo. A `WS_VALUES` directory outside `/etc/ws` is the
user's. [The server's file](values/README.md#the-servers-file) shows one.
`--server NAME` picks the server that a `ws macos` command acts on, and may be left out
where there is one ([The server's name](values/README.md#the-servers-name)). `remove`,
`secrets add` and `secrets init` refuse it: remove and add take the server's name as their
argument, and the secrets repository serves every server.

`WS_PUBLIC_KEY` is ws's WireGuard public key. `WS_LAN` is the home LAN, and `WS_LAN_ADDRESS` ws's
address inside it, the router's static lease for it. The script stops on one outside, and on the
LAN's network or broadcast address. `WS_REMOTE` is the router's name on the internet, and
`WS_REMOTE_PORT` the port it forwards to ws's 22. The tunnel takes UDP 51820 every way, which the
router forwards too; `WS_TUNNEL_PORT` sets another, which wg0 listens on. A way without its values
is left out. The router's side is in [The router](../ubuntu/roles/cable/router.md).
`WS_CABLE_SERVICE` names the network service of the display's adapter, and `WS_CABLE_PORT` ws's port
of the cable: [The cable](#the-cable). ssh offers ws seward's `~/.ssh/ws-auth.pub`, and git signs
with its `~/.ssh/ws-sign.pub`: [ssh's hosts](#sshs-hosts), [git on the Mac](roles/git/README.md).
The bootstrap makes `/etc/ws` through sudo, at mode 755, for git's files and ssh's hosts.

ssh logs in to every server as root, so no key names a user. A key with an empty value, as
`WS_REMOTE: ""`, takes its default, as a missing line does: 51820 for `WS_TUNNEL_PORT`.

Root's files go through sudo, by the kinds' code that writes the server's. Sudo never changes a file
in the home, nor one a link names. A file there that the user may not change stops the run: sudo
would leave root's files where the user's go.
The `WS_IKEWARD_*` keys are in [The VPN's keys](values/README.md#the-vpns-keys).

## ssh's hosts

`mise -C /opt/ws/macos bootstrap` writes `/etc/ws/ssh_config`, root's and 644, with a host
for each server at its tailnet address or its fallback, and a pattern for its guests. It puts the
Include first in `~/.ssh/config` ([ssh on the Mac](roles/ssh/README.md)). ssh offers ws seward's
`~/.ssh/ws-auth.pub` alone, through seward's agent. Failed logins ban the Mac's address for an
hour: `ssh -o HostName=ADDRESS -o Port=PORT ws` comes from another address, and from there
`fail2ban-client set sshd unbanip ADDRESS` lifts the ban.

## The cable

The Mac's end of the cable is the display's adapter, whose network service `WS_CABLE_SERVICE` names,
as `networksetup -listallnetworkservices` prints it. Where `networksetup -getinfo` shows other
settings, the cable's unit runs `ws macos cable`, which runs `sudo networksetup -setmanual
SERVICE 10.77.0.2 255.255.255.252`: with no router argument, the service gets none. Its `--check`
fails, naming that command. The command stops on a service the list lacks, or one with a router
outside `10.77.0.0/30`, as an uplink has. A disabled service, which the list prints with a `*` first
and the key names without it, plans no change. So no bootstrap shows it: `ws macos cable
--check` warns of it while it stays off. Without the key, it does nothing: the cable reaches the
one server that names it.
`-setmanual` replaces the service's settings, whatever they were, and emptying the key leaves them.
To give the service DHCP again: `sudo networksetup -setdhcp SERVICE`.

An address, mask or router that `getinfo` omits, as it may undocked, counts as set. Where
`-setmanual` leaves other settings, the command names them and stops. Then set it by hand: in System
Settings › Network, the service › Details › TCP/IP, Configure IPv4 Manually: IP address `10.77.0.2`,
mask `255.255.255.252`, no router. Or empty the key, which leaves the service alone.

Set the key once ws's end is up ([cable](../ubuntu/roles/cable/README.md)). Then, docked, check once that the uplink
keeps the default route:

```sh
route -n get default | grep interface
```

It must name the uplink's device, which `networksetup -listnetworkserviceorder` pairs with its
service. Where it names the adapter's, move the service below the uplink's: Set Service Order, in
the menu of System Settings › Network, or `networksetup -ordernetworkservices`, given every service
in order.

To measure the cable, install iperf3 at ws. Let its port in on the cable for the runs alone, and
delete the rule after ([The host's firewall](../ubuntu/roles/security/README.md#the-hosts-firewall)):

```sh
ufw allow in on CABLE_INTERFACE to 10.77.0.1 port 5201 proto tcp
iperf3 -s -B 10.77.0.1
ufw delete allow in on CABLE_INTERFACE to 10.77.0.1 port 5201 proto tcp
```

Run `iperf3 -c 10.77.0.1` on the Mac, and with `-R` too. `ethtool CABLE_INTERFACE` on the host
must show 2500Mb/s.
