# zed

The `zed` role sets up Zed's server on ws, for the Zed that runs on the Mac and opens ws over ssh
([Zed on the Mac](../../../macos/roles/zed/README.md)). The Mac keeps the UI and unsaved changes.
ws keeps the files, git, language servers, debug adapters, terminals and tasks, all as root. The
role writes the settings that Zed's server reads, which name each language server by path, and the
open-file limit that the server needs.

## Use

Log in by `ssh NAME` in a terminal first: Zed drops a login after 17 s, the card's PIN and touch
included. It rides that connection. With none live, it opens one that no other session shares.

Open each project from Remote Projects, at its root. A project that the agent panel opens starts no
extension's server, gopls aside (zed#59871).

ws's settings stand above the Mac's `settings.json`, which Zed forwards, and below a project's
`.zed/settings.json`. A path in them makes Zed skip its download and add no arguments. A program
that the Mac's `settings.json` sets would run on ws too (zed#65548), and fail there where ws lacks
it.

`WS_ZED_NOFILE` of the guest's own [values file](../frame/README.md#the-values-file) on the host sets
the open-file limit, 65536 by default.

### Trust each project

Zed starts no language server for a worktree until you trust it, whatever a `binary.path` says, and
applies none of its `.zed/settings.json`. Trust it when Zed asks, once for each worktree.

