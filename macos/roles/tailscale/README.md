# Tailscale on the Mac

`mise bootstrap` installs Tailscale's standalone app on the Mac, which joins the tailnet of the
hosts. [`mise.macos.toml`](mise.macos.toml) holds the install.

## The app

mise installs `/Applications/Tailscale.app` from the cask `tailscale-app` by its `brew-cask`
backend, which needs no Homebrew. A cask takes the latest version alone, outside the SHA-256 rule of
the downloads, as [Ghostty's](../ghostty/README.md#ghostty) does. The app then updates itself.

The app's system extension, signed by Tailscale, runs as root. So does the pkg's install: mise runs
`installer` through sudo on a first run, and the pkg's postinstall writes `/usr/local/bin/tailscale`.
Both are Tailscale's code, so [the tunnel's rule](../../README.md#the-macs-tunnel) holds, where
root runs no file of the user's. Two other ways fail:

- The formula's `tailscaled` is a file that the user can replace, and it would run as root.
- The App Store's app is one that mise cannot install.
