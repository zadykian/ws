# The host's sites' checks

These checks try [the host's names](../roles/names/README.md) and [its sites](../roles/caddy/README.md)
from the Mac and the iPad. CI's `host` job joins no tailnet and runs no Safari, so it asks the
names and the sites from the host. They follow [the real machine's checks](README.md), and a
failure reopens the issue of its part.

## Use

1. Set the host and its guest `main` up, as [the real machine's checks](README.md) say.
1. Give it its DNS token, as [The DNS token](../runbook.md#the-dns-token) says, with
   `WS_ACME_DIRECTORY` at its default, as no device trusts staging's certificate.

## The checks

**38. A device of the tailnet finds and trusts the host's sites, with nothing installed on it.**

- On the Mac, `dscacheutil -q host -a name HOST.DOMAIN` prints `10.99.H.B`.
- In `main`, make a Vite project and start it by `npx vite --host`, with `.HOST.DOMAIN` in its
  `server.allowedHosts` ([A guest's dev server](../runbook.md#a-guests-dev-server)). Safari on the
  Mac and the iPad, with Private Relay on, opens `https://5173-main.HOST.DOMAIN`. An edit of the
  page in the guest reloads it on both, by Vite's WebSocket through Caddy.
- Safari on the Mac and the iPad opens SigNoz's UI at `https://signoz.HOST.DOMAIN`, with no
  warning of its certificate. Its Logs page's Live view shows the host's new lines through Caddy.
- On the host, `journalctl -u caddy` names the obtained certificate, and holds no token.
- Make a second token, and set it in place of the first, as the runbook's rotation says. After the
  host's next hourly fetch, `systemctl show -P ActiveEnterTimestamp caddy` shows a restart, and
  the sites open.
- Record: the time that the first certificate took, and the versions of macOS and iPadOS.

## Limits

- The renewal is not tried, as it comes weeks later. The doctor tells of one that fails.