- No per-host setting marks ws as trusted (zed#66313). The answer is stored for the ssh user, the
  host and the path, and trusting a folder covers its subfolders.
- `session.trust_all_worktrees` skips the check for every project, local ones too. ws sets none.
- Where a server never starts, check trust first: ws's newest `~/.local/share/zed/logs/server-*.log`
  says `Waiting for worktree ... to be trusted`.

### A project's settings

A project commits `.zed/settings.json` at its root. Its arrays replace the lower layers', and its
objects merge key by key.

#### A SQL Server project

Zed's SQL language serves PostgreSQL. A T-SQL project turns that server off and formats with
sql-formatter, which `devtools` links onto PATH:

```jsonc
{
  "languages": {
    "SQL": {
      "language_servers": ["!postgres-language-server", "..."],
      "formatter": { "external": { "command": "sql-formatter", "arguments": ["--language", "tsql"] } }
    }
  }
}
```

- sql-formatter reads `.sql-formatter.json` from the worktree's root upward, never from a
  subdirectory. A dialect for one directory needs a nested `.zed/settings.json`.
- SQL Server gets highlighting and sql-formatter alone. No registry extension runs a T-SQL server
  (`zed-extensions/sql#2`). sqls's driver change (sqls#218) is in no release, and its formatter
  breaks T-SQL (sqls#93).
- Highlighting breaks on `[bracketed]` names (`DerekStride/tree-sitter-sql#320`), `$$` bodies
  (`DerekStride/tree-sitter-sql#236`) and `TIMESTAMPTZ(3)` (zed#64060).

#### An Ansible project

The project's own virtualenv holds `ansible-core` and `ansible-lint`, as ws installs neither. Adapt
`site.yml` to the project's playbooks, add a glob for each other directory of Ansible files, such
as `host_vars`, and set its own collections and venv:

```jsonc
// Zed's settings for an Ansible project, which Zed on the Mac and its server on ws both read.
{
  "file_types": {
    // Zed matches a glob against the path from the worktree's own name, so each path glob starts with **/.
    "Ansible": [
      "site.yml",
      "**/group_vars/*.yml",
      "**/roles/*/defaults/*.yml",
      "**/roles/*/handlers/*.yml",
      "**/roles/*/meta/*.yml",
      "**/roles/*/tasks/*.yml",
      "**/roles/*/vars/*.yml"
    ],
    // Zed's YAML language has no suffix for these two files.
    "YAML": [".ansible-lint", ".yamllint"]
  },
  "lsp": {
    // The Ansible extension's key is "ansible", not the "ansible-language-server" of Zed's docs.
    "ansible": {
      // The project's collections, at its requirements' pins. ALS runs ansible from the
      // workspace folder, against which ansible resolves this relative path.
      "binary": { "env": { "ANSIBLE_COLLECTIONS_PATH": "collections" } },
      "settings": {
        // The project's venv, with ansible-core and ansible-lint. ALS puts its bin first on PATH,
        // so "ansible" and "ansible-lint" resolve there.
        "python": { "interpreterPath": "${workspaceFolder}/.venv/bin/python" }
      }
    }
  },
  // A manual format of a YAML file runs Prettier, which breaks {{ }} (zed#46632).
  "languages": { "YAML": { "prettier": { "allowed": false } } }
}
```

- No `*.j2`, as ALS would lint the templates. The `jinja2` extension beside `ansible` would define
  "Jinja2" twice.
- Without the collections path, ansible-lint passes but loads no collection's plugin, and nothing
  shows.
- Zed replaces `${workspaceFolder}` in `python.interpreterPath` alone.
- Where the Mac's `settings.json` sets `file_types.YAML`, this file's array wins.

To check it, copy the block to `settings.json`, and check that it parses once its full-line
comments are off, with no duplicate key:

```sh
grep -v '^ *//' settings.json | jq -e . >/dev/null
grep -v '^ *//' settings.json | python3 -I -c 'import json,sys; json.load(sys.stdin, object_pairs_hook=lambda p: len({k for k, _ in p}) < len(p) and sys.exit("duplicate key") or dict(p))'
```

In Zed, `site.yml` and `roles/NAME/tasks/main.yml` then say Ansible in the status bar, and
`.ansible-lint` says YAML. `dev: open language server logs` lists `ansible`.

## Limits

- ws's `~/.config/zed/settings.json` is root's. A run replaces a change made to it by hand, and
  keeps the old file beside the new one, as `PATH.PID.TIME~`.
- The project panel may not refresh when files change on ws (zed#29242).
- There is no `zed FILE` from ws's terminal (zed#56057), and files outside the project cannot be
  opened (zed#39695).
- Files added outside the editor may need a restart of the language server (csharp#104).
- gopls stays dead after a workspace load error, such as inconsistent vendoring (zed#54704).
- Delve's "Rerun session" fails with a broken pipe (zed#62389).
- ALS drops its lint results after an edit (zed#55730): reopen the file. A restored buffer may open
  as YAML (zed#59487). yaml-language-server indents by 3 (zed#54043).
- Make's recipe lines get run buttons that fail (zed#12688, `caius/zed-make#30`).
- ALS end to end in Zed, and `session.trust_all_worktrees` from the Mac, are untested.

### The Go and C# servers

- Roslyn runs with `--telemetryLevel off`, as its default is `all` from 5.13.0-1.26514.10
  (roslyn#86066).
- Roslyn's solution is `dotnet.defaultSolution` of the root's `.vscode/settings.json` (csharp#100),
  or the one `.sln` or `.slnx` at the root. Else it loads every `.csproj` below, 500 at most,
  `test` and `tests` dropped first. A `.sln` beside a `.slnx` counts as two.
- `.sln` opens as plain text. Zed has no C# debugger (csharp#12), no Razor (csharp#41) and no C#
  test runnables.
- msbuild-lsp's v0.7.0 fails on SDKs from 10.0.400, and the fix (msbuild-project-tools-server#145)
  is unreleased. When a release has it, pin its `language-server.zip` by SHA-256, name it in
  `lsp.msbuild-project-tools.binary`, and add `msbuild-lsp` to the Mac's extensions.
- Go's debug port goes to the Mac over ssh. Root's debugger attaches to any process, past Yama's
  `ptrace_scope`.

### Zed's downloads, outside the SHA-256 rule

- Zed's server, about 39 MB, which ws's curl fetches from Zed's release server for each Mac
  version, with no checksum from Zed. A pin would need the Mac's Zed pinned too, with its
  auto-update off, so `upload_binary_over_ssh` stays off.
- The extensions, and the servers they download. So is `delve-shim-dap`, whose latest release Zed
  fetches from GitHub, the pinned Delve aside.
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
exit (zed#62995). A running server keeps its old limit until it restarts, which closing the project
or quitting Zed does. `ssh SERVER 'ulimit -Sn'` prints the limit.

### Terminals

A Zed terminal on ws is Zed's own, with the project's environment, and its shell ends with the
connection. Work that must outlive a reconnect runs in a pane of [Rex's](../rex/README.md) app.
Keep `terminal.detect_venv` `off`, as the Mac's settings do.

### When the connection drops

Zed gives up about 50 s after ws's last message, and ssh ends a connection after 180 s of silence,
by `ServerAliveInterval 30` and `ServerAliveCountMax 5`. A reconnect makes 3 attempts, each up to
30 s. Terminal output is no traffic to the heartbeat.

- `ssh -O exit NAME` ends Zed's session too, where Zed rides the connection that it ends.
- After a path drops, a reconnect may ride the dead connection, as it still answers on the Mac. Run
  `ssh -O exit NAME` and `ssh -O exit host.NAME`, log in by `ssh NAME`, then Reconnect.
- An automatic reconnect keeps the language servers, buffers and unsaved edits. Tasks, debug
  sessions, agent threads and terminals are lost (zed#20589, zed#65338).
- A manual Reconnect, a quit or an update of Zed, about twice a week, starts a new daemon. Unsaved
  edits stay on the Mac. Tabs are often lost (zed#51697), the project panel collapses (zed#56049),
  and a multi-root project may return with one folder (zed#41708).
- A move between networks costs a pause, not a reconnect, at the tailnet's address. A session
  opened over a host's public address, with the tailnet down, drops when the Mac changes networks.
- The daemon exits 10 min after its last proxy detaches, and outlives a dropped ssh. Never set
  logind's `KillUserProcesses`, which would end it.
- The daemon serves one proxy at a time. A stale proxy, suspected from zed#59394 and never
  reproduced, holds it until ws next sends: a manual Reconnect gets through. Without one, the
  proxy of a Mac that crashed, or changed networks on the public path, holds it for 8 to 24 hours.
- A sleep while ws is silent loses nothing up to 24 h 11 min. With unacknowledged data, ws aborts
  after about 8 h 15 min, and the daemon is gone after about 8 h 25 min: then a manual Reconnect.
  Those times are read from the source and
  [the host's timers](../base/README.md#a-sleeping-macs-sessions), and untested.

| Symptom | Remedy |
| --- | --- |
| An extension's server never starts for an open buffer (zed#60923) | `editor: restart language server` |
| All servers gone after a manual Reconnect (zed#60328) | `workspace: reload`, or close and reopen the project |
| An agent's read or grep never ends (zed#65338) | Stop the turn and send it again |
| `ssh SERVER` fails at once for an hour | fail2ban banned the Mac: [lift the ban](../../../macos/README.md#limits) |

`remote_debug::SimulateDisconnect`, `SimulateTimeout` and `SimulateTimeoutExhausted` reproduce
each path but the stale proxy. Keep ssh's settings as they are:

- `ServerAliveInterval 30` and `ServerAliveCountMax 5`: a lower value of either brings forward the
  reconnect that kills terminals.
- No `ConnectTimeout` or Zed `connection_timeout`: each attempt would wait less than 17 s.
- `ControlMaster auto`, by which Zed rides
  [a live connection](../../../macos/roles/ssh/README.md#one-login-to-a-machine).
- No sshd `ClientAlive*`: sshd ends a session after 3 unanswered probes, so a sleeping Mac would lose
  its session within minutes.
- sshd's `MaxSessions` is 32 ([security](../security/README.md#limits)), shared on one connection by
  every terminal, task, adapter, agent and proxy, and by the Mac's other sessions there.

## See also

- [Zed on the Mac](../../../macos/roles/zed/README.md), and [devtools](../devtools/README.md),
  which installs the servers.
