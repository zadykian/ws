# The gates

`make lint` runs the linters, and `make test` every test. CI's jobs `lint` and `test` run them, so
run both before a push. The lint plugin runs `make lint-file` on each file that Claude edits,
and `make lint-tree` as its turn ends. No hook runs a test
([Claude's hooks](../.github/workflows/README.md#claudes-hooks)). Any finding fails
`make lint`, warnings included. `.tools/` holds what the gates need beyond their linters: the pins,
the lists of files, the size cap, Vale's readers and the run of `deadcode`. It holds `words` too,
the check for the local list's words that the hooks and CI run
([The hooks](../.github/workflows/README.md#the-hooks)).

## Use

1. Run `make lint`, or `make -k lint` to run every gate past a failure. It needs unzip, on
   Linux or on macOS on arm64.
1. Run `make test` for the Go tests, under the race detector. A package that fails stops none of
   the rest. It needs a C compiler, for the race detector.
1. Run one gate by its target, such as `make vale`. A gate that checks files takes `FILES`, as in
   `make vale FILES=README.md`.
1. Fix each finding. Where a finding must stay, justify it in place with its linter's own inline
   mechanism and a reason, such as `//nolint:NAME // reason`. Fix a Vale alert by a rewrite of the
   sentence, as [the writing skill][writing] allows no exception to its rules. Delete a function
   that `deadcode` names, with its tests, as that gate takes no exception either.
   Never lower a severity or keep a baseline. An exclusion may scope a rule to the paths that the
   rule is for, and silences no finding in them.
1. Format a TOML file with `(cd .tools/lint && ../run tombi format --offline ../../PATH)`, and a
   Lua file with `.tools/run stylua --config-path .tools/lint/stylua.toml PATH`.

The gates are `shell`, `sizecheck`, `vale`, `rumdl`, `tombi`, `stylua`, `actionlint`, `zizmor`,
`gitleaks`, `gofmt`, `govet`, `golangci-lint`, `deadcode` and `govulncheck`. The `Makefile` gives the
command of each, and `lint/` each linter's config. `gate-pins.txt` holds each tool's version and
SHA-256 sums, which `.tools/run` reads. Go is devtools' Go: `.tools/run` takes its version from
`internal/devtools/tools.toml`, and its URL and SHA-256 from mise's lock of the guests, or the
Mac's on macOS.

## The pins

`make pins` bumps each pin it can read to its newest release, with its SHA-256 sums. It prints a
line a move, and writes the body of a pull request of the moves to `.cache/pins/body.md`. CI runs
it each week and opens that pull request ([The pins](../.github/workflows/README.md#the-pins)). It
reads:

- the gates of `gate-pins.txt` whose files are a GitHub release's;
- each unit of the roles' `units.toml.tmpl` whose url is a GitHub release's file, by a tag of
  `v{version}` or `{version}`;
- the modules of the host's Caddy, in the caddy role's `files/modules.txt`, by the latest version
  that Go's module proxy names;
- each side's mise tools, by `mise outdated --bump`, which installs nothing. Then
  `MISE_LOCKED=0 mise lock` writes the lock of each side that moved. That mise is the one ws pins,
  run with an environment of its own. A role's file is its side's own, or a plain `mise.toml`
  that links to `internal/PKG/tools.toml`. Such a shared file moves once for every side that
  loads it, and sides that find two newest versions of its pin fail the run;
- mise's own release, in `internal/setup/mise.go`, and the guests' image, the newest dated release
  of its Ubuntu version.

Beyond those:

- `pins/holds.go` lists the pins it holds, each with its reason.
- A gate whose version names a tool of mise's, as `lazygit-schema` names lazygit, takes that
  tool's pin. Where the tool moved, the run sums the gate's files again at the new version. A tool
  that stayed leaves the sums, so a file changed under its tag fails `.tools/run`.
- It leaves unchecked a pin of no GitHub release: the .NET SDKs and the fans driver's commit. The
  body names each one.
- It names in the body the step by hand that a tool's move wants: a new Fresh's action list.
- It names a newer SigNoz in the body alone, as the casting forges the compose files, and the
  dashboards want a refresh by hand.
- It never reads go.mod, the actions' SHAs, the npm lock or CI's image digests, each bumped by
  hand or by its own tool.
- It never reads the commits of the zsh plugins. Change one by hand in the Mac's
  [`mise.macos.toml`](../macos/roles/zsh/mise.macos.toml), and in the `mise.guest.toml` and
  `mise.host.toml` of [`ubuntu/roles/shell`](../ubuntu/roles/shell/README.md). A test keeps the
  three equal.
- It never reads the ISO that `ws macos servers stick` puts on a stick and the `metal` job installs.
  A new point release takes its line of `https://releases.ubuntu.com/26.04/SHA256SUMS` into
  [ubuntu.sha256](../internal/iso/ubuntu.sha256) by hand. Put a space in place of the `*` before the
  name, as the job and ws build the ISO's URLs from it. ws embeds the line, so a Mac takes the new
  ISO by a release of ws. A new series also changes `release` in
  [iso.go](../internal/iso/iso.go), and both URLs in `metal.yml`.
- It leaves a pin whose latest GitHub release is older, and the body names it. GitHub's latest is
  the newest by its commit's date, which a patch of an older line can be.
- It keeps a gate's or a unit's pin whole where the latest release lacks one of its files, or has a
  tag of another form. The body names the pin, and the file or the tag. The other pins still move.
  A SigNoz tag of another form gets such a note too. The same fault in a release of mise's own
  fails the run, and so does a missing file of a gate that follows a tool.

## A pin by hand

To bump a tool of mise's without `make pins`:

1. Change its version in its file.
2. In a copy of the tree, with git and the mise that ws pins, lock each side that loads the file. A
   `tools.toml` of `internal/` takes all three lines, as every side loads it. A role's
   `mise.guest.toml`, `mise.host.toml` or `mise.macos.toml` takes its own side's line alone.

   ```sh
   MISE_ENV=guest MISE_LOCKED=0 mise -C ubuntu/guest lock --platform linux-x64,linux-arm64
   MISE_ENV=host MISE_LOCKED=0 mise -C ubuntu/host lock --platform linux-x64,linux-arm64
   MISE_ENV=macos MISE_LOCKED=0 mise -C macos lock --platform macos-arm64
   ```

3. Take the tool's own step, where it has one:
   [Delve](../ubuntu/roles/devtools/README.md#the-tools) with a new Go,
   [docker-language-server and postgres-language-server](../ubuntu/roles/devtools/README.md#the-language-servers),
   [Fresh](../ubuntu/roles/fresh/README.md#a-new-version),
   [lazygit](../ubuntu/roles/lazygit/README.md#a-new-version),
   [fnox](../ubuntu/roles/secrets/README.md#fnox) and
   [the Mac's gh](../macos/roles/git/README.md#use).
4. Run `go test ./ubuntu/... ./macos/...`, which fails where a lock and its file disagree.
5. Once a machine runs the new version, delete the old ones there, after a bump by `make pins` too.
   mise asks before each, and keeps one that still runs:
   - on the host, `mise -C /opt/ws/ubuntu/host prune`;
   - in each guest, `mise -C /opt/ws/ubuntu/guest prune`;
   - on the Mac, `mise -C /opt/ws/macos prune`. There it also offers a version of your own that no
     config names.

## The gates of one file

After each edit, `make lint-file FILES=PATH` runs the gates of the file's kind on that file:

- Markdown: `vale`, `sizecheck` and `rumdl`, which reads every page, as a link may name a heading of
  another;
- YAML: `vale` and `sizecheck`, with `actionlint` and `zizmor` for a workflow, a composite action
  and `actionlint`'s config;
- Go: `gofmt`, `govet`, `golangci-lint`, `govulncheck`, `vale` and `sizecheck`;
- TOML: `tombi` and `vale`, but a spec, `vale` alone;
- Lua: `stylua`, `vale` and `sizecheck`;
- any other file: `shell` on a script, by extension, shebang or ShellCheck's shell directive,
  `vale` and `sizecheck`.

## Limits

- `vale` reads the comments of every file but Markdown through `.tools/vale-comments`. Of `#`
  comments and Lua's `--`, it reads full lines alone, so a comment after code escapes it.
- `vale` reads the text of each `errors.New` and `fmt.Errorf` outside the tests, and fails one over
  a sentence. It counts no last sentence that starts with run, set or pass, as the fix, and none
  that a verb such as `%s` alone fills at run time. An error built otherwise escapes it.
- `vale` reads each command's help through `.tools/vale-help`, from the tree that ws builds, but
  only where `FILES` is empty or holds a Go file.
- `golangci-lint` fails a top-level test that calls no `t.Parallel()`, and passes over subtests. A
  test that changes the process or a package variable stays serial. A program that a test writes and
  runs goes through [WriteProgram](../engine/core/effect/effecttest/program.go), which a parallel
  test needs.
- `golangci-lint`'s `forbidigo` is scoped to the tests of `e2e/host`, `e2e/guest`, `e2e/client`,
  `e2e/install` and `e2e/metal`, their unit tests too. There `t.Fatal`, `t.Fatalf` and `t.FailNow`
  fail it, as they print no error annotation where `e2e.Fatal` does.
- `govet` vets the Mac's build, and `golangci-lint` the build of the system that it runs on. So on a
  Mac no gate vets Linux's, which CI's `lint` does.
- `deadcode` judges the whole program, on Linux and on the Mac, so `lint-file` leaves it out. It
  sees no unused field, type or constant, and no method that an interface or reflection may reach.
  A function of a package that serves tests, such as `effecttest`, passes where any test calls it.
- `tombi` reads no role's spec, as `units.toml.tmpl` ends in `.tmpl`. ws's strict load checks a
  spec once rendered.
- `sizecheck` caps no data file, such as TOML, JSON or a conf file, and none that nobody writes
  here, such as foundryctl's compose files and Vale's vendored styles.
- No gate checks the style of YAML. A syntax error fails the tool that reads the file, and
  `make test` for SigNoz's `casting.yaml`. No tool reads the forms in `.github/ISSUE_TEMPLATE/`.
- `rumdl` passes a broken fragment in a reference-style link, and one on a folder.
- `zizmor` runs its online audits only where `GH_TOKEN` is set.
- The first `make lint` or `make test` downloads each tool that it runs into `.cache`, checked
  against its SHA-256.
- Go's build cache, `.cache/go-build`, grows without bound. Each checkout keeps its own, so a new
  worktree rebuilds it from nothing, and several at once can fill the disk. Run the gates in a warm
  checkout, link the large directories of `.cache` rather than copy them, and run `go clean -cache`
  where the disk runs short.

[writing]: https://github.com/zadykian/toolkit/blob/main/skills/writing/SKILL.md#the-caps-and-vale
