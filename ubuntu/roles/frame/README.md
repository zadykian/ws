# The frame

The frame is what each role of mise's config leans on. One `mise bootstrap` sets up a side, from its
run directory, `ubuntu/guest` or `ubuntu/host` of the tree at `/opt/ws`. mise runs its own
parts first, then hands ws's units to `ws unit` through the plugin `ws`. So a role is mise's config
and a spec of units, and adds no file that another role shares.

## Use

### A role's layout

To add a role:

1. Make its directory, `ubuntu/roles/NAME/`, with its page, `README.md`, and its line in the root
   README.
2. Write its mise files by env: `mise.guest.toml` for what every guest gets, `mise.host.toml` for
   what every host gets, or both. They say which side runs the role, so a role of ws's units alone
   holds one too, with a comment alone in it. A plain `mise.toml` loads in every env. A role holds
   one only for the `[tools]` that the Mac shares, as a link to a file of `internal/`. mise locks
   its pins in each side's `mise/mise.lock`, beside the env's own lock.
3. Write its spec, `units.toml.tmpl`, where it has units, with the templates and files that it
   names beside it ([The specs](../../../engine/core/kind/README.md#the-specs)). A Go template ends
   in `.tmpl`.
4. Name no unit in a mise file: ws takes them from the specs. A unit of one side alone, in a spec
   that both sides load, names its side in `when = { side = "host" }`.
5. Run `go test ./ubuntu/cli/`. It fails on a spec with no side's mise file beside it, which would
   run nowhere.

The side's link, `ubuntu/guest/mise/conf.d` or `ubuntu/host/mise/conf.d`, loads the new directory
with no edit.

### The order

mise runs its parts in its own order: the plugins, the files, the packages, the services, the
firewall and the tools. Then the line `"ws:units"` of the root's config calls `ws unit write units`
once, which runs every role's units in the order of their `after`.

- A unit that needs another role's names it in `after`. A unit's name is unique across roles:
  start it with the role's name.
- A service of mise's runs before any unit. A service that needs a unit's package or file is a
  `service` unit instead.

### Secret inputs

A host's secret is an input of mise's, which a role declares in its `mise.secrets.toml`, one form
each, with a comment above it:

```toml
WS_GIT_TOKENS = { env = "WS_GIT_TOKENS", allow_empty = true, description = "git's tokens for servers besides GitHub" }
```

1. Name the input as fnox and the variable name it. One role declares it.
2. Seal it for the host's services by a `credential` unit
   ([credential](../../../engine/core/kind/credential.go)).
3. Once a release declares it, set its value on the Mac by `ws macos secrets set NAME`
   ([ws macos secrets set](../../../macos/roles/secrets/README.md#ws-macos-secrets-set)).

The `description` says what an empty value means:

- An optional input's, beside `allow_empty`, names the part of the host that an empty value leaves
  off. The inputs of one part share its text.
- An input that a host cannot do without takes no `allow_empty`, and its `description` names the page
  of its value. The task prints it where the value is empty.
- An input whose empty value leaves nothing off, as `WS_VPN_PASSWORD`, takes none.

The host's [secrets task](../secrets/README.md#the-task) alone loads these files, and gives the
inputs their values from fnox. A guest declares no input: its host keeps its secrets, and serves
them by sockets.

## Limits

### mise's merge

- mise merges `[bootstrap.packages]` across files, but keeps a path's or a service's entry whole. A
  later env's entry replaces an earlier one.
- Where two roles declare one path, mise keeps the later file's by name and drops the other with
  no error. So a path is one role's.
- mise makes no missing parent: a new directory of mise's files is a `[bootstrap.directories]`
  entry.

### mise's plan and notify

These held on mise 2026.11.9. Check them against the pinned mise before you rely on one.

- `bootstrap plan` gives ws's units one row, which names each unit that is due.
  `ws unit write --dry-run units` shows each change.
- `bootstrap plan` leaves out `[dotfiles]`, `[tools]`, the hooks, the tasks and `[doctor.checks]`.
- A static unit, such as `systemd-sysctl`, takes a notify only with `enabled = false`: unset means
  true, and the plan exits 1.
- A `[dotfiles]` merge cannot remove a key.
- `[vars]`'s `_.file` reads flat scalars alone, while `read_yaml` in a template reads nested
  values.
- A failed restart heals at the next run. A failed reload, or a run killed before the notify, is
  never made up.

### The machine's env

The machine's miserc, `/etc/mise/miserc.toml`, names the side's one env: `guest` or `host`. The
side's setup writes it, with `/etc/mise/config.toml`, which trusts `/opt/ws`.

- The secrets task runs with the env `secrets` added, and no other run loads it.
- `ws update` refuses a miserc of another env, or of two: run the side's setup again.
- A tool installs only as the side's lock holds it.
- `mise settings get locked` reads the config of the directory it runs in, so it prints `false`
  outside the tree.

### Secret inputs in a run

- The secrets task sets each input, empty where the secrets' repository lacks it or holds no value.
  An input with no `allow_empty` may not stay so. The task asks mise for each input's state and
  refuses before any change, as a bootstrap reads no input that only ws's units take.
- A run without the env `secrets` loads none of these files, and plans no change of theirs.
- No command that ws starts gets an input in its env, but a command of ws's own. A command that
  needs a value takes it on its standard input or from a file of root's.
- What mise itself runs, as its apt packages and their maintainer scripts, keeps every input.
- ikeward's install, tailscale's up, otelcol's `claude.env` and notify's `notify.env` take their
  inputs with no credential ([The profile's inputs](../ikeward/README.md#the-profiles-inputs),
  [The input](../tailscale/README.md#the-input),
  [claude's metrics elsewhere](../otelcol/README.md#claudes-metrics-elsewhere),
  [The inputs](../notify/README.md#the-inputs)). The bot's token takes none, as an alert must
  outlive a broken TPM seal.
- `ws ubuntu host ikeward values`, a command of ws's own, writes the VPN's values to a file of
  root's ([The VPN's values](../ikeward/README.md#the-vpns-values)).

### The plugin

The side's setup links the tree's `plugins/ws` into `/usr/share/mise/plugins`, where mise loads a
system plugin with no entry. mise refuses a system plugin that anyone but root may change, or a
directory on its way. So setup refuses `/`, `/usr`, `/usr/share` or `/opt` where a group or others
may write it.

- A plugin that mise does not load drops every unit, with mise's warning alone and exit 0, in a
  `mise bootstrap` by hand.
- Run mise in the side's run directory. A run from `/opt/ws` loads no role, so ws fails its plan and
  names the directory. mise may have written files of its own by then.

### ws at a fixed path

ws is no tool of mise's: mise would install it by version, at a path that neither a unit of
systemd nor a person can name. `/usr/local/bin/ws` is the machine's one ws, which `install.sh` and
`ws update` write, and each unit that runs ws fails without it.

A trial installs the tree's build there by [`.tools/install-build`](../../../.tools/install-build),
runs `ws ubuntu guest setup --in-place`, and ends by `ws update`. That takes a build that is no
release as older than any release. Move a clone in `/opt/ws` away before it, as the setup that
`ws update` starts refuses one.

ws embeds no binary. mise comes as its pinned `.tar.zst`, which ws unpacks by klauspost/compress,
as Go's standard library has no zstd. A host pushes its own mise into its guests after ws. fnox
stays a tool of mise's, with mise's lock and attestations, as a host and the Mac alone need it.

### The values file

A host's values are its `/etc/ws/values.yml`, and a guest's own are
`/etc/ws/guests/GUEST/values.yml` on that host. Both are the owner's, root's and mode 600. A host's
first boot writes its file, with the keys of `servers add` alone, and no later run changes it.

- A key that a file leaves out takes the default that its role's page names, and so does every key of
  a missing file. So each release's own default reaches the machine.
- In a guest, `/etc/ws/values.yml` is the host's copy of the guest's file, with the host's own keys
  after it. The host's next setup replaces a change made there.
- No run makes the directory of a guest that has no file yet: `install -d -m 700 /etc/ws/guests/GUEST`
  on the host does.

### The check of the values

Setup checks the values before mise runs: a bad value in `/etc/ws/values.yml` stops its run or
plan before any write, naming its key and its rule. So does, on a host, a key that the host writes
in a guest's own file: `WS_KEYS`, `WS_NIGHTLY_UPGRADES_ENABLED` or the VPN's keys. `WS_REVIEW` in
two guests and a bad value of the VPN's file stop it too. The error ends with the mend, which is
on the host for a guest's value too. A missing file passes.

Any other bad value of a guest's file stops the host's run later, at the first unit that reads the
file, and the units before it still apply. `ws ubuntu host values check` names each such file before
a run.

In a `mise bootstrap` by hand, ws's units refuse the value, and mise may have written files of its
own by then.

## See also

- [kind](../../../engine/core/kind/README.md): the units and their kinds.
- [The Mac's frame](../../../macos/roles/frame/README.md): the same frame on the Mac.
- [The host job](../../../.github/workflows/README.md#the-host-job): CI's runs of both sides.
