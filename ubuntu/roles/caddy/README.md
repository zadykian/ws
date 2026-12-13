# caddy

The `caddy` role gives the host's root, a CA of its own, which Caddy signs the host's sites under.

## Use

### The root

`ws ubuntu host caddy root` makes the root once: a P-256 CA for `HOST.internal` and the names under
it alone, valid for ten years, HOST being the host's name, `/etc/hostname`. Its constraint excludes
every IP address too, so its key signs for no real site. systemd-creds seals the key as
`/etc/credstore.encrypted/caddy-root-key`, by the host's key and its TPM where it has one. The
certificate is `/etc/caddy/ws-root.crt`, which anyone may read.

A root of another name, as after a rename of the host, fails the run and stays, as each device
trusts it. So does one whose key does not open, as after a TPM's clear, or is gone. The runbook
makes a new one ([The host's root](../../runbook.md#the-hosts-root)). A lone key, which a run cut
short leaves, as it writes the key first, is replaced.

A new root takes away Caddy's intermediate, which the old one signed, and the certificates under
it. Then Caddy restarts where it runs, and signs them anew.

## Limits

- The root's key never leaves the host, and no backup holds it: a rebuilt host makes a new root,
  which each device trusts anew.
