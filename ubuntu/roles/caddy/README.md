# caddy

The `caddy` role serves a guest's dev server to the tailnet over HTTPS, at
`https://PORT-MACHINE.HOST.internal`, under the host's root, a CA of its own. Caddy ends TLS on
the host and passes each request to `MACHINE.incus:PORT`. HOST is the host's name,
`/etc/hostname`, whose names the [names](../names/README.md) role answers.

## Use

### The sites

Caddy listens on the host's slot address alone, `10.99.H.B` on TCP 443, with one certificate for
every name of `*.HOST.internal`. ufw lets it in from `tailscale0` alone, so no guest reaches
Caddy. Caddy asks Incus's dnsmasq on the bridge for `MACHINE.incus`, and sends from the slot
address, which the [ingress ACL](../incus/README.md#what-reaches-it) lets reach every guest's
port.

- `PORT-MACHINE`, as `8080-main`, passes to that guest's port. A dev server there binds every
  address, or the guest's own, and allows the name as its host: Vite's `allowedHosts`, for one.
- A machine that does not exist, or a port where nothing listens, gives 502.
- A role's route, a file of `/etc/caddy/routes.d`, serves a name of its own before the split,
  as [signoz](../signoz/README.md#use) serves `signoz.HOST.internal`. A guest named as one stays
  reachable by its `PORT-MACHINE` names.
- Any other name of the zone gives 404, and Caddy asks no guest.

Caddy runs as the package's `caddy.service`. ws writes its Caddyfile whole and a drop-in that
gives it the root's key, and restarts it where either changes. A route's change reloads it. Caddy
opens no port 80 and adds nothing to the host's own trust.

### The root

`ws ubuntu host caddy root` makes the root once: a P-256 CA for `HOST.internal` and the names under
it alone, valid for ten years, HOST being the host's name, `/etc/hostname`. Its constraint excludes
every IP address too, so its key signs for no real site. systemd-creds seals the key as
`/etc/credstore.encrypted/caddy-root-key`, by the host's key and its TPM where it has one. The
certificate is `/etc/caddy/ws-root.crt`, which anyone may read.

`ws ubuntu host ca` prints the root as a `.mobileconfig` profile, which each device installs and
trusts by hand ([The host's root](../../runbook.md#the-hosts-root)). Its identifier holds the
host's name, so a new root's profile replaces the old.

A root of another name, as after a rename of the host, fails the run and stays, as each device
trusts it. So does one whose key does not open, as after a TPM's clear, or is gone. The runbook
makes a new one ([The host's root](../../runbook.md#the-hosts-root)). A lone key, which a run cut
short leaves, as it writes the key first, is replaced.

A new root takes away Caddy's intermediate, which the old one signed, and the certificates under
it. Then Caddy restarts where it runs, and signs them anew.

## Limits

- The root's key never leaves the host, and no backup holds it: a rebuilt host makes a new root,
  which each device trusts anew.
