# zed

The `zed` role sets up Zed's server on ws, for the Zed that runs on the Mac and opens ws over ssh
([Zed on the Mac](../../../macos/roles/zed/README.md)). The Mac keeps the UI and unsaved changes.
ws keeps the files, git, language servers, debug adapters, terminals and tasks, all as root. The
role writes the settings that Zed's server reads, which name each language server by path, and the
open-file limit that the server needs.

## Use

Log in by `ssh NAME` in a terminal first: Zed drops a login after 17 s, the card's PIN and touch
included. It rides that connection. With none live, it opens one that no other session shares.

Open each project from Remote Projects, at its root.

ws's settings stand above the Mac's `settings.json`, which Zed forwards, and below a project's
`.zed/settings.json`. A path in them makes Zed skip its download and add no arguments. A program
that the Mac's `settings.json` sets would run on ws too (zed#65548), and fail there where ws lacks
it.

`WS_ZED_NOFILE` of the guest's own [values file](../frame/README.md#the-values-file) on the host sets
the open-file limit, 65536 by default.

### Trust each project

Zed starts no language server for a worktree until you trust it, whatever a `binary.path` says, and
applies none of its `.zed/settings.json`. Trust it when Zed asks, once for each worktree.

- Zed has no setting that trusts one host. The answer is stored for the ssh user, the host and the
  path, and trusting a folder covers its subfolders.
- `session.trust_all_worktrees` skips the check for every project, local ones too. ws sets none.
- Where a server never starts, check trust first: ws's newest `~/.local/share/zed/logs/server-*.log`
  says `Waiting for worktree ... to be trusted`.

### A T-SQL project

Zed's SQL language serves PostgreSQL, so a T-SQL project names `sql-formatter`, which `devtools`
links onto PATH, in its `.zed/settings.json`: `languages.SQL.formatter.external` takes the command
`sql-formatter` and the arguments `["--language", "tsql"]`.

## Limits

- ws's `~/.config/zed/settings.json` is root's. A run replaces a change made to it by hand, and
  keeps the old file beside the new one, as `PATH.PID.TIME~`.

### The C# server

