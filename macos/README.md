# The Mac

The Mac's side sets up the Mac that works on ws's servers. It covers ssh to each server and its
guests, and Touch ID for sudo. It sets up git, lazygit, Zed, Fresh, Rex, the
shell, the apps and the secrets' tools. `ws macos setup` runs mise's bootstrap over the roles in [`roles/`](roles),
as the server's side does with its own.

## Use

### Setup

1. Take the runbook's steps before setup, which install ws ([the runbook](runbook.md)).
2. Run `ws macos setup` as yourself, in a terminal. It asks for sudo's password where a change
   needs root, and opens Apple's dialog for the command line tools where they are missing. Its
   first run logs gh in, in the browser ([GitHub](runbook.md#github)). After it, Touch ID answers
   sudo in Terminal.app ([sudo](roles/sudo/README.md)).
3. Log out and in, log Tailscale's app in, then run `ws macos setup` again, by
   [the runbook's order](runbook.md#the-bootstrap). That run installs the apps, and ssh takes each
   host's address on the tailnet ([The node](roles/tailscale/README.md#the-node)).
4. Add each server after setup ([A new server](../README.md#a-new-server)).

`--plan` and `--in-place` work as on the server ([The server's runbook](../ubuntu/runbook.md)).

### What the Mac reports

- `ws macos doctor` says whether the running Mac works ([The doctor](#the-doctor)).
- `ws macos setup --plan` shows what setup and the units would change, the preferences, the Dock,
  the login items and the dotfiles included.
- `ws macos servers list` shows each server's link on the tailnet.
- `ws macos servers check` signs once by a card, which may ask for its PIN and a touch. It then logs
  in to each server's host by the tailnet and by its public address, and to its guest `main`.

### The doctor

`ws macos doctor` runs, as yourself, the checks that the roles hold as mise's `[doctor.checks]`.
It prints `PASS`, `FAIL` with its hint, or `SKIP` for each, and exits 1 where one fails or times
out. It changes nothing and asks no sudo. `--json` prints mise's report, as on the server
([doctor](../ubuntu/roles/doctor/README.md#use)). Run it when something is off.

| Check | Mise file | Fails where |
| --- | --- | --- |
| `values` | the root's | a server's `values.yml` holds a bad or missing key |
| `tailnet` | tailscale | the Mac's node is not up within 10 s |
| `agent` | ssh | gpg's agent lists no card's key of `WS_KEYS`, as with none plugged in |
| `servers` | ssh | the Mac has no server, no card signs, known_hosts lacks a host's key, or ssh with `BatchMode` fails to log in to a host by either path, or to its `main` |

`servers` fails by plan for every host while Tailscale is down, and for a new server until its
enroll. mise shows a check's hint alone, so the hint names the read to run by hand:
`ws macos values check` or `ws macos servers check`, each of which prints a line for each
problem. Whether the Mac differs from the tree stays `ws macos setup --plan`'s question, and a step
by hand, as FileVault, the runbook's.

### The installer's stick

One USB stick installs a bare-metal server: a FAT volume named `CIDATA`, which holds the installer's
files and the server's answers.

1. Run `ws macos servers stick` in a terminal, with the stick plugged in. It takes the Mac's one
   external USB disk, and asks before the erase, which only `yes` starts. With several plugged in it
   lists them, and `--disk diskN` picks one. It refuses any other disk, so the Mac's own too.
2. Run the `ws macos servers add` that it prints at its end, with the server's name and address. The
   answers take the place of an earlier server's there, so one stick serves each in turn.

- The first run fetches Ubuntu's ISO, 2.9 GB, into `~/Library/Caches/ws`, and checks it against the
  SHA-256 that ws pins. A later run takes it from there. Delete it once no stick is left to make.
  A newer ws may pin a newer ISO, and the older one stays there until you delete it.
- `--volume /Volumes/CIDATA` takes a volume that you erased yourself as MS-DOS (FAT) named `CIDATA`,
  and erases nothing. Its other files stay, and so do an earlier server's answers: run
  `ws macos servers add` before you boot a server from it.
- The disk may change its number between the question and the erase. ws finds it again by its model,
  size and volumes, and stops where the disk is gone or has a twin.

### The servers' values

ws is public and names no server, so each server's values go in a file on the Mac alone
([The Mac's values](values/README.md)). `ws macos servers add`, `enroll` and `remove` each take the
server's name as their argument. Copy the files off the Mac before you erase it
([Before the erase](runbook.md#before-the-erase)).

## Limits

- Setup runs as the user. It refuses a tree in `/opt/ws`, or a directory above it, that another
  user owns or others may write: mise would run that tree's config as the user.
- A run that changes nothing asks no password. A file in the home that the user may not change
  stops the run, as sudo would leave root's files where the user's go.
- A `mise.local.toml` in `/opt/ws/macos` replaces a check of its name. CI's job writes one. On a
  Mac, a release's setup removes it, as it replaces a tree that differs from the release's. It
  refuses a clone in `/opt/ws`, whose commits would go with it.
- Failed logins ban the Mac's address on a server for an hour.
  `ssh -o HostName=ADDRESS -o Port=PORT host.NAME` from another address reaches the host, and
  `fail2ban-client set sshd unbanip BANNED` there lifts the ban of the Mac's address BANNED. At
  home the router's loopback gives every login of the LAN the router's LAN address, so BANNED is
  that address.

## See also

- [The runbook](runbook.md): the Mac's steps by hand.
- [The Mac's frame](roles/frame/README.md): how a role sits in mise's config.
