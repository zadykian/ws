# langservers

The language servers that npm installs, and the lock that pins each by its sha512 integrity. The
guest's [devtools](../../ubuntu/roles/devtools/README.md) links both files from its `files/npm/`
and runs `npm ci` on them as root.

## Use

### A bump

1. Edit the package's version in `npm/package.json`.
2. In `internal/langservers/npm`, run
   `npm install --package-lock-only --ignore-scripts --no-audit --no-fund`.
3. Check each `integrity` against `npm view PACKAGE@VERSION dist.integrity`, then commit both
   files.

The next setup runs `npm ci` again, as its stamp holds both files' sums.
