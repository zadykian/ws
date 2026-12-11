# Tailscale on the Mac

`mise bootstrap` installs Tailscale's standalone app on the Mac, which joins the tailnet of the
hosts. [`mise.macos.toml`](mise.macos.toml) holds the install and the line of its unit.

## The app

mise installs `/Applications/Tailscale.app` from the cask `tailscale-app` by its `brew-cask`
backend, which needs no Homebrew. A cask takes the latest version alone, outside the SHA-256 rule of
the downloads, as [Rex's](../rex/README.md#the-casks) does. The app then updates itself.

The app's system extension, signed by Tailscale, runs as root. So does the pkg's install: mise runs
`installer` through sudo on a first run, and the pkg's postinstall writes `/usr/local/bin/tailscale`.
Both are Tailscale's code, so the rule holds that root runs no file of the user's. Two other ways fail:

- The formula's `tailscaled` is a file that the user can replace, and it would run as root.
- The App Store's app is one that mise cannot install.

## The node

The login is by hand, once: [the runbook](../../runbook.md#tailscale) gives the steps, key expiry
off for the Mac and the iPad among them. ws sets nothing on the iPad.

The unit `state/tailscale` runs `ws macos tailscale set` as the user, through the app's command
line, which needs no root. It fails while the node is not `Running`, with the runbook's step in its
message. So the first setup of a new Mac ends there, with the units after it by name waiting, and
the second follows the login. Where the node runs, it sets `--accept-routes` and
`--accept-dns=false`. `--check` reads `status --json` and `debug prefs`. It fails where the login is
missing, routes are off or DNS is on. No ws command turns `--accept-routes` off. `tscli` in
`macos/internal` wraps the command line, and ends a run after 5 seconds: an app that was never
opened, or whose extension is not allowed, gives no answer and never exits. `internal/tailnet` reads
both outputs, as the host does: a status with JSON counts whatever the exit, and prefs that lack
`CorpDNS` or `RouteAll` fail.

CI cannot approve the extension and holds no login. The unit is off on its runner by the fact
`.VM`, `Read` gives no status there, and the runner gets the app alone
([the client job](../../../.github/workflows/README.md#the-mac)).

The firewall's [block-all](../firewall/README.md) stays: no node of the tailnet opens a connection to
the Mac, and replies to its own packets pass.

## The hosts' nodes

`Read` runs `status --json` as the user, and `Host(NAME)` gives the node of the ws host NAME for ssh
([ssh's hosts](../ssh/README.md)) and `ws macos servers list`. A node counts where its hostname is
NAME in any case and its tags hold `tag:ws-host`, so that a member's own device called `ws` is none.
Of two online ones it takes the lower address. Of two offline ones it takes the one seen last, by
`LastSeen`, and then the lower address. So ssh's file keeps the text of the host's newest node while
it sleeps. Tailscale lists `LastSeen` for an offline node alone, so it ranks offline nodes alone,
and one with none is the oldest. The address is the node's first IPv4 one. The link is `offline`,
`direct` where the app sends by a direct path now, and else `relayed`: a peer with no packet yet
reads so, as its first ones go by the relay. Any failure to read, as no app, no login, no answer or
no JSON, gives no node, and stops no setup: ssh's fallback stands alone. On a VM, `Read` runs no
command line and gives no node, as each run of `ws unit` or `ws macos servers list` would wait out
the deadline. The facts and `servers list` then show the fallback and `offline`.
