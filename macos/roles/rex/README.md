# Rex on the Mac

The `rex` role installs [Rex](https://www.superlogical.com/rex)'s app, the Mac's terminal, which
shows a guest's sessions. It also installs the font that Zed's settings name, and ws's Lua module
for the app's keys. The app keeps its hosts and its other settings to itself:
[the runbook](../../runbook.md#rex) sets them by hand.

## Use

### The keys

ws's module, `/etc/ws/rex.lua`, loads from a line at the top of `~/.config/rex/init.lua`, which
stays your file: a bind of yours below the line wins. Quit and open the app after a run that changed
the module, as the app reads its config at its start.

- **`ctrl+cmd+n`, "New forked Claude session":** it makes a session on the guest of the pane that
  pressed it, whose shell runs claude in a fork. A pane that is a Mac session is refused, as a
  guest's Rex is root's alone.
- **No `ctrl+cmd+r`:** the re-entry needs a guest's `rex`, which the Mac lacks. In a guest's pane,
  run `rex do ws_reenter_forks`.

### The hosts

Add each guest in the app as `ssh://GUEST.NAME`, and the guest `main` as `ssh://NAME`, NAME the
server's name. The app goes through the Mac's own ssh, so ws's Host block for the guest and
the YubiKey's key take it there ([ssh on the Mac](../ssh/README.md)). A host, `host.NAME`, runs no Rex
server, so add none.

- The app rides [a live connection](../ssh/README.md#one-login-to-a-machine) of the Mac's ssh, so
  `ssh -O exit NAME` ends its link too. This is untried with the app.
- ssh is the one way in, not Rex's Tailscale listener.
- Terminal.app is the fallback: `ssh NAME` there reaches the same guest, outside Rex's sessions.

### The iPad's app

Rex's iPad app logs in as root by its own key, from the iPad's Secure Enclave. Root on a host
and on each guest takes it from `WS_KEYS`, as `rex-ipad`
([SSH](../../../ubuntu/roles/security/README.md#ssh)). The app
reaches the host at its tailnet address, and each guest at `ssh://root@ADDRESS`, its address in the
host's slot ([The routes](../../../ubuntu/roles/tailscale/README.md#the-routes)).
[The runbook](../../runbook.md#the-ipad) gives the steps.

- The tailnet is its one way to a guest. A host's public address is its backup way to that host, as
  the Mac's, for a day when the tailnet is down. Both logins go untried until the runbook's proof on
  the cloud VM.
- Not Rex's own Tailscale device: its node and its key would sit in a guest, which a fork copies.
- Not Rex's port 7297, which takes no login.
- A forked session is `rex do ws_forked_claude` in a guest's shell, as `ctrl+cmd+n` is the Mac's.
  It names no pane, so claude starts in root's home, not in the pane's directory.

## Limits

- The app and the font are casks, which take the latest version, outside the SHA-256 rule. The app
  then updates itself.
- `rex hosts`, the command line's list, is one that the app does not read.
- On GitHub's macOS runners, the font server at times registers none of the font cask's files
  in `~/Library/Fonts`: Ghostty and AppKit list no such family. A wait of 30 s does not cure it,
  and a touch of the directory does, though the cause is unproved. On a real Mac the font would
  wait for the directory's next change or a login. A CI check of the font touches the directory
  first.
- A press of `ctrl+cmd+n` reads the label of its own latest press alone. A session that another
  client made on the guest in that second goes unseen, and the two would share one fork.
- ws sets and checks nothing on the iPad. The app's Cmd and Alt keys, and its session on a host,
  which runs no Rex server, go untried.

## See also

- [Rex on a guest](../../../ubuntu/roles/rex/README.md).
