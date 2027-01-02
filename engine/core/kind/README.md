# ws's kinds

A kind is a resource type that ws writes once, in Go, for what mise's own parts lack. Such are a
check before a file replaces the live one, a restart owed across a failed run, a pinned SHA-256.
A unit is one resource of a kind, `KIND/NAME`, that a role's spec names. A role holds no Go, and a
kind names no role's word: a role's facts come in by its spec and its templates.

## Use

### The specs

To add a unit to a role:

1. In the role's `units.toml.tmpl`, add a table `[KIND.NAME]`. A kind's keys are the fields of its
   spec type, each with its contract, as `spec` in [spec.go](spec.go) lists the kinds: `fileSpec`
   in [file.go](file.go), `stateSpec` in [state.go](state.go), and so on.
2. Put its template or source beside the spec, named by a path from the role's directory. A Go
   template's name ends in `.tmpl`. In their place, `copy` of a `file` unit names a path on
   the machine, as a tool's that mise installed. Where nothing is there, the unit is due, and its
   apply fails.
3. Fill in the side's values by Go's templates. The spec's text fills as it loads, and a unit's
   template as it plans, with the machine's facts too ([funcs.go](funcs.go)). `{{ side }}` names
   the side, and `{{ self }}` the ws that runs the units: `["{{ self }}", "ubuntu", "{{ side }}"]`.
   `{{ tool "NAME" }}` is the version that `[tools]` of the role's mise files pins for NAME: its
   plain `mise.toml` or the side's own, as `mise.guest.toml`. A tool pinned in neither, or in
   both, fails the spec's load or the template's plan. A path into mise's installs names it, in
   the spec or in a file's template, so that it follows a bump. A wrapper so becomes a `.tmpl`.
   `{{ data "FILE" }}` is a TOML file below the role's directory, as a map. A file of pins that
   both sides install links there from `internal/`, so that one file holds them.
4. Where the unit needs another first, give `after = "KIND/NAME"` ([Limits](#limits)).
5. Where the unit suits some machines alone, give `when = { FACT = "WANT" }`, or `"!WANT"` where
   the fact must not give it. The facts are `whenFacts` in [when.go](when.go). A unit whose `when`
   fails plans nothing and says why, so an empty value of the side's turns its unit off. A command
   that a check of the doctor runs decides by the same facts, with `kind.Off`. It takes a `reboot`
   state's module, package and `when` from the loaded spec, with `kind.RebootOf`.
6. On Ubuntu, a side runs the specs of the roles that hold its mise file, `mise.guest.toml` or
   `mise.host.toml`. A unit of one side alone in a role of both holds `when = { side = "host" }`. No
   mise file names a unit.
7. Check it with `ws unit list` and `ws unit write --dry-run KIND/NAME`, below.

A new kind is a field of `spec` and an entry of `kindsOn` in [kind.go](kind.go). A new fact is an
entry of `whenFacts`, and a new template function a key of `facts`.

### ws unit

mise's plugin [`plugins/ws`](../../../plugins/ws) calls `ws unit` from its hooks to plan and apply
the units. Run it by hand to see or set up one unit, as root on a server and as the user on the
Mac:

1. Run `ws unit list` to see the units in the order they run.
2. Run `ws unit read UNIT` to see its state: `in-sync`, the first change's headline, `after UNIT`
   where it waits on a unit with changes, or `fails: WHY`.
3. Run `ws unit write --dry-run UNIT` to see its changes, a file's diff included but a secret's or a
   copy's. A copy's change reads "write PATH from SOURCE", also where its mode or owner alone
   differs. `ws unit write UNIT` sets up that unit alone. Both commands take `units` for every unit
   of the side, as mise calls them.
4. Run `ws unit active` on a server to see each systemd unit that a service keeps `running`, where
   its `when` holds, that is not active. Of the services that a compose unit's `compose.yaml`
   keeps running, each stopped or unhealthy one follows, and each that Docker restarted within 5
   minutes. The host's doctor runs it ([doctor](../../../ubuntu/roles/doctor/README.md)).

## Limits

- **One `after`.** A unit waits on one unit. One that needs several names one, and the order of
  names holds the rest, so a change to another role's chain can move it. Pin what must come first
  in the side's test of the order, `ubuntu/cli/order_test.go`.
- **A chain runs whole.** Units run by name, each moved behind the unit that its `after` names.
  A unit's whole chain runs before its next sibling by name. So two units after the same one never
  run side by side: the second waits for the whole chain of the first.
- **A plan reads what the units before it left.** A unit's template and its facts are read as it
  plans. In a dry run, a unit behind one with changes reads `after UNIT` and plans nothing more.
  So a unit that reads what another changes, as the size of a disk that grows, waits on that one:
  else the next run plans it again.
- **macOS takes `file`, `state` and `tree` alone.** The other kinds read apt, systemd, sysfs or
  `/proc`, and would read in sync there having done nothing, so the load refuses them.
- **A unit's command may meet a terminal.** A run of mise on a terminal passes it to each unit's
  command, as gh's login on the Mac needs. A tool that asks a question there holds the run until a
  person answers, so give each other tool its flag that asks none. `ws ubuntu host setup` and
  `ws ubuntu guest setup` give mise an empty input.
- **`keys` writes the whole file.** A key that its list lacks leaves the user's `authorized_keys`,
  one added by hand too. mise has no part for that file, and a `file` or `state` unit's headline
  names no key that leaves. A list that would let no one in fails the load.
- **Secrets.** A spec never names a secret's file with `root_file`, as a file's diff would show it.
  `envvar` takes an input from the run's env in the run of the side's task alone, so that a plan
  shows what the run changes. A command that is not ws's own gets no input in its env.
- **A plugin that mise refuses.** mise then drops every unit, with a warning, and exits 0
  ([The plugin](../../../ubuntu/roles/frame/README.md#the-plugin)).

## See also

- [The frame](../../../ubuntu/roles/frame/README.md): how a role sits in mise's config.
- `ws unit --help`, for each command's flags.
