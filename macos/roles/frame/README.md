# The Mac's frame

The frame is what each of the Mac's roles in mise's config leans on. The user runs one
`mise -C /opt/ws/macos bootstrap`: mise's own parts first, then ws's units, which mise
hands to the Mac's `ws unit` through the plugin `ws`. Setup then runs it again with `-E ws,apps`,
which loads the apps' files too ([The apps' env](#the-apps-env)). The Mac shares `mise.toml` alone
with the server, and loads no file of the server's.

## Its files

| File | What it holds |
| --- | --- |
| [`mise.toml`](../../../mise.toml) | Both sides': mise's settings, `locked` among them, and no pin of ws. |
| [`mise.macos.toml`](../../../mise.macos.toml) | The Mac's: the frame's line, `ws:state/ws-binary`, and [the check of the values](#the-check-of-the-values). |
| [`plugins/ws`](../../../plugins/ws) | The plugin: a hook runs one `ws unit read` or `ws unit write` ([ws unit](../../../engine/core/kind/README.md#ws-unit)). |
| `units.toml.tmpl` here | The role `frame`: the unit that keeps the owner and mode of `/usr/local/bin/ws`. |

## Where it sits

`ws macos setup` puts these in place ([Setup](../../README.md#setup)).

- `/opt/ws` is the tree at the release, root's, which no one else may write.
- `/usr/local/share/mise/plugins/ws` links to the tree's `plugins/ws`, root's, where mise finds a
  system plugin and loads it as it stands. mise refuses it where anyone but root or the user may
  change it, or a directory on its way, `/opt` and `/usr/local/share` included. A
  `[bootstrap.plugins]` entry would install the plugin again on every run, with a warning. A
  plugin that mise does not load drops every unit with mise's warning alone, as no hook runs.
- `/usr/local/bin/mise` is the pinned mise, checked by its SHA-256.
- `/etc/mise/miserc.toml` names the env `macos` as the set `ws`, which loads `mise.macos.toml` and the
  fragments. `/etc/mise/config.toml` trusts the tree, so that a run by hand needs no `mise trust`.
- mise runs as the user, and the plugin runs `/usr/local/bin/ws`. The Mac's `ws unit` refuses
  root.

## Root's paths

mise reads a file of root's as the user, and through sudo only where the user cannot read it. It
asks before a write only on a terminal, in a run with no `--yes`. It expands a `~/` target, reads
and writes it as the user, and uses sudo only where that is denied. It makes a directory's missing
parents, and none of a file's. The Mac's config still holds no path of root's: no
`[bootstrap.files]` or `[bootstrap.directories]` with an owner, a group or a target outside `~/`.
ws's units hold them, with the first guard below, as mise takes any mode.

- A read needs no password. The Mac's `ws unit` reads root's paths as the user, and a run state's
  check runs as the user too. A file of root's is readable by all, or its spec fails to load
  ([file](../../../engine/core/kind/file.md)).
- ws asks sudo for a change alone. A run that changes nothing
  asks no password. A change needs a terminal, or a sudo that asks none, as CI's runner has.

A `[dotfiles]` entry stands under `~/`, where it never replaces the user's own file: one made
where missing alone (`create_if_missing`), one that sets the permissions alone, a line edit, or a
merge. A merge owns the keys of its source alone. `merge = "missing"` adds a key the file lacks
and overwrites none. `merge = true` holds its keys at the source's values, over a value set by
hand. Every other key stays the user's. A copy, a template or inline content overwrites the file
on each apply, and a link stops the run where a file stands. `bootstrap plan` shows no such entry,
and `bootstrap status --missing` does, which setup's plan reads too
([Setup](../../README.md#setup)).

## A role's layout

A role keeps its directory, `macos/roles/ROLE/`, and its page there. Its spec,
`units.toml.tmpl`, sits beside its templates and sources. Its mise file is `mise.macos.toml`, which
holds its lines and mise's own parts, such as casks and tools, and `mise.apps.toml` where it
installs apps ([The apps' env](#the-apps-env)). The frame holds none: its line is
the root's ([The check against a silent skip](#the-check-against-a-silent-skip)). The side's one
link, `macos/mise/conf.d`, leads to `../roles`, so a role lands with its directory alone.

Each unit of a spec is a line `"ws:KIND/NAME" = "in-sync"` under `[bootstrap.packages]` in the
role's `mise.macos.toml`. The lines follow no server: a spec loops over `.Servers` within one unit,
as a unit a server would come and go with its line ([The facts](../../facts/README.md)).
[`TestMacSpecsMatchMiseLines`](../../cli/specs_test.go) fails on a line missing or extra.
`TestTheMacLinksItsRoles` fails where the link leads elsewhere or its directory holds a file, and
`TestMacConfigHoldsNoRootPath` on mise's own root path, or a `[dotfiles]` entry that may replace
the user's file.

## The apps' env

The env `apps` loads a role's `mise.apps.toml` and no other run does. Setup runs the bootstrap
with the env `macos`, then `mise -E ws,apps bootstrap`, so that a failed cask stops no unit of
ws's: mise ends a run at its first failed step. The apps' files hold mise's own parts, casks and
the Dock's apps, and no `ws:` line. `TestTheAppsEnvHoldsNoUnit` fails on one, as a run without the
env would fail it. The plan and the status read both envs.

## ws at a fixed path

mise runs `/usr/local/bin/ws`, the file `install.sh` writes ([Setup](../../README.md#setup)). A
LaunchDaemon runs as root from a path of root's alone. The unit `state/ws-binary` keeps the file
root:wheel and 0755, with no copy: as root it sets the owner and the mode, and its check, `stat`,
runs as the user. A missing file fails the run and names `install.sh`. The unit stays for its
line, [the check against a silent skip](#the-check-against-a-silent-skip), and the tunnel's key
waits on it.

## The check against a silent skip

A line gone from a role's `mise.macos.toml` is a unit that no run sets up, with no error. The read
hook gets every line of mise's plan, and runs `ws unit read --whole`. Where the specs hold a unit
that the lines lack, and it has a change, each unit fails and names it, and so does every plan and
run. mise reads the lines again before it installs, without those in sync, so a lacking unit in
sync passes. mise calls the hook for a line alone, so the frame's own line keeps it called. That
line sits in the root's `mise.macos.toml`, not in the role. A run from `/opt/ws` loads no role, but
still calls the hook. Outside the run directory, `/opt/ws/macos`, the read fails every
line, in sync too, and names that directory. The server's check, a file that runs `ws unit verify`,
is one of mise's root files, which the Mac's config holds none of ([Root's paths](#roots-paths)). Its one file,
the user's under `~/`, holds [the check of the values](#the-check-of-the-values). Nor can a unit
run `verify`: it calls mise, whose read would call that unit again.

## The check of the values

`~/Library/Caches/ws-values.checked`, in the root's `mise.macos.toml`, is a template that runs
`ws macos values check`. The plan and the run fail, before any unit reads a value, where
a server's file holds a bad key or lacks one. The message names each key
with its file. The file is the user's, with no owner or group, so mise reads and writes it as the
user and asks no password. macOS always has that directory. The file is not under `/etc/ws`, whose
files are root's and ws's units'. Nor is it a unit of ws's: a unit runs in the packages'
phase, and a template renders before it.

The template runs `/usr/local/bin/ws`, and fails a run without it, naming `install.sh`. A pass
prints one line, so that the next plan finds the file unchanged. `TestValuesCheckRunsTheCommand`
runs the file's command with a stand-in for ws.
