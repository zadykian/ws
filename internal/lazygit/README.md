# lazygit's files

`internal/lazygit` holds the files of lazygit that both sides' roles write: the config, and the
wrapper that names the repository in the terminal's title. Its `tools.toml` pins lazygit and delta
for both sides, as each role's `mise.toml`. The roles are a guest's
[lazygit](../../ubuntu/roles/lazygit/README.md) and the Mac's
[lazygit](../../macos/roles/lazygit/README.md). Each role's `files/` names them by links, so one file serves
both roles and the tests.

The wrapper runs mise's lazygit under the user's home, and reads lazygit's directory by `/proc` on
Linux and by `lsof` on macOS. Its template takes the path's version from lazygit's pin, by `tool`.

## Use

- Change a colour of the theme in `config.yml.tmpl` with the same change in Zed's and Fresh's
  files, as the [editors' rule](../../.claude/rules/editors.md) asks.
- The config is a Go template, whose `.OS` names the side as Go spells it: `linux` or `darwin`.
  Each of lazygit's own placeholders is quoted, as `{{"{{link}}"}}`, so that the template leaves
  it as lazygit reads it.
- A new version of lazygit takes its schema too
  ([A new version](../../ubuntu/roles/lazygit/README.md#a-new-version)).

Run `make gotest` after a change: lazygit loads a key it lacks with no error, so the schema's test
is the config's only check, and a plain `go test` skips it.
