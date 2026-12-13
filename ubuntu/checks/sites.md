# The host's sites' checks

These checks try [the host's names](../roles/names/README.md) and [its sites](../roles/caddy/README.md)
from the Mac and the iPad. CI's `host` job joins no tailnet and runs no Safari, so it asks the
names and the sites from the host. They follow [the real machine's checks](README.md), and a
failure reopens the issue of its part.

## Use

1. Set the host and its guest `main` up, as [the real machine's checks](README.md) say.
1. Trust the host's root on the Mac and the iPad, as
   [The host's root](../runbook.md#the-hosts-root) says.

## The checks

**38. A device of the tailnet finds and trusts the host's sites, and no name outside its zone.**

- `ws macos servers list` shows `10.99.H.B` under `NAMES`.
- In `main`, make a Vite project and start it by `npx vite --host`, with `.HOST.internal` in its
  `server.allowedHosts` ([A guest's dev server](../runbook.md#a-guests-dev-server)). Safari on the
  Mac and the iPad, with Private Relay on, opens `https://5173-main.HOST.internal`. An edit of the
  page in the guest reloads it on both, by Vite's WebSocket through Caddy.
- Safari on the Mac and the iPad opens SigNoz's UI at `https://signoz.HOST.internal`, with no
  warning of its certificate. Its Logs page's Live view shows the host's new lines through Caddy.
- On the host, sign a certificate for `other.internal` by Caddy's intermediate, which the root
  signed, in a temporary directory:

  ```sh
  ca=/var/lib/caddy/.local/share/caddy/pki/authorities/ws
  openssl req -x509 -CA $ca/intermediate.crt -CAkey $ca/intermediate.key -days 1 -nodes \
      -newkey ec -pkeyopt ec_paramgen_curve:P-256 -keyout other.key -out other.crt \
      -subj /CN=other.internal -addext subjectAltName=DNS:other.internal \
      -addext extendedKeyUsage=serverAuth
  ```

- Run `systemctl stop caddy`, then serve it in Caddy's place:

  ```sh
  openssl s_server -accept 10.99.H.B:443 -cert other.crt -key other.key \
      -cert_chain $ca/intermediate.crt -www
  ```

- On the Mac, add `10.99.H.B other.internal` to `/etc/hosts`. Safari refuses
  `https://other.internal`, as the name is outside the root's constraint.
- End `s_server`, run `systemctl start caddy`, and remove the line and the directory.
- Record: Safari's reason for the refusal, and the versions of macOS and iPadOS.

## Limits

- The refusal is tried on the Mac alone, as the iPad has no `/etc/hosts`. Both apply the same
  constraint, which the root marks critical.
- The certificate carries the serverAuth usage and a short life, as Apple's rules for a TLS
  certificate want, so that Safari refuses it for its name alone.
