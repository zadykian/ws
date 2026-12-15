# The Mac's frame

The frame is what each of the Mac's roles leans on in mise's config. It holds the run directory,
`/opt/ws/macos`, the plugin `ws` that hands ws's units to `ws unit`, and the checks that keep a
unit from going unseen. The Mac shares `mise.toml` alone with the server.

## Use

### A new role

1. Make `macos/roles/ROLE/`, with its page, `README.md`. The side's `conf.d` link leads to the
   roles' directory, so the role lands with its directory alone.
2. Put mise's own parts in its `mise.macos.toml`, and a line `"ws:KIND/NAME" = "in-sync"` under
   `[bootstrap.packages]` for each unit of ws's. The units go in `units.toml.tmpl`, beside their
   templates ([kind](../../../engine/core/kind/README.md)). A `[tools]` that the server shares
   goes in a file of `internal/`, which the role links as its plain `mise.toml`. mise locks it in
   `macos/mise/mise.lock`, beside `mise.macos.lock`.
3. Put casks in `mise.apps.toml` ([The apps' env](#the-apps-env)).
4. Run `go test ./macos/...`. Its tests fail on a unit's line that is missing or extra, a `ws:`
   line in an apps' file, and a path of root's in mise's config.

A spec loops over `.Servers` within one unit, as a unit for each server would need a line that
comes and goes with the server.

### Root's paths

mise's config holds no path of root's: no `[bootstrap.files]` or `[bootstrap.directories]` with
an owner, a group or a target outside `~/`. ws's units hold them, as mise takes any mode. A unit
reads as the user and asks sudo for a change alone, so a run that changes nothing asks no
password. A file of root's that a unit writes is readable by all, or its spec fails to load.

A `[dotfiles]` entry must never replace the user's own file. Take one made where missing alone
(`create_if_missing`), one that sets the permissions alone, a line edit, a merge, or a link into
the tree (`mode = "symlink"`). A link never replaces a real file: mise stops the run and names it.
A copy, a template or inline content overwrites the file on each apply. `bootstrap plan` shows no
`[dotfiles]` entry, and `bootstrap status --missing` does, which setup's plan reads too.

### The apps' env

The env `apps` loads each role's `mise.apps.toml`, and no other run does. Setup runs the bootstrap
with the env `macos`, then with `-E ws,apps`: mise ends a run at its first failed step, so a
failed cask stops none of ws's units. The plan and the status read both envs.

### The check of the values

A template in the root's [`mise.macos.toml`](../../../mise.macos.toml) runs
`ws macos values check` before any unit reads a value. So a plan or a run fails at a bad or
missing key, and names it with its file. A template runs it, as a template renders before the
units' phase. The same file holds `ws macos doctor`'s check `values`, which runs it too, as the
values are the frame's and no role's.

## Limits

- A line gone from a role's `mise.macos.toml` is a unit that no run sets up, with no error of
  mise's. ws's read then fails every plan and run where that unit has a change, and names it. A
  unit already in sync passes.
- Run mise in `/opt/ws/macos`. Elsewhere ws's read fails every line, and names that directory.
- Each unit's read checks every server's values. A bad value, a bad name or a clash between two
  servers fails every unit, and mise's plan stops before a change.
- mise refuses the plugin where anyone but root or the user may change it, or a directory on its
  way. A plugin that mise does not load drops every unit, with mise's warning alone.
- mise runs `/usr/local/bin/ws`, which a unit keeps root's, as root runs it. A missing file fails
  the run and names `install.sh`.

## See also

- [The Mac](../../README.md#setup): how setup puts the tree, mise and the plugin in place.
- [The server's frame](../../../ubuntu/roles/frame/README.md).
