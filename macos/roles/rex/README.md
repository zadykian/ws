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
seward's key take it there ([ssh on the Mac](../ssh/README.md)). A host, `host.NAME`, runs no Rex
server, so add none.

- ssh is the one way in, not Rex's Tailscale listener.
- Terminal.app is the fallback: `ssh NAME` there reaches the same guest, outside Rex's sessions.
- The iPad's app is outside ws.

## Limits

- The app and the font are casks, which take the latest version, outside the SHA-256 rule. The app
  then updates itself.
- `rex hosts`, the command line's list, is one that the app does not read.
- A press of `ctrl+cmd+n` reads the label of its own latest press alone. A session that another
  client made on the guest in that second goes unseen, and the two would share one fork.

## See also

- [The Mac's checks](../../checks/README.md): trials 15 to 18 try the app, a session after sleep, a
  blocked claude's notification and Rex's pane.
- [Rex on a guest](../../../ubuntu/roles/rex/README.md).
