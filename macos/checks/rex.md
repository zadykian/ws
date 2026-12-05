# The trials of Rex's app

These are the three trials of Rex's app, issue 2004, trials 18 to 20 of
[the Mac's](README.md). That page says how a trial runs. No script reads them: each is by hand,
in the app and on a guest.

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
