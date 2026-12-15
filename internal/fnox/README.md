# fnox's pin

`internal/fnox` holds `tools.toml`, the one pin of fnox, which Ubuntu's
[secrets](../../ubuntu/roles/secrets/README.md) and the Mac's
[secrets](../../macos/roles/secrets/README.md) link as their `mise.toml`. Both sides read one
secrets' repository, so they run one fnox.

## Use

`make pins` bumps it with each side's lock ([The pins](../../.tools/README.md#the-pins)). By hand,
change the version in `tools.toml`, and lock each side again in a copy of the tree, as
[A new version](../../ubuntu/roles/lazygit/README.md#a-new-version) of lazygit does.

## Limits

- Every env loads a role's `mise.toml`, so each guest installs fnox too. No guest runs it, as the
  host keeps the secrets and its key.
