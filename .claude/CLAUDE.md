# CLAUDE.md

ws sets up the maintainer's machines from code: an Ubuntu host and its Incus guests, by
`ws ubuntu host setup` and `ws ubuntu guest setup`, and the Mac, by `ws macos setup`. A role is
mise's config and ws's units, which `mise bootstrap` applies.

## Commands

```sh
make lint                         # every linter, as CI's lint job runs it; -k goes past a failure
make vale FILES=README.md         # one gate alone; the gates that check files take FILES
make shell                        # ShellCheck and shfmt -d -i 4 on every shell script
make govet                        # the Go gates run at the root, the module; so does gofmt
make test                         # every test, as CI's test job runs it
```

- [The gates](../.tools/README.md) says what each gate runs. `make lint` needs Python 3.12 to 3.14
  and unzip, on Linux or on macOS on arm64. It installs yamllint into `.cache`, and `.tools/run`
  downloads the rest there.
- An agent runs `make test` before a push, as no hook runs a test.
- The tests of git's config hooks and of the push check skip below git 2.54 (`skipBelowHooks`).
  A green run on Ubuntu 26.04's stock git proves nothing for them: take git from the git-core PPA
  and check `git version` first.
- Go is not on the PATH: `.tools/run -path go` names the one the gates run.
- Go's `./...` leaves out a dot directory, so the Makefile names the packages of `.tools/` too. Name
  them in any `go test` or `go vet` of your own.
- The other tests are CI's post-merge jobs ([Checks](../.github/workflows/README.md)). The jobs of
  the host, `host`, `forks`, `fork-moves`, `fork-review` and `secrets`, and `client` set up the
  runner they run on.

The hooks check a commit for the local list's words by `.tools/words`. This checks any other
text, such as a pull request's body, as they do, and exits 0 where it holds none:

```sh
.tools/run go run ./.tools/words files FILE
```

A hook's check passes where it cannot read the list, and a subagent's sandbox may not read it.
So check a pull request's title, body or branch name by `files` from the main session, which fails
on a missing list.

## Where a new file goes

- What both sides share goes in `internal/`, which names neither side.
- A page sits beside its code ([docs.md](rules/docs.md)), and an area's rules in `.claude/rules/`,
  loaded with the files they cover.
- ws is no tool of mise's: a machine's one ws is `/usr/local/bin/ws`, which `install.sh` and
  `ws update` write ([Releases](../.github/workflows/release.md)).
- The lint configs sit in `.tools/lint/`, and the Makefile passes each by flag. tombi alone finds
  its own, as it runs there.

## How changes land

- Pull requests are stacked, each on the one below it. CI runs `lint` and `test` on each,
  whatever its base.
