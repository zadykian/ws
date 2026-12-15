# devtools' pins

`internal/devtools` holds `tools.toml`, the one pin of Go, Node, gopls and the github language
servers for both sides. A guest's [devtools](../../ubuntu/roles/devtools/README.md) and the Mac's
[devtools](../../macos/roles/devtools/README.md) link it as their `mise.toml`. So Fresh's one
config meets the same servers on both sides, and the npm servers of
[langservers](../langservers/README.md) run under one Node. The gates build and test with its Go
too: `.tools/run` reads the version here, and the URL and SHA-256 from the guests' and the Mac's
`mise.lock` ([The gates](../../.tools/README.md)).

## Use

`make pins` bumps it with each side's lock ([The pins](../../.tools/README.md#the-pins)). By hand,
change the version in `tools.toml`, and lock each side again in a copy of the tree, as
[The tools](../../ubuntu/roles/devtools/README.md#the-tools) says. Each side's links read the
version by `tool`.

## Limits

- Every env loads a role's `mise.toml`, so the host installs these tools too, and runs none.
- A Go of a newer minor version may need a newer Delve, which a guest pins apart.
