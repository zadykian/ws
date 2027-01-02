# The Mac's frame

The frame is what each of the Mac's roles leans on in mise's config. It holds the run directory,
`/opt/ws/macos`, and the line that hands every unit of ws's to `ws unit`, by the plugin `ws`. The Mac
shares `mise.toml` alone with the server.

## Use

### A new role

1. Make `macos/roles/ROLE/`, with its page, `README.md`. The side's `conf.d` link leads to the
   roles' directory, so the role lands with its directory alone.
2. Put mise's own parts in its `mise.macos.toml`, where it has any. ws's units go in
   `units.toml.tmpl`, beside their templates ([kind](../../../engine/core/kind/README.md)), and no
   mise file names one. A `[tools]` that the server shares
   goes in a file of `internal/`, which the role links as its plain `mise.toml`. mise locks it in
   `macos/mise/mise.lock`, beside `mise.macos.lock`.
3. Put casks in `mise.apps.toml` ([The apps' env](#the-apps-env)).
4. Run `go test ./macos/...`. Its tests fail on a path of root's in mise's config.

### A copied tool

mise installs a tool under the user's home, on no shell's `PATH`, and the user may write it. A tool
that a shell, root or a daemon runs takes a copy of root's in `/usr/local/bin`, by a unit of its
role's:

```toml
[file.gh]
path = "/usr/local/bin/gh"
mode = 0o755
copy = '{{ call .ToolPath "gh" }}'
```

ws reads mise's file as the user. Where mise has no such tool, a plan shows the unit as
due, and a run stops there. `mise -C /opt/ws/macos which gh` then says why. A tool of Homebrew's
does not serve.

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

## Limits

- Run mise in `/opt/ws/macos`. Elsewhere ws fails the plan, and names that directory.
- Each unit's read checks every server's values. A bad value, a bad name or a clash between two
  servers fails every unit, and mise's plan stops before a change. Setup and the `servers` commands
  check them before mise runs. A `mise bootstrap` by hand does not, and may write mise's own files
  first.
- mise refuses the plugin where anyone but root or the user may change it, or a directory on its
  way. A plugin that mise does not load drops every unit, with mise's warning alone.
- mise runs `/usr/local/bin/ws`, which a unit keeps root's, as root runs it. A missing file fails
  the run and names `install.sh`.

## See also

- [The Mac](../../README.md#setup): how setup puts the tree, mise and the plugin in place.
- [The server's frame](../../../ubuntu/roles/frame/README.md).
