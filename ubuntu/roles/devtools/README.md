# devtools

The `devtools` role installs Node, the .NET SDKs, gh, glow, the libraries headless Chromium needs,
Go, gopls, Delve, roslyn-language-server, the SQL and Docker servers and rustup. The sources, the
packages and the tools are mise's, in [mise.guest.toml](mise.guest.toml). The tools' links, the
.NET SDKs, gh's settings and login, roslyn-language-server, the npm servers and rustup are units
of [units.toml.tmpl](units.toml.tmpl). Those of the account run as root. [paths.go](paths.go) names
the servers' paths for Zed's and Fresh's tests.

`state/devtools-rustup` installs rustup and Rust's stable toolchain in the user's home, where
`~/.cargo/bin/rustup` is missing. Once there, rustup updates itself, so ws leaves it alone.

## The sources and the packages

`mise bootstrap` writes each source as `/etc/apt/sources.list.d/mise-NAME.sources`, with its key,
which it keeps only where its fingerprint is the one `mise.guest.toml` pins. A key whose
fingerprint differs fails the run. mise never removes a source or a package. A source that a
vendor's own instructions added, such as NodeSource's setup script, leaves a file that conflicts
with ours: remove it by hand.

- Node comes from NodeSource's `node_24.x`, and the package follows that repository's latest.
- glow comes from Charm's repository, and gh from GitHub CLI's. Its key file holds two
  certificates, one that expired in 2026 and the one that signs: both are pinned.
- libicu78 is the ICU that the .NET SDKs need, and leave to the system.
- The libraries for Chromium are fixed packages, with apt's own recommends.

## The .NET SDKs

