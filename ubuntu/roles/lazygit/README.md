# lazygit

The `lazygit` role sets up lazygit on a guest, with delta for its diffs, each mise's pinned release
of upstream's. A wrapper names the repository and its branch in the terminal's title, and a config
gives it the theme of Zed and Fresh.

## Use

Run `lazygit` in a repository. Settings of your own go in `~/.lazygit.yml`, which lazygit loads
over ws's config in each repository under the home.

### The title

The title reads `NAME: BRANCH`, such as `ws: main`, and follows lazygit to another branch or
repository. A linked worktree shows its main tree's name, and a detached HEAD its short hash. A
pane of Rex's app shows it, and so does Zed's terminal toolbar, but not Zed's tab
([the trial](../../../macos/checks/README.md#the-trial-in-rexs-pane)).

### The config

- `e` and lazygit's other edits open Fresh in lazygit's terminal, at the line where lazygit names
  one.
- A copy, and a link that lazygit would open in a browser, go to the Mac's clipboard by OSC 52,
  as a guest has no browser. lazygit shows no note of a copied link. On the Mac, the config's
  [template](../../../internal/lazygit/README.md) opens a link in the browser.

### The theme

The theme is JetBrains Dark, as Zed and [Fresh](../fresh/README.md#the-theme) take it: each colour
in [`config.yml.tmpl`](../../../internal/lazygit/config.yml.tmpl) names the Zed key it comes
from. A change of theme goes to all three ([editors](../../../.claude/rules/editors.md)).

### A new version

`make pins` bumps both tools, with each side's lock, and the SHA-256 of lazygit's schema, whose
`lazygit-schema` in `.tools/gate-pins.txt` takes lazygit's version. Then do steps 3 and 4. By hand:

1. Change the version in [`tools.toml`](../../../internal/lazygit/tools.toml), which this role and
   the Mac's link as their `mise.toml`. The wrapper and delta's link read it by `tool`. In a copy
   of the tree, lock each side that loads it:
   `MISE_ENV=guest MISE_LOCKED=0 mise -C ubuntu/guest lock --platform linux-x64,linux-arm64`, the
   same with `MISE_ENV=host` and `ubuntu/host`, and
   `MISE_ENV=macos MISE_LOCKED=0 mise -C macos lock --platform macos-arm64`.
2. For lazygit, give `lazygit-schema` in `.tools/gate-pins.txt` the SHA-256 of the new tag's
   `schema/config.json`.
3. Rename each key that the release notes rename: lazygit writes a migrated file back at its
   start, and the next run plans a change.
4. Run `make gotest`, which names each key or value of the config that the new schema refuses.

## Limits

- A run replaces ws's config, `~/.config/lazygit/config.yml`, and keeps the old one beside it.
- The host installs both tools too, as every env loads the role's `mise.toml`. It runs none of the
  role's units, so it gets no wrapper, link or config.
- A commit always runs the hooks of `.githooks`: `w` is unbound, and no summary prefix skips them.
- lazygit shows no tip and no note at its start. So a version's breaking changes are in its release
  notes alone.
- `lazygit` and `delta` on the `PATH` are ws's, in `/usr/local/bin`. Ubuntu's packages of either,
  which an older guest keeps, sit behind them
  ([the runbook](../../runbook.md#lazygits-packages)).
- The title may leave stray characters where it lands inside a frame that lazygit draws, until
  those cells change. Where a terminal keeps no stack of titles, the shell's next prompt sets its
  own.
- A font without Nerd Fonts v3's icons shows a box for each.

## See also

- [Fresh](../fresh/README.md), the editor that lazygit opens, and the [git](../git/README.md) role.
- [lazygit on the Mac](../../../macos/roles/lazygit/README.md): the same config and versions on the
  Mac.
- [lazygit's files](../../../internal/lazygit/README.md): the pins, the config and the wrapper,
  which the role links.
