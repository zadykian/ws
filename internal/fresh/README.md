# Fresh's config

`internal/fresh` holds the files of the Fresh editor that a guest's
[fresh](../../ubuntu/roles/fresh/README.md) role writes: the config, its theme, and the list of
Fresh's actions that the tests check each binding against. The role's `files/` names each by a
link, so one file serves the role and the tests.

The config is a template, `config.json.tmpl`, which fills the commands of its language servers
alone. `Servers` names them, and each side gives its own paths: Ubuntu's values by `LSP`, from
[devtools](../../ubuntu/roles/devtools/paths.go).

## Use

- Change the keys, the theme or a server's arguments in `config.json.tmpl`, and the same choice in
  Zed's files, as the [editors' rule](../../.claude/rules/editors.md) asks.
- The theme keeps to Fresh's format ([The theme](../../ubuntu/roles/fresh/README.md#the-theme)).
- `actions.txt` follows the pinned version
  ([A new version](../../ubuntu/roles/fresh/README.md#a-new-version)).

Run `go test ./internal/fresh/` after a change: Fresh loads a config that breaks a rule with its
defaults and no error, so the tests are its only check.
