# devtools

The `devtools` role installs a guest's developer tools: Node, the .NET SDKs, gh, glow, Go with
gopls and Delve, and Rust by rustup. It adds the libraries that headless Chromium needs, and the
language servers that Zed and Fresh run. Each download is checked against a pinned sum, and gh
reaches GitHub through the host's git proxy, so no guest holds a token.

## Use

### The .NET SDKs

The SDKs, their sums and roslyn-language-server's version are those of `files/dotnet/sdks.toml`,
a link to the one file that the Mac's [dotnet](../../../macos/roles/dotnet/README.md) reads too.
A bump changes it there ([dotnet](../../../internal/dotnet/README.md#a-bump)).

### The tools

Go, Node, gopls and the github servers are the Mac's too, pinned once in
[`tools.toml`](../../../internal/devtools/tools.toml), which this role and the Mac's link as their
`mise.toml`. Delve is the guest's own, in `mise.guest.toml`. `make pins` bumps each, and writes
the locks again ([The pins](../../../.tools/README.md#the-pins)). To bump one by hand:

1. Change its version in its file. Its link in `units.toml.tmpl` reads the version by `tool`.
2. In a copy of the tree, with git and mise, lock each side that loads the file:
   `MISE_ENV=guest MISE_LOCKED=0 mise -C ubuntu/guest lock --platform linux-x64,linux-arm64`,
   and for `tools.toml` the same with `MISE_ENV=host` and `ubuntu/host`, and
   `MISE_ENV=macos MISE_LOCKED=0 mise -C macos lock --platform macos-arm64`.
3. Run `go test ./ubuntu/... ./macos/...`, which fails where a lock and its file disagree.
4. After the run, drop the old versions: on the host by `mise -C /opt/ws/ubuntu/host prune`, and
   in each guest by `mise -C /opt/ws/ubuntu/guest prune`.

A new minor Go may need a newer Delve, as Delve supports a range of Go's versions.

### The npm servers

`files/npm/` links `package.json` and its lock from
[langservers](../../../internal/langservers/README.md#a-bump), which says how to bump a server.
`npm ci` runs under mise's Node, which `/usr/local/bin` links as `node`, `npm` and `npx`: each
server starts by `env node`.

### A project's SQL server

1. Give postgres-language-server the database in the project's `postgres-language-server.jsonc`,
   by `db` fields, never a `connectionString` (zed-postgres-language-server#14):

   ```jsonc
   { "db": { "host": "127.0.0.1", "port": 5432, "username": "app", "database": "app" } }
   ```

2. Keep the password out of the file. Put it in `~/.pgpass`, mode 0600, which reaches the server
   alone, rather than `PGPASSWORD`, which every libpq client reads.
3. To let code actions run statements, name the schemas in `db.allowStatementExecutionsAgainst`.

### The signing key

The role does not register the key that signs a guest's commits
([Signing](../git/README.md#signing)).

1. Read the guest's key on the host, at `/var/lib/ws/keys/guests/NAME/sign.pub`.
2. Add it in `@zadykian`'s settings on GitHub as a signing key
   ([A guest's signing key](../../runbook.md#a-guests-signing-key)).

Until then GitHub shows the guest's commits as unverified, and the ruleset on `main` refuses
them.

## Limits

### gh

- gh holds no token. The host's [git proxy](../gitproxy/README.md#the-git-proxy) adds an
  installation token of the GitHub App `ws-author` to each call
  ([The App's token](../gitproxy/README.md#the-apps-token)). The reviewer guest's calls carry the
  reviewer App's ([The reviewer's token](../gitproxy/README.md#the-reviewers-token)), and its gh
  names that App's bot, `ws-review[bot]`, as its user.
- A guest reaches the repositories that the App's installation names, bound by the App's
  permissions and GitHub's rulesets alone. The secrets' repository is none of them, and no guest
  makes a gist.
- A file of gh's token at `/etc/ws/gh-token` that a person wrote stops the run, which keeps it.
- mise calls GitHub with no token, within the hourly calls that GitHub allows the address that the
  host and its guests share. `mise lock`, `mise up` and an install that checks attestations fail
  past them until the hour turns.
- gh-stack's check for its update takes no socket, so GitHub refuses it with 401.
- gh's telemetry is off.

### Sources and tools

- mise checks a tool's sum at the download alone. To mend a tool changed after its install, run
  `mise -C /opt/ws/ubuntu/guest install --force TOOL`.
- A `/usr/local/go` that is a directory fails its link: remove it by `rm -rf /usr/local/go`.
- mise never removes a source or a package. A source that a vendor's own instructions added, such
  as gh's, conflicts with mise's: remove it by hand.
- roslyn-language-server is pinned by its version alone, as nuget.org refuses a second upload of a
  version.

### The language servers

- Zed and Fresh name each server by its path, so Zed downloads none, nor Node, nor Prettier.
- docker-language-server's experimental `removeOverlappingIssues` drops the diagnostics that
  rcjsuen's server also gives. Check the option on each bump.
- The Mac's `file_types` must stay equal to ws's, as each side detects languages for itself.
- ansible-language-server lacks the didSave fix (vscode-ansible#2765): reopen a file whose lint
  results vanish after an edit.
- A bumped postgres-language-server may need its daemon stopped.

## See also

- [git](../git/README.md): git's config, its signing and the co-author trailer.
- [zed](../zed/README.md) and [fresh](../fresh/README.md): the editors that run the servers.
- [The frame](../frame/README.md): how a role's mise files and units run.
