# langservers

The language servers that npm installs, and the lock that pins each by its sha512 integrity. A
guest and the Mac install the same three packages from these two files, so a bump changes both
sides. Each side's devtools role links them from its `files/npm/` and runs `npm ci` on them: the
guest's [devtools](../../ubuntu/roles/devtools/README.md) as root, the Mac's
[devtools](../../macos/roles/devtools/README.md#the-language-servers) as the user. Both run the
Node of [devtools' pins](../devtools/README.md).

## Use

### A bump

1. Edit the package's version in `npm/package.json`.
2. In `internal/langservers/npm`, run
   `npm install --package-lock-only --ignore-scripts --no-audit --no-fund`.
3. Check each `integrity` against `npm view PACKAGE@VERSION dist.integrity`, then commit both
   files.

The next setup of each machine runs `npm ci` again, as its stamp holds both files' sums.
