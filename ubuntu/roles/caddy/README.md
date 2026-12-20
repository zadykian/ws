# caddy

The `caddy` role serves a guest's dev server to the tailnet over HTTPS, at
`https://GUEST.HOST.DOMAIN:PORT`, with a certificate of Let's Encrypt's. Caddy ends TLS on the
host and passes each request to `GUEST.incus:PORT`. HOST is the host's name, `/etc/hostname`, and
DOMAIN is `WS_DOMAIN`. The role also keeps the host's names in public DNS.

## Use

### The sites

Caddy listens on TCP 444 of every address, with one certificate for every name of
`*.HOST.DOMAIN`, and a device opens it at 443 or at PORT ([The ports](#the-ports)). ufw lets it in
by `tailscale0` alone, so no guest and no device of the LAN reaches Caddy. Caddy asks Incus's
dnsmasq on the bridge for `GUEST.incus`, and sends from the bridge address, which the
[ingress ACL](../incus/README.md#what-reaches-it) lets reach every guest's port.

- `GUEST.HOST.DOMAIN:PORT`, as `main.HOST.DOMAIN:8080`, passes to that guest's port. A dev server
  there binds every address, or the guest's own, and allows the name as its host: Vite's
  `allowedHosts`, for one. The guest gets the browser's `Host` with its port, and
  `X-Forwarded-Proto: https`.
- A port opens the moment its service listens, as nothing watches a guest. A guest that does not
  exist, or a port where nothing listens, gives 502.
- A fork takes its own name as GUEST, as `main-2`.
- A role's route, a file of `/etc/caddy/routes.d`, serves a name of its own before the guests, at
  every port, as [signoz](../signoz/README.md#use) serves `signoz.HOST.DOMAIN`. So the values
  refuse a guest named `signoz`.
- Any other name of the zone gives 404, as does a guest's with no port, and Caddy asks no guest.

Caddy runs as the package's `caddy.service`. ws writes its Caddyfile whole and a drop-in that
gives it the token, and restarts it where either changes. A route's change reloads it. Caddy
opens no port 80.

### The ports

Caddy listens on 444 alone, as 7,000 listeners took it 700 MB, and one taken port would stop it. So
the nft table `ws_caddy` sends it what a device of the tailnet opens on the host, on TCP 443 and on
1024 to 65535. Caddy reads the port from the request's `Host`. The unit
`ws-caddy-ports.service` loads the table before the network is up, and a run reloads it where the
one in force differs.

- Caddy takes 444, not 443. Linux refuses a bind of every address while a socket listens on one
  address of the port. GitHub's egress proxy holds 127.0.0.2:443 on some runners. 444 lies below
  the table's range: only root binds it, and no device names it.
- ufw sees the port 444 that the table gives a packet, so its one rule opens every port.
- A packet to a guest's own address, or to the VPN's relay, is not the host's, and passes.
- The table comes before Docker's rules, so no port that a container of the host publishes takes a
  device's request.
- While Caddy is off, each port refuses the connection.
- The table sees a device's packets alone. On the host, ask Caddy on loopback, by
  `curl --connect-to ::127.0.0.1:444 https://GUEST.HOST.DOMAIN:PORT`.

### The build

The package's Caddy holds no DNS module, so `ws ubuntu host caddy build` builds the package's
version with the modules of [files/modules.txt](files/modules.txt). xcaddy runs it with the Go that
[devtools](../devtools/README.md) pins. Go takes each module from its proxy alone and checks it
against its checksum database.

- dpkg keeps the package's binary as `/usr/bin/caddy.deb`, by a local diversion, and the build
  stands at `/usr/bin/caddy`. The package still gives the unit and the user.
- A run builds anew where the version of the package, of a module or of Go moved, as
  `caddy build-info` tells. A new xcaddy alone builds nothing.
- A build with empty caches takes about a minute on 8 cores and 2 GB, most of it Go's caches. Its
  own files wait in `/var/tmp`, which the run clears. It gets an environment of its own, with no
  secret of the run.
- Go's module and build caches stay in `/var/cache/ws/caddy-build`, root's alone, so a later build
  downloads and compiles what moved alone. Go still checks each module it takes from the cache
  against its checksum database, but trusts a cached build's output: a file planted there reaches
  the binary. Go trims
  the build cache's old entries, and the module cache keeps each version it took.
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
one. Give the domain no other use, such as a public site with a login, as a guest's page can set
cookies for each name of it ([Limits](#limits)).

The domain is a zone of its own, as Cloudflare makes a subdomain a zone on Enterprise alone, and a
zone's token cannot be scoped to a subdomain. Caddy issues the wildcard by DNS-01, as Tailscale's
wildcard needs the policy's `dns-subdomain-resolve`. That attribute is gated (tailscale#18356),
and the console refused it to this tailnet.

`WS_ACME_DIRECTORY` names the ACME directory of the CA that signs a host's certificate, Let's
Encrypt's by default, `https://acme-v02.api.letsencrypt.org/directory`. Let's Encrypt's staging
serves a trial, as CI's: no device trusts what it signs.

### The token

Let's Encrypt signs a wildcard by a DNS record alone. Caddy writes that record, under
`_acme-challenge`, and [the host's own](#the-record) by a Cloudflare token, the host's secret input
`WS_DNS_TOKEN` ([Secret inputs](../frame/README.md#secret-inputs)). The token holds two permissions on the one
zone `WS_DOMAIN`: Zone.DNS:Edit writes the records, and Zone.Zone:Read finds the zone by its name.
Every host takes the one token, so a host that leaks it lets its reader change any record of the
domain. The runbook makes the token and rotates it
([The DNS token](../../runbook.md#the-dns-token)).

systemd-creds seals it as `/etc/credstore.encrypted/ws-dns-token`, and systemd opens it for Caddy
alone, as a file that its config names by path. The run of setup that seals a new token restarts
Caddy.

Who reaches Caddy's admin API can load a config that reads the token. So the API is no port of
loopback's, the default, but the socket `/run/caddy/admin.sock`, which Caddy's own user and
root alone open. `systemctl reload caddy` asks it there.

Until a token is sealed, Caddy stays off, as after a new host's first setup, which runs with no
secrets. A run under the secrets refuses an empty token before it changes anything. Where the
sealed token goes later, as at the keys' reset, the unit's condition keeps a start of Caddy from
failing.

### The record

Caddy's module `dynamic_dns` keeps the host's one public record, the A of `*.HOST` in the zone
`WS_DOMAIN`, at the IPv4 address of `tailscale0`. So a device of the tailnet finds the host's names
by any resolver, with no entry in Tailscale's console, and no other device reaches that address.

- Before the host joins the tailnet, the module finds no address. It writes nothing, logs the miss
  and looks again, at first after 5 seconds, then at 5 minutes at most.
- It then looks each 30 minutes, so a new enrollment's address reaches the record by itself.
- It writes an address once, and takes a write that Cloudflare refused as done. The next write
  comes with another address or at a restart: run `systemctl restart caddy`.
- A router whose resolver drops private addresses from answers hides the record from the devices
  that ask it.
- The wildcard covers the names under `HOST.DOMAIN`, and not that name itself.
- Nothing deletes the record. Once a host is renamed or retired, delete its `*.HOST` at Cloudflare,
  as `ws macos servers remove` says. A retired host goes off first, or its Caddy may write it again.

### The certificate

Caddy asks for the certificate as it starts, and the first takes a minute or two, while the record
reaches the zone's nameservers. Caddy renews it once a third of its life is left. It keeps the
certificate, its key and the ACME account's in `/var/lib/caddy`. No port of the host opens to the
internet for it.

### The check

`ws ubuntu host caddy check` fails where a device could not open the host's sites, and prints a
line for each fault. The doctor's check `caddy` runs it ([doctor](../doctor/README.md)).

- It asks Caddy on loopback for the certificate. It wants the host's zone alone, and 10 days left.
  It checks no chain, so a host on staging passes.
- It asks the host's resolver for a name of the zone, and wants the address of `tailscale0`. A
  resolver may keep an answer of no such name for half an hour, so the check may fail that long
  after the first write.
- Where the LAN's resolver drops private addresses from answers, it finds no record, though the
  record stands. The check then fails at each run, and hides a later fault of the certificate. Give
  the host another resolver, or the router an exception for `WS_DOMAIN`.
- A host with no token sealed passes, as Caddy is off. One with no tailnet address has no record,
  and passes too.

## Limits

- HOST must be one DNS label of lower case: letters, digits and dashes, with no dash at either
  end. The plan fails another name, and an empty one. Rename such a host by
  `hostnamectl hostname NAME`. The host's secrets' profile, `fnox.HOSTNAME.toml`, goes by the name
  too, so rename it in the secrets' repository.
- A port below 1024 stays the host's, as sshd's 22, so a guest's service takes one from 1024 up.
- A browser refuses some ports itself, 6000 and 10080 among them.
- Cookies ignore the port, so the services of one guest share theirs.
- A browser takes every name under `WS_DOMAIN`, on each host, as one site. So a page that a guest or
  a fork serves can set a cookie that each guest's service then gets, on every host. Its requests to
  them carry their `SameSite` cookies too. Name a dev server's own cookie with the `__Host-` prefix,
  which no other name can set, and have it check `Origin`.
- A service of the host's own for the tailnet, on a port from 1024 up, takes an accept above the
  redirect in [files/ports.nft](files/ports.nft), beside its rule of ufw.
- Each certificate stands in the public logs of Certificate Transparency, so anyone may read the
  names of the hosts. The wildcard keeps the guests' names out. The public record shows each host's
  tailnet address too, which answers the tailnet alone.
- Let's Encrypt signs at most five certificates a week for the same names. No backup holds
  `/var/lib/caddy`, so a host rebuilt more often than that waits with no certificate.
- Caddy prints a malformed token whole as it fails to start. Its unit drops that line from the
  journal, so a start that fails with no reason there holds such a token.
