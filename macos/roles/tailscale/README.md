# Tailscale on the Mac

The `tailscale` role installs Tailscale's standalone app, which joins the Mac to the hosts'
tailnet, and sets the Mac's node to take the tailnet's routes. ssh then reaches each host at its
tailnet address ([ssh's hosts](../ssh/README.md#sshs-hosts)).

## Use

### The node

1. Log the app in once, by hand, with key expiry off for the Mac, as
   [the runbook](../../runbook.md#tailscale) says.
2. Run `ws macos setup` again. The first setup of a new Mac stops at the node, which is not running
   yet, and names the runbook's step.
3. Run `ws macos servers list` to see each host's link: `direct`, `relayed` or `offline`.

`ws macos doctor`'s check `tailnet` fails where the app's status says that the node is not up,
or gives no answer within 10 s ([The doctor](../../README.md#the-doctor)).

ws sets `--accept-routes` and `--accept-dns` on the node, and no ws command turns either off. The
second gives the Mac MagicDNS's names. The console's global nameservers stay empty, so the Mac's
other lookups stay its own. A host's sites have their names in public DNS
([The record](../../../ubuntu/roles/caddy/README.md#the-record)). Where a host relays its VPN, the
VPN's networks and names come through it too
([The relay](../../../ubuntu/roles/ikeward/README.md#the-relay)). ws picks no exit node: the Mac picks a host
in the app's menu when it needs one ([The exit node](../../../ubuntu/roles/tailscale/README.md#the-exit-node)).

### The app

The app comes from the cask `tailscale-app`, at its latest version, outside the SHA-256 rule, and
then updates itself. Its system extension and its pkg's install run as root, and both are
Tailscale's signed code. So the rule holds that root runs no file of the user's. The formula's
`tailscaled` would be a file that the user can replace, run as root, and mise cannot install the
App Store's app.

## Limits

- A host's node counts where its hostname is the server's name and its tags hold `tag:ws-host`, so
  that a member's own device called `srv` is none.
- An app that was never opened, or whose extension is not allowed, gives no answer. ws ends the
  call after a few seconds. ssh then takes each host's fallback, and setup goes on.
- On a virtual machine ws asks the app nothing, and CI's runner gets the app alone: it can approve
  no extension and holds no login.
- ws sets nothing on the iPad.

## See also

- [The firewall](../firewall/README.md): block-all stays, as no node of the tailnet opens a
  connection to the Mac.
