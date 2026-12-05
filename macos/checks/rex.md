# The trials of Rex

These are the trials of Rex, 18 to 21 of [the Mac's](README.md): those of its app, issue 2004,
then the one in its pane, issue 2003. That page says how a trial runs. No script reads them: each
is by hand, in the app and on a guest.

## The trials of the app

They need the [runbook's steps for Rex](../runbook.md#rex) done, and a guest, NAME below, whose
Rex server runs as root, and to which `ssh NAME` logs in through the tunnel. A trial that fails
ends in [the role's page](../roles/rex/README.md), the runbook or [ssh's](../roles/ssh/README.md).

**18. The app reaches a guest by ws's Host block and seward's key.**

- Where: the Mac. Run `ssh -G NAME` and read its `hostname`, `identityagent` and `identityfile`
  lines. In Rex, open a tab on `ssh://NAME`, and run `hostname` and `rex ls` there.
- It checks: the lines name the tunnel's end, `~/.ssh/seward.sock` and `~/.ssh/ws-auth.pub`, as
  ws's Host block says. The tab is a shell on the guest, as root, and `rex ls` lists its session.
- Passes: the tab opens with no password asked, `hostname` prints the guest's, and its session is
  listed.
- Record: Rex's message, and the last lines of `ssh -v NAME true`, where the tab fails.
- A failure changes: the runbook's host step, or [ssh](../roles/ssh/README.md)'s Host block.

**19. A session is there again after the Mac sleeps.**

- Where: the Mac and NAME. In a tab on NAME, run `while :; do date; sleep 5; done`, and note the
  session's ID by `rex ls` in a second tab. Put the Mac to sleep from the Apple menu for ten
  minutes, then wake it and log in.
- It checks: the first tab shows the same session, with the loop's lines going on. `rex ls` lists
  the same ID. Each date is at most 6 s past the one above: the loop ran on while the Mac slept.
- Passes: the session and its ID are the same, and the tab shows it again with no step by hand.
- Record: how long the tab took to come back, and any click it needed.
- A failure changes: the runbook, or the role's page, where Rex needs a setting to reconnect.

**20. A blocked claude notifies.**

- Where: the Mac and NAME, after the runbook's claude login. In a tab on NAME, start `claude` in a
  scratch directory, and ask for a step that waits on a permission prompt. Switch to another app
  before the prompt shows.
- It checks: Rex marks the tab as blocked, and macOS shows Rex's notification of it. A click on
  the notification opens the tab.
- Passes: the notification comes within a few seconds of the prompt, and opens the tab.
- Record: whether the tab's mark showed without a notification, and System Settings › Notifications
  › Rex.
- A failure changes: the runbook's notification step, or claude's role on the guest.

## The trial in Rex's pane

Fresh and lazygit write to Rex's pane with nothing of ws's between, where an older ws's guest ran
them under a multiplexer. This trial runs after the others. It needs a guest, NAME below, that
Rex's app reaches, and a clone on it with two branches.

**21. Fresh's keys, lazygit's title and a copy reach the Mac through Rex's pane.**

- Where: the Mac, in a tab of Rex's app on NAME, in the clone. Run `fresh FILE`, type a word, then
  press ctrl+z and ctrl+shift+z. Press a Cmd key that no menu of the app lists, as cmd+j. Quit
  Fresh and run `lazygit`. Check out the other branch in lazygit, copy a commit's hash from its
  commits panel, and quit it. Run `pbpaste` in Terminal.app.
- It checks: ctrl+shift+z redoes what ctrl+z undid, so Fresh gets the key with its Shift. The Cmd
  key leaves Fresh's buffer and status bar as they were, so no Cmd key reaches Fresh. The
  pane's title reads `REPOSITORY: BRANCH` while lazygit runs, follows the checkout within a second,
  and is the shell's again after lazygit quits. `pbpaste` prints the hash.
- Passes: each of the four holds with no setting changed by hand.
- Record: the app's version, `rex version` on NAME, and for a key that fails, what `od -c` in the
  pane prints for it.
- A failure changes: [Fresh's page](../../ubuntu/roles/fresh/README.md#the-keys) and its map, where
  Rex passes no kitty's keys or passes a Cmd key.
  [lazygit](../../ubuntu/roles/lazygit/README.md#the-title)'s wrapper, where the pane shows no
  OSC 2, or its config, where the app drops OSC 52. The runbook, where the app holds either behind
  a setting.
