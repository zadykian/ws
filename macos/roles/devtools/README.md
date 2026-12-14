# devtools on the Mac

The `devtools` role puts Go, gpg, the YubiKey's command line and the command-line tools on the Mac,
by [`mise.macos.toml`](mise.macos.toml) and its `mise.toml`, as the server's
[devtools](../../../ubuntu/roles/devtools/README.md) does on Linux. It installs a guest's language
servers too.

## Use

- `make pins` bumps `[tools]` and writes the locks ([The pins](../../../.tools/README.md#the-pins)).
  By hand, change `[tools]` of `mise.macos.toml`, then run `MISE_LOCKED=0 mise lock` for
  `macos-arm64`. Node's link names its version, so a bump of Node changes it too.
- Go, gopls and the github servers are a guest's too, pinned once in
  [`tools.toml`](../../../internal/devtools/tools.toml), this role's `mise.toml`. A bump there
  locks each side that loads it ([The tools](../../../ubuntu/roles/devtools/README.md#the-tools)).
  Go's link reads its version by `tool`.
- To upgrade the formulae, run `ws macos upgrade`
  ([the runbook](../../runbook.md#what-stays-by-hand)), as mise never upgrades one by itself.
- Make gpg's keys and the YubiKey's by hand.

### The formulae

mise installs the formulae by its `brew` manager, which needs no Homebrew. It pours Homebrew's
bottles, and checks each against the SHA-256 that Homebrew's API gives at run time. A formula takes
the latest alone, as Homebrew keeps the current bottle only. So the formulae are outside the
SHA-256 rule of the pinned downloads.

`fd`, `ripgrep` and `tokei` stay formulae. A tool of mise's is on no `PATH` on the Mac, and each
would take a link of ws's. `tokei` has no build to lock either: mise's registry builds it by cargo.

### The language servers

The Mac runs a guest's language servers, pinned once for both sides, so that Fresh's one config
meets the same servers on both sides. gopls, `postgres-language-server` and
`docker-language-server` are tools of mise's, locked, and on no `PATH`. An editor names each by its
path, which `mise -C /opt/ws/macos which NAME` prints. Zed's extensions still fetch their own.

The npm servers come from a guest's lock, in [langservers](../../../internal/langservers/README.md),
under the Node that `[tools]` pins: `vscode-html-language-server`, `docker-langserver`, the
ansible server and `sql-formatter`, in `~/.local/lib/language-servers`. The unit runs `npm ci` as
the user, by `mise exec`, where the stamp of the two files' sums fails its check. Each server
starts by `env node`, so `/usr/local/bin/node` links to mise's Node: `/etc/paths` names
`/usr/local/bin` for a login shell.

### The PATH

A login shell finds the formulae, the casks' commands, such as Zed's, and Go by a file in
`/etc/paths.d`, where Homebrew is not set up.

jq is Apple's `/usr/bin/jq`, which macOS ships from version 15, and no formula. A login shell reads
`/etc/paths` before `/etc/paths.d`, so `/usr/bin` comes before `/opt/homebrew/bin`, and a shell
would never run the formula's.

## Limits

- A shell open before the first run finds none of the tools until it logs in again.
- gpg's pinentry is `pinentry-mac`: gnupg's own is a curses program, which finds no terminal where
  an agent asks. The setting is the user's after the first run.
- A first run pours about 30 bottles, as `gnupg` brings its dependencies.

## See also

- [The Mac's checks](../../checks/README.md): trials 1 and 9 try the tools and gpg on a real Mac.
