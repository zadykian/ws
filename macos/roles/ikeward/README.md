# ikeward on the Mac

ikeward is a second way to the networks of ikeward's VPN, from a server's profile: the Mac's tunnel
reaches them through that server alone. This role installs what ikeward needs, strongSwan and
ikeward's own binary. It sets nothing up and starts nothing. `ws macos ikeward install` and `on`
do that, by hand, `status` looks at it, and `uninstall` takes it off.

## strongSwan

[`mise.macos.toml`](mise.macos.toml) names `"brew:strongswan" = "latest"`, as mise's formula. Homebrew
keeps the current bottle alone, so the pin takes the latest. mise checks the bottle against the
SHA-256 of Homebrew's API at run time, and ws pins none, as for the other
[formulae](../devtools/README.md#the-formulae). The formula is outside the SHA-256 rule.

## ikeward

mise pins `"github:zadykian/ikeward"` by its version, from the release's `ikeward-darwin-arm64`.
[`mise.macos.lock`](../../mise/mise.macos.lock) holds its URL and SHA-256 for macOS on arm64, so the
bootstrap, which runs locked, downloads from that URL alone and checks the file. The pin names mise's
`github` backend, as fnox's does ([the tools](../secrets/README.md#the-tools)), not the `http`
backend, and no kind of ws's. To move it on, change the pin and lock it again, by `MISE_ENV=macos
MISE_LOCKED=0 mise -C macos lock --platform macos-arm64` in a copy of the tree. Under the tree's
setting `locked`, `mise lock` leaves a new pin out.

The server's ikeward is pinned apart, in [its unit](../../../ubuntu/roles/ikeward/units.toml.tmpl),
and a release for the Mac changes nothing there. A fix of the Mac's side is a new tag, and a new
pin here.

## The unit

mise installs ikeward for the tree alone. [`state.ikeward`](units.toml.tmpl) copies it to
`/usr/local/sbin/ikeward`, root:wheel and 0755:

- It makes `/usr/local/sbin` where a clean Mac lacks it, and keeps it root:wheel and 0755, so that
  the user cannot swap the binary there.
- The copy goes in under a temporary name first, and one there that differs is replaced.
- The check runs as the user, with `cmp` and `stat` of the directory and the file, so a bootstrap
  that changes nothing asks no password. Where mise has no ikeward, the unit alone fails.
- The role reads no value, and no secret.

`/usr/local/sbin` is on no `PATH`, as `/etc/paths` lists `/usr/local/bin` and not it. So a shell
finds no `ikeward`, and the pages and the runbook name `/usr/local/sbin/ikeward` in full. ws runs
it by sudo, by that path.

## The install

The profile is in a server's secrets, which the Mac decrypts by a touch of the Nano, so no unit can
read it. A person runs `ws macos ikeward install` once, as the user, for the server whose file holds
[the VPN's keys](../../values/README.md#the-vpns-keys), or the one `--server` names:

1. It stops where `/usr/local/sbin/ikeward` or strongSwan's swanctl is missing, and names
   `ws macos setup`, which installs both. Else ikeward's install would fail after the three touches.
   swanctl is `/opt/homebrew/opt/strongswan/bin/swanctl`, where ikeward runs it.
2. Where `/etc/ikeward` holds a profile, it runs `sudo /usr/local/sbin/ikeward status`, and goes
   on where the VPN is off, 5, and no tunnel daemon yields. Otherwise it stops, before the secrets,
   and names `ws macos ikeward off`. With no profile it asks no status.
3. In a temporary clone of the secrets, it reads `WS_IKEWARD_P12`, the `.p12` in base64,
   `WS_IKEWARD_SSWAN` and `WS_IKEWARD_PASSWORD` under the server's hostname, by `fnox get`
   ([A server's value](../secrets/README.md#a-servers-value)): three touches of the Nano.
4. As root, it removes a `/var/run/ws-ikeward` left over, makes it again, 0700, and writes
   `NAME.p12` and `NAME.sswan` there, root's and 0600. NAME is the server's name on the Mac, as
   ikeward names its files by it.
5. It runs `sudo /usr/local/sbin/ikeward install`, with the keys' `--dns`, `--domain` and `--floor`,
   and the password on its standard input alone.
6. It removes the directory, whatever install returns, and after a Ctrl-C too.

Not an install while on: ikeward's install then starts charon again, and drops each floor that the
values no longer name. A tunnel daemon's reject at its yield is that floor. The daemon adds it back
at its next read or try alone, so the network would go in clear until then.

`--dry-run` asks no status, as ikeward's dry run changes nothing, and reaches ikeward's install
alone: ws still decrypts, asks sudo and writes the files. So it refuses a missing tool all the same.
`/var/run` is on disk on macOS, so a crash leaves root's two files until the next install removes
them. The password is never on disk. CI's Mac has no Nano and no secrets, so no case of CI runs the
command, and a real Mac's trial does.

## The switch

ikeward's own `on` cannot take the VPN's networks alone, as a tunnel daemon routes them. A person
runs `ws macos ikeward on` and `off` as the user, and each calls sudo for its steps. `on` takes the
server whose file holds the keys, or the one `--server` names:

1. It runs `sudo /usr/local/sbin/ikeward status`. On 0 the VPN is on: it changes nothing, and
   skips the guard. On 5 it goes on. Any other status reads as failing, with that status, as the
   VPN may be on with a check that fails. It names `off`, then `on`, or `install` where
   `/etc/ikeward` is missing, as ikeward then holds no profile.
2. [The guard](#the-guard) reads that server's tunnel daemon. `--force` passes it.
3. The daemons yield the server's `WS_IKEWARD_FLOORS` ([A yield](../tunnel/README.md#a-yield)),
   and it waits until each took them.
4. It runs `sudo /usr/local/sbin/ikeward on`.
5. Where the yield or ikeward's `on` fails, it runs `off`'s steps, after a Ctrl-C too, and fails
   with the error. A failed `on` names `install` too, for a change of the floors since then.

`off` reads no values:

1. `sudo /usr/local/sbin/ikeward off --keep-floors`: the floors stay, so no range goes in clear.
2. It removes the yield, waits until the daemons route the ranges again, then removes the daemons'
   rejects at the floors.
3. `sudo /usr/local/sbin/ikeward off` removes the floors that are left.

Each step may run again, so `off` ends clean from any state that `on` leaves. It stops at a failed
step, and names itself. Not ikeward's `off` first: the floors would go before a daemon routes. Not
the daemons watching the VPN: the order would be a race. The yield takes the floors of the values,
and ikeward's `on` those that install gave it, so a change to `WS_IKEWARD_FLOORS` takes `off`, then
`install`, then `on`. Where the two differ, ikeward's `on` fails at a daemon's route, or a range
stays a reject with no floor: neither goes in clear. No check compares them, as ws reads no file
of ikeward's.

CI's Mac runs `on`, `off`, `status` and `uninstall` against a stand-in of ikeward, which logs its
calls ([The Mac](../../../.github/workflows/README.md#the-mac)). A real Mac's trial runs them
against ikeward.

### The guard

The server that holds the keys holds the profile's certificate too. While it may answer, the Mac's
VPN and its own take turns on one address. So the guard reads its tunnel daemon's state:

- No daemon of the server loaded passes, and so does a tier of `none`.
- A state missing or a tier empty refuses: the daemon's first round is under way, until which the
  file is missing or its tier empty. Wait, or pass `--force`.
- Any other tier refuses, and says that the server holds the same certificate.

A tier outlives a server that went down by about 45 s: the daemon misses its pings, then tries
each path again before its tier is `none`. So `on` refuses that long after the server goes down.

## The status

`ws macos ikeward status` reads, as the user, and changes nothing. It prints three readings:

- ikeward's own, by `sudo /usr/local/sbin/ikeward status`: its files and its socket are root's.
- The yield: each loaded tunnel daemon with the rejects that its state names as `yielded`. A
  daemon with no network under the floors holds none.
- [The guard's](#the-guard) reading for the server that holds the keys, or the one `--server` names.
  A `--server` that is unknown or holds no keys is refused, as `on` refuses it. Where no server is
  known without it, status says that the guard is not read, and goes on.

It exits 0 where ikeward's status gives on, and 5 where off. Any other status reads as failing,
with that status, and exits 1: the VPN may be on with a check that fails. It names `off`, then
`on`, or `install` where `/etc/ikeward` is missing.
It exits 1 too, with a `warning:` line, in these cases:

- While ikeward is on or failing, the server answers by a path, as the guard would refuse
  `on`. The server came back and the two take turns on one address, so the Mac's VPN goes silent,
  and ikeward's own status may say so by 1. The warning names `off`. A daemon in its first round
  shows no warning, as it has no tier yet.
- ikeward is on, and a loaded daemon's state has taken no yield. Its routes and ikeward's floors
  compete. A daemon with no state is in its first round and shows nothing.
- ikeward is off, and a daemon still yields. The warning names `off`, which takes the yield back.
- ikeward is failing, and a daemon yields: the VPN may be on with a check that fails, where a
  yield is the normal state. Where a reject stands at a floor, ikeward's own text names its `off`
  and `route delete`. Either takes the daemon's reject away, and its network goes in clear. So the
  warning says the rejects are the daemons', which `ws macos ikeward off` alone removes, as it
  takes the yield back.

`on` reads the guard once, and nothing of ws runs while the VPN is on. So a person runs `status`
to look, after the server comes back or where the VPN seems silent. Not macOS's switch in the menu
bar, which knows nothing of strongSwan. Not a watcher.

## The uninstall

`ws macos ikeward uninstall` takes the profile off the Mac, as the user. It reads no values:

1. Where `/etc/ikeward` and `/var/db/ikeward` are both missing, ikeward holds no profile: it
   changes nothing, and calls no sudo. ikeward's uninstall removes the first before the second, so
   one alone is a failed uninstall, to run again.
2. It runs [`off`'s steps](#the-switch), so the daemons take the ranges back.
3. `sudo /usr/local/sbin/ikeward uninstall` removes ikeward's files.

It stops at a failed step, and names itself to run again. Not ikeward's `uninstall` alone: it runs
ikeward's `off`, and the yield would stay. The role's binary and strongSwan stay, as setup installs
them.

## Root runs the user's files

ikeward starts Homebrew's charon, and runs swanctl, as root. Their files and libraries are the
user's, under `/opt/homebrew`, as Homebrew refuses root. A process of the user's that replaces one
can become root at the next `install` or `on`. The copy is such a path too: root copies mise's
ikeward, the user's file, with no SHA-256 check at that time, as mise checked it at install. This
breaks [the tunnel's rule](../../README.md#the-macs-tunnel), where root runs no file of the
user's. A person's command runs the binary, by sudo. Setup asks sudo for the copy where it
differs, and a converged run changes nothing.