- Roslyn's solution is `dotnet.defaultSolution` of the root's `.vscode/settings.json` (csharp#100),
  or the one `.sln` or `.slnx` at the root. Else it loads every `.csproj` below, 500 at most,
  `test` and `tests` dropped first. A `.sln` beside a `.slnx` counts as two.
- Zed has no Razor (csharp#41), and `.sln` opens as plain text.
- msbuild-lsp's v0.7.0 fails on SDKs from 10.0.400, and the fix (msbuild-project-tools-server#145)
  is unreleased. When a release has it, pin its `language-server.zip` by SHA-256, name it in
  `lsp.msbuild-project-tools.binary`, and add `msbuild-lsp` to the Mac's extensions.

### Zed's downloads, outside the SHA-256 rule

- Zed's server, about 39 MB, which ws's curl fetches from Zed's release server for each Mac
  version, with no checksum from Zed. A pin would need the Mac's Zed pinned too, with its
  auto-update off, so `upload_binary_over_ssh` stays off.
- The extensions, and the servers they download. Zed fetches `delve-shim-dap`, the pinned Delve
  aside, and the C# extension fetches netcoredbg, its debugger, each at GitHub's latest release.
- Zed's own JSON, CSS and YAML servers, and Prettier, at their latest.
- Zed takes ws's Node by its settings' path, devtools' link, and downloads its own only where it
  finds no Node 22 or newer.

### JSON with comments

ws's settings and the Mac's read every `.json` file as JSONC, so the JSON server takes a comment
in one with no error 521. A trailing comma in such a file warns, where JSON fails it. Prettier's
`jsonc` parser adds trailing commas, so `trailingComma` is `none`, and a formatted `package.json`
stays JSON. A project that installs its own Prettier ignores the option.

### Secrets in ssh's arguments

Zed captures each project's environment by the login shell, so export no secret from `~/.zshrc`,
`~/.zprofile` or `~/.zshenv` ([No secrets](../shell/README.md#no-secrets)). A terminal or task
goes out as `ssh -t SERVER "cd DIR && exec env 'NAME=VALUE' ... PROGRAM"`, SERVER the project's
server. Its values are arguments of the Mac's `ssh`, which `ps` shows there while it lives, and a
failed command may reach `Zed.log`. ws filters nothing.

Nothing that root's zsh reads may print outside an interactive shell, `/etc/ws/zshrc.side`
included, as Zed's proxy speaks over an ssh whose zsh reads `~/.zshenv`. `zsh -lic 'echo ok'` must
print `ok` alone.

### The open-file limit

sshd's logins start at 1024, past which Zed's server busy-loops while its reconnect proxies never
exit, and Zed plans no fix (zed#62995). A running server keeps its old limit until it restarts,
which closing the project or quitting Zed does. `ssh SERVER 'ulimit -Sn'` prints the limit.

### Terminals

A Zed terminal on ws is Zed's own, with the project's environment, and its shell ends with the
connection. Work that must outlive a reconnect runs in a pane of [Rex's](../rex/README.md) app.

### When the connection drops

Zed gives up about 50 s after ws's last message, and ssh after 180 s of silence. A reconnect makes 3
attempts, each up to 30 s. Terminal output is no traffic to the heartbeat.

- `ssh -O exit NAME` ends Zed's session too, where Zed rides the connection that it ends.
- After a path drops, a reconnect may ride the dead connection, as it still answers on the Mac. Run
  `ssh -O exit NAME` and `ssh -O exit host.NAME`, log in by `ssh NAME`, then Reconnect.
- An automatic reconnect keeps the language servers, buffers and unsaved edits. Tasks, debug
  sessions, agent threads and terminals are lost (zed#20589, zed#65338).
- A manual Reconnect, a quit or an update of Zed starts a new daemon. Unsaved edits stay on the
  Mac. Tabs are often lost (zed#51697), the project panel collapses (zed#56049), and a multi-root
  project may return with one folder (zed#41708).
- A move between networks costs a pause, not a reconnect, at the tailnet's address. A session
  opened over a host's public address, with the tailnet down, drops when the Mac changes networks.
- The daemon exits 10 min after its last proxy detaches, and outlives a dropped ssh. Never set
  logind's `KillUserProcesses`, which would end it.
- The daemon serves one proxy at a time. A stale proxy, suspected from zed#59394 and never
  reproduced, holds it until ws next sends: a manual Reconnect gets through. Without one, the
  proxy of a Mac that crashed, or changed networks on the public path, holds it for 8 to 24 hours.
- While ws is silent, a Mac's sleep loses nothing within
  [the host's timers](../base/README.md#a-sleeping-macs-sessions). Where output waited, Zed may
  reconnect after the wake, which ends its terminals, tasks and agent threads. Past the timers the
  daemon is gone: then a manual Reconnect. All this is untested.

| Symptom | Remedy |
| --- | --- |
| An extension's server never starts for an open buffer (zed#60923) | `editor: restart language server` |
| All servers gone after a manual Reconnect, for which Zed plans no fix (zed#60328) | `workspace: reload`, or close and reopen the project |
| An agent's read or grep never ends (zed#65338) | Stop the turn and send it again |
| `ssh SERVER` fails at once for an hour | fail2ban banned the Mac: [lift the ban](../../../macos/README.md#limits) |

Keep these settings out of ssh's configs and Zed's settings:

- No `ConnectTimeout` or Zed `connection_timeout`: each attempt would wait less than 17 s.
- No sshd `ClientAlive*`: sshd ends a session after 3 unanswered probes, so a sleeping Mac would lose
  its session within minutes.

## See also

- [Zed on the Mac](../../../macos/roles/zed/README.md), and [devtools](../devtools/README.md),
  which installs the servers.