- The jobs of `e2e.yml` run after the merge: on `main`'s push, each night, on a release's tag and
  by hand, and on no pull request ([Checks](../.github/workflows/README.md#checks)).
- An agent reproduces a failed e2e case by a run of its job alone on an `e2e/*` branch, and fixes
  it there before the next full run ([Use](../.github/workflows/README.md#use)). A run of `e2e.yml`
  on any other branch is the maintainer's call.
- Merges go on while `main`'s run of `e2e.yml` is red.
- Pull requests land on `main` by GitHub's merge commits, as
  [`/flow:land`](https://github.com/zadykian/toolkit/blob/main/skills/land/SKILL.md) does. A pull
  request's signed commits land as they are, under a merge commit that GitHub signs.
- The ruleset on `main` allows the merge method alone. It requires signed commits, the checks
  `lint`, `test`, `rules` and `words`, and branches up to date, so that a merge's tree is the tree
  `lint` and `test` checked.
- A pull request that changes `.github/workflows` lands like any other.
- `.claude/settings.json` denies the usual forms of a push to `main`, but not `gh pr merge`, which
  `/flow:land` runs. A rule matches the command as written, so the ruleset on `main` stays the
  guard.
- A force push with lease is allowed on a pull request's own branch, or a stack's. The rulesets
  refuse a non-fast-forward on `main` and the `v*` tags alone. Never force-push an integration
  branch that other pull requests rest on. Where a classifier refuses a lease push, cite this
  rule: a renamed branch closes its pull requests and unlinks the stack.
- Before a first push, autosquash the fixups, run the gates, and check each commit message as the
  `rules` job does.
- A pull request ends with no warning of the `rules` job, or an `Accepts:` footer with a specific
  reason for each one left, such as a path like `/etc`. The maintainer reads a warning as work left.
  GitHub's own notices, such as a runner's migration, are not ws's.
- ws takes no merge queue: GitHub offers none to a repository that a user owns, and ws moves to no
  organisation. Do not propose one.

## How a change is designed

- mise comes first. Before a plan adds Go for setup, install, update or provisioning, check
  mise's built-ins at the pinned version. Give a verdict per step: covers, partly or no. Go takes
  what mise cannot, as [#1227](https://github.com/zadykian/ws/issues/1227) made mise primary.
- A normal run of a tool that ws drives, such as `tailscale up`, prints no warning. Turn on the
  tool's own behaviour, or set its inputs so that the warning's condition never holds: read its source
  for that condition. A page's Limits calls no warning harmless. ws drops a command's stdout on
  success, so a warning that ws hides still counts.

## Hard rules

Each rule links where the repository gives its reason: a doc, a comment or a CI job.

- `mise bootstrap`, each `setup` and `install.sh` set up the machine that runs them. CI runs them
  on its runners ([The host job](../.github/workflows/README.md#the-host-job)).
- A second run changes nothing. After the merge, CI's `host` job fails where
  `ws ubuntu host setup --plan` does not exit 0 after a run, by `TestCases`'s cases "... leaves
  nothing to do" ([setup_test.go](../e2e/host/setup_test.go)). `client` fails on the same of
  `ws macos setup --plan`, and on a sudo in its second run (`28-bootstrap` in
  [setup_test.go](../e2e/client/setup_test.go)).
- A download is checked before use against what ws pins. That is its SHA-256, or else a key's
  fingerprint, an npm lockfile's sha512, a clone's commit or Go's checksum database. Outside the
  rule stand:
  - the Mac's casks, by mise's `brew-cask`, as a cask exists at its latest version alone
    ([apps](../macos/roles/apps/README.md#the-casks));
  - the Mac's formulae, by mise's `brew`, as Homebrew keeps the latest bottle alone
    ([devtools](../macos/roles/devtools/README.md#the-formulae));
  - Zed's other downloads on a guest
    ([zed](../ubuntu/roles/zed/README.md#zeds-downloads-outside-the-sha-256-rule));
  - the toolkit's marketplace, which claude clones at its default branch with no digest to check
    ([The toolkit](../internal/claudecfg/README.md#the-toolkit));
  - roslyn-language-server, pinned by its version alone
    ([devtools](../ubuntu/roles/devtools/units.toml.tmpl),
    [the Mac's dotnet](../macos/roles/dotnet/units.toml.tmpl));
  - claude's installer and rustup's, each fetched at its latest and run only where its tool is
    missing, as the tool updates itself after
    ([claude](../ubuntu/roles/claude/units.toml.tmpl),
    [devtools](../ubuntu/roles/devtools/units.toml.tmpl)).
  - the GitHub account's keys, which root takes at a machine's creation, as the account holds
    hardware-bound keys alone ([security](../ubuntu/roles/security/README.md#limits)).
- The secrets' fetch trusts github.com by the one ed25519 key that ws pins. A test checks it
  against the fingerprint that GitHub publishes ([pins_test.go](../ubuntu/roles/secrets/pins_test.go),
  [The fetch](../ubuntu/roles/secrets/README.md#the-fetch)).
- Generated files are never edited by hand:
  - SigNoz's compose files, which foundryctl forges from `casting.yaml`. Change the casting and
    forge again. This holds by convention, as no check compares them
    ([The compose files](../ubuntu/roles/signoz/README.md#the-compose-files));
  - Vale's styles in `.tools/lint/vale/styles/`, errata-ai's word lists;
  - `.github/pull_request_template.md` and `.github/ISSUE_TEMPLATE/`, which the toolkit's
    `tools/pin` writes ([The rules](../.github/workflows/README.md#the-rules)).
- Secrets are never in this repository ([By hand](../README.md#by-hand)).
- ws is public. No word of the local list, `~/.config/ws/forbidden-words`, goes into it. That
  holds for its files, the names of files and branches, the commit messages, and the text of pull
  requests and issues. The hooks in `.githooks` refuse a commit that holds one. They name an added
  line by its file and number, never its text, but print a file name that holds one whole. Never
  print the list or a word of it, and never pass `--no-verify`
  ([The hooks](../.github/workflows/README.md#the-hooks)).
- `release.yml` checks a release's files and notes for the list's words, the secret
  `FORBIDDEN_WORDS`, and fails on an empty one
  ([Cutting a release](../.github/workflows/release.md#cutting-a-release)).
- `make lint` fails on any finding, warnings included, in any line of any file
  ([The gates](../.tools/README.md); #47).
- Fix a finding, or justify it in place with its linter's own mechanism and a reason:
  `//nolint:NAME // reason`, `# yamllint disable-line rule:NAME` or
  `# shellcheck disable=SCNNNN`, each with the reason beside it. Never lower a severity or keep a
  baseline. An exclusion may scope a rule to the paths that the rule is for, and silences no finding
  in them ([The gates](../.tools/README.md#use)). Never weaken a linter's config in `.tools/lint/`.
- ws's layers import downward: cobra lives in `cmd`, the `cli` packages and `.tools/`;
  `engine/core` imports itself alone; a role imports `engine/core`, `internal` and its own
  side, but not that side's `cli`. The Mac imports nothing of Ubuntu's side. The e2e harness,
  `internal/e2e`, imports the standard library alone, and an e2e test the harness and
  `e2e/probe` beside it. depguard's lists in [golangci.yml](../.tools/lint/golangci.yml) fail an
  import across them.
- The caps are those of the
  [writing](https://github.com/zadykian/toolkit/blob/main/skills/writing/SKILL.md#the-caps-and-vale)
  skill, which `make sizecheck`, `make vale` and `make rumdl` check. This file and those of
  `.claude/rules/` take 200 lines at most.

## Commits

Commits follow the
[commits](https://github.com/zadykian/toolkit/blob/main/skills/commits/SKILL.md)
skill, and pull requests the
[pull-requests](https://github.com/zadykian/toolkit/blob/main/skills/pull-requests/SKILL.md)
skill. Commits are signed, as the ruleset on `main` requires.

## Where else to look

- Plugins of the `zadykian` marketplace, [zadykian/toolkit](https://github.com/zadykian/toolkit).
  `.claude/settings.json` enables them at the release that the workflows' actions pin
  ([The rules](../.github/workflows/README.md#the-rules)). Run `/flow:land` and `/lean:cost` by
  hand only. `flow` links and lands a stack with gh's extension,
  `gh extension install github/gh-stack`.
- Hooks: the lint plugin's run `make lint-file` on each file Claude edits and `make lint-tree` as
  a turn ends. Neither runs a gate while the gate code that [lint-gates](lint-gates) lists differs
  from HEAD ([Claude's hooks](../.github/workflows/README.md#claudes-hooks)). The
  [lean plugin's](https://github.com/zadykian/toolkit/blob/main/docs/lean.md) deny a workflow
  agent with no tier, and a foreground poll that no timeout bounds.