`tree/devtools-dotnet` unpacks Microsoft's tarballs of the SDKs 10.0.404 and 11.0.100 into
`/usr/local/share/dotnet`, side by side. Ubuntu's archive holds 10.0.1xx alone, and no .NET 11.
Each tarball is checked against the SHA-256 that the unit pins for its architecture, and a new pin
replaces the directory whole ([tree](../../../engine/core/kind/README.md#tree)).

- `/usr/local/bin/dotnet` links the root's `dotnet`. `/etc/dotnet/install_location` names the
  root for a tool's own program, such as roslyn-language-server's, which else looks in
  `/usr/share/dotnet` alone.
- To bump an SDK, take its files' SHA-512 from its channel's `releases.json`, such as
  `https://builds.dotnet.microsoft.com/dotnet/release-metadata/10.0/releases.json`. Check each
  architecture's tarball against it with `sha512sum -c`, then pin the tarball's `sha256sum` and
  the version in the unit. The Mac's [dotnet](../../../macos/roles/dotnet/README.md) pins its own.

## The tools

Go, gopls, Delve, postgres-language-server and docker-language-server are tools of mise's, at the
versions that `[tools]` pins. [mise.guest.lock](../../guest/mise/mise.guest.lock) holds the url
and the SHA-256 of each download for `linux-x64` and `linux-arm64`. Go's comes from the list that
go.dev publishes, and each server's from GitHub's digest of its release asset. A wrong one fails
the run before any unit of ws, and the tree's `locked = true` refuses a tool that the lock lacks.
gopls and Delve are `go:` tools, which `go install` builds with mise's Go through Go's checksum database.
mise checks a sum at the download alone, so it mends no tool changed after its install:
`mise -C /opt/ws/ubuntu/guest install --force TOOL` does.

- mise puts the tools under `/root/.local/share/mise/installs`, root's data directory, which it
  takes by default.
- Links of the file kind give each tool a path that names no version: `/usr/local/go`,
  `/usr/local/bin/gopls`, `/usr/local/bin/dlv`, `/usr/local/bin/postgres-language-server` and
  `/usr/local/bin/docker-language-server`. Each points into its version's directory, never at
  `latest`, which follows the highest version installed. shell's profile puts `/usr/local/go/bin`
  on `PATH`, and gopls runs the `go` it finds there.
- A `/usr/local/go` that is a directory fails its link: remove it by hand, with
  `rm -rf /usr/local/go`.
- To bump a tool, change its version in `[tools]` and its link in `units.toml.tmpl`, then write the
  lock again in a container with git and mise:
  `MISE_ENV=guest mise -C ubuntu/guest lock --platform linux-x64,linux-arm64`, which writes
  `ubuntu/guest/mise/mise.guest.lock`. `go test` fails where a link, the lock and `[tools]`
  disagree. On the server,
  `mise -C /opt/ws/ubuntu/guest prune` drops the old versions.
- mise builds a `go:` tool once, and never again where Go changes. Delve 1.27.2 supports Go 1.25
  to 1.27, so a new minor Go goes with a newer Delve.
- roslyn-language-server, C#'s server, is the server of VS Code's C# extension. It comes from
  nuget.org with `dotnet tool`, at the version that `state/devtools-roslyn` pins in its command
  and its check, and runs on the .NET 10 of this role. It goes in
  `/root/.dotnet/tools/roslyn-language-server`.

## The SQL and Docker servers

Zed's settings and Fresh's config name both servers by path, so Zed downloads neither.

- docker-language-server's telemetry is off, and its experimental `removeOverlappingIssues` drops
  the diagnostics that rcjsuen's server also gives. Check the option on each bump.
- SQL's formatter is postgres-language-server, as the extension's maintainer advises
  (zed-postgres-language-server#19). `format_on_save` stays `off`, Zed's default.
- `file_types` globs make `Dockerfile.dev` a Dockerfile and `compose.override.yaml` a Compose file.
  The Mac's `file_types` must stay equal, as each side detects languages for itself.
- Compose's BuildKit lint needs `docker-buildx-plugin`, which the docker role installs.

A project's `postgres-language-server.jsonc` holds `db` fields, never a `connectionString`
(zed-postgres-language-server#14):

```jsonc
{ "db": { "host": "127.0.0.1", "port": 5432, "username": "app", "database": "app" } }
```

- No secret goes in the file. With no `db.password`, the server reads `PGPASSWORD`, then
  `~/.pgpass` (mode 0600, made by hand), then falls back to `postgres`. `~/.pgpass` compares the
  host literally, so `localhost` does not match `127.0.0.1`. The file is narrower than
  `PGPASSWORD`, which reaches every libpq client.
- Code actions that run statements stay off until `db.allowStatementExecutionsAgainst` names
  schemas.
- A bumped postgres-language-server may need its daemon stopped.

## The npm servers

The role installs four packages into `~/.local/lib/language-servers`, owned by root, from the
`package.json` and `package-lock.json` in [files/npm](files/npm). The units
`file/devtools-npm-lock` and `file/devtools-npm-package` write them there, with
the directories a new home lacks:

- `@ansible/ansible-language-server`, for Ansible.
- `@zed-industries/vscode-langservers-extracted`, whose HTML server Zed installs by default.
- `dockerfile-language-server-nodejs`, rcjsuen's server, beside Docker's own.
- `sql-formatter`, linked as `/usr/local/bin/sql-formatter`, root's, so a project's settings name
  the bare command.

`state/devtools-npm` runs `npm ci --ignore-scripts` as root. It fails where the lock and
`package.json` disagree or a sha512 `integrity` differs, so these downloads are checked, though not
against a SHA-256. The unit keeps `node_modules/.ws-sha256`, `sha256sum`'s lines for both files,
and runs again where its check, `sha256sum -c`, fails. mise installs the Node package, and npm with
it, before any unit. As that pin sets npm's version, `--no-update-notifier` keeps npm from asking
the registry for a newer one and printing its notice.

The settings name the three servers by path, with `--stdio`, so Zed skips its npm lookup of their
latest versions. They also set `node.path`, so Zed never downloads a Node. HTML formats through its
server, so Zed installs no Prettier.

To bump a package:

1. Edit its version in `package.json`.
2. In `ubuntu/roles/devtools/files/npm`, run `npm install --package-lock-only
   --ignore-scripts --no-audit --no-fund`.
3. Commit both files, after checking each `integrity` against
   `npm view PACKAGE@VERSION dist.integrity`.

`go test` checks that the lock pins each package at its version. ansible-language-server 26.6.0 is
npm's latest. It lacks the didSave fix (vscode-ansible#2765), so reopen a file whose lint results
vanish after an edit.

## gh

gh comes from GitHub CLI's apt repository, as the gh of Ubuntu's archive is one that GitHub's API
has left behind. [files/52unattended-upgrades-github-cli](files/52unattended-upgrades-github-cli)
goes to `/etc/apt/apt.conf.d/` and allows the repository's origin, so unattended-upgrades
installs each release of gh within a day.

gh holds no token. It reaches GitHub by the host's
[git proxy](../gitproxy/README.md#the-git-proxy) alone, which adds the host's token to each call:

- `state/devtools-gh-socket` runs `gh config set http_unix_socket /var/lib/ws/handles/git-proxy-gh.sock`
  as root, where `gh config get` says otherwise. The socket is the guest's device `git-proxy-gh`
  ([The links to the git proxy](../incus/handles.md#the-links-to-the-git-proxy)).
- `file/devtools-gh-hosts` writes root's `~/.config/gh/hosts.yml` whole, `0600`, as gh's login
  of `zadykiand` by the placeholder `ws-git-proxy`. gh then counts as logged in, as `gh auth status`
  shows. The file writes over a token of old. gh sends the placeholder, and the git proxy drops it.
- `file/devtools-gh-token` removes the `/etc/ws/gh-token` that mise wrote before, under ws's
  header. A file there by hand stops the run, which keeps it.

The token is the machine account's classic one, the host's secret input `WS_GITHUB_TOKEN`, with
the scopes `repo`, `workflow` and `read:org`, and no expiry. A fine-grained token cannot reach a
repository of another personal account where the account is a collaborator, as `@zadykiand` is on
ws's. The host seals it as `credential/ws-github-token`
([The credentials](../secrets/README.md#the-credentials)). While a guest runs, it reaches each
repository of the owner's, bound by its scopes and GitHub's rulesets alone. That holds its code,
pull requests, tags and settings. It has no `gist` scope, so a guest makes no gist by it.

mise reads gh's `hosts.yml` for a token by default. `mise.guest.toml` sets
`github.gh_cli_tokens = false` under `[settings]`, so that mise sends no placeholder. It then calls
GitHub with no token. A run of locked versions downloads by the lock's URLs. `mise lock`,
`mise up` and an install that checks GitHub's attestations use the 60 calls an hour of the
public address that the host and its guests share. Past them, a call fails until the hour turns.

gh-stack's check for its update sends `hosts.yml`'s token to `api.github.com` by a client of its
own, which takes no socket. GitHub refuses the placeholder with 401. Its other calls take gh's socket.

gh 2.91.0 and later send telemetry unless told not to. `state/devtools-gh-telemetry`, before the
socket, reads `gh config get telemetry` as the user, and runs `gh config set telemetry disabled`
where it says otherwise. Both run with `GH_TELEMETRY=0`, so that they send none themselves, and so
does the socket's unit.

## The signing key

The role does not register the key that signs the machine's commits
([Signing](../git/README.md#signing)). Its token would need the scope `write:ssh_signing_key` to
add one. Each guest's key is the host's, and its `.pub` is the host's
`/var/lib/ws/keys/guests/NAME/sign.pub`. Add it by hand in `@zadykiand`'s settings on GitHub, as a
signing key, and not in the maintainer's
([A guest's signing key](../../runbook.md#a-guests-signing-key)). Until the key is there, GitHub
shows the machine's commits as unverified, and the ruleset on `main` refuses them. Where the key
stands in `@zadykian`'s settings as a signing key, take it off there. GitHub would show a commit
that ws signs under the maintainer's email as verified.
