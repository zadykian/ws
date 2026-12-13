# lazygit

The `lazygit` role sets up lazygit on a guest, from Ubuntu's archive, with delta for its diffs. A
wrapper names the repository and its branch in the terminal's title, and a config gives it the
theme of Zed and Fresh.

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
- A copy, and a link that lazygit would open in a browser, go to the Mac's clipboard by OSC 52.
  lazygit shows no note of a copied link.

### The theme

The theme is JetBrains Dark, as Zed and [Fresh](../fresh/README.md#the-theme) take it: each colour
in [`config.yml`](../../../internal/lazygit/config.yml) names the Zed key it comes from. A change
of theme goes to all three ([editors](../../../.claude/rules/editors.md)).

### A new version

1. In `.tools/run`, give `lazygit-schema` the new version, and the SHA-256 of the new tag's
   `schema/config.json`.
2. Run `make gotest`, which names each key or value of the config that the new schema refuses.

## Limits

- A run replaces ws's config, `~/.config/lazygit/config.yml`, and keeps the old one beside it.
- A commit always runs the hooks of `.githooks`: `w` is unbound, and no summary prefix skips them.
- lazygit shows no tip and no note at its start. So a version's breaking changes are in its release
  notes alone, after apt updates it.
- The title may leave stray characters where it lands inside a frame that lazygit draws, until
  those cells change. Where a terminal keeps no stack of titles, the shell's next prompt sets its
  own.
- A font without Nerd Fonts v3's icons shows a box for each.

## See also

- [Fresh](../fresh/README.md), the editor that lazygit opens, and the [git](../git/README.md) role.
- [lazygit's files](../../../internal/lazygit/README.md): the config and the wrapper, which
  `files/` links.
