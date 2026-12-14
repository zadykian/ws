# lazygit on the Mac

The `lazygit` role puts lazygit on the Mac with a guest's config, title and pager, so that a local
clone shows its history as a guest's does. It installs the guest's versions of lazygit and delta by
mise, copies delta to `/usr/local/bin/delta`, and puts ws's wrapper at `/usr/local/bin/lazygit`. It
writes the config of [`internal/lazygit`](../../../internal/lazygit/README.md) to lazygit's path on
macOS, `~/Library/Application Support/lazygit/config.yml`.

## Use

- Run `lazygit` in a repository. The title, the theme and the edits in Fresh work as on a guest
  ([lazygit](../../../ubuntu/roles/lazygit/README.md)).
- To bump lazygit or delta, follow
  [A new version](../../../ubuntu/roles/lazygit/README.md#a-new-version): the version in
  [`mise.macos.toml`](mise.macos.toml) goes with the guest's, and the lock for `macos-arm64`
  follows.

## Limits

### The copy and the wrapper

mise installs both tools under the user's home, which no shell's `PATH` holds. lazygit's pager
runs `delta` by its name, so the unit copies mise's delta to a file of root's, 0755. The check
reads as the user, and the copy alone asks for sudo. Without a delta of mise's, this unit alone
fails.

The wrapper runs mise's lazygit by its path. It refuses a lazygit of another user's, so `sudo
lazygit` fails: root runs no file of the user's ([The Mac's frame](../frame/README.md#roots-paths)).

### The config

- The config is a guest's but for one key: a link that lazygit would open, such as a new pull
  request's, opens in the Mac's browser.
- A copy goes to the clipboard by OSC 52, as on a guest, so it needs a terminal that passes OSC 52
  on, as Rex's app does.
- lazygit reads `$XDG_CONFIG_HOME/lazygit/` first where that variable is set, and then skips ws's
  file.
- A run replaces a change made by hand, and keeps the old file beside the new one, as on a guest.

### The keys

macOS takes none of lazygit's default keys: on macOS, lazygit moves by word with alt+left and
alt+right, not the ctrl keys that switch Spaces. An Alt key, such as alt+up to move a commit,
reaches lazygit where the terminal sends Option as Alt, as the runbook sets for Rex
([Rex](../../runbook.md#rex)). Terminal.app takes it by its profile's "Use Option as Meta key".

The title, the edits in Fresh, a copy and a link on a real Mac are part of the trial in Rex's
pane ([The trial in Rex's pane](../../checks/README.md#the-trial-in-rexs-pane)).
