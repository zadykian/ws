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

### The build

The package's Caddy holds no DNS module, so `ws ubuntu host caddy build` builds the package's
version with the modules of [files/modules.txt](files/modules.txt). xcaddy runs it with the Go that
[devtools](../devtools/README.md) pins. Go takes each module from its proxy alone and checks it
against its checksum database.

- dpkg keeps the package's binary as `/usr/bin/caddy.deb`, by a local diversion, and the build
  stands at `/usr/bin/caddy`. The package still gives the unit and the user.
- A run builds anew where the version of the package, of a module or of Go moved, as
  `caddy build-info` tells. A new xcaddy alone builds nothing.
- A build takes about a minute on 8 cores and 2 GB in `/var/tmp`, which the run clears. It gets an
  environment of its own, with no secret of the run.
- A build that fails, or whose binary lacks a pinned version, fails the run and leaves the binary in
  place. So does a diversion of `/usr/bin/caddy` that ws did not add.
- A bump of the package stops Caddy and takes it off the boot until the new build stands. Where
  that build fails, no site answers until a run builds it: run the setup again.
- The setup restarts a Caddy that runs another binary than the one in place, so the next run makes
  up for a restart that a cut-off run missed.
- A module taken out of `files/modules.txt` stays in the binary until a version moves, as
  `build-info` names the modules that others need too. To drop it at once, remove
  `/usr/bin/caddy` and run the setup.

### The domain

`WS_DOMAIN` names the public domain that holds the hosts' zones, `zadykian.work` by default. A
host's zone is `HOST.WS_DOMAIN`. The value is a zone of its own at Cloudflare, never a name under
one.

`WS_ACME_DIRECTORY` names the ACME directory of the CA that signs a host's certificate, Let's
Encrypt's by default, `https://acme-v02.api.letsencrypt.org/directory`. Let's Encrypt's staging
serves a trial, as CI's: no device trusts what it signs.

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
