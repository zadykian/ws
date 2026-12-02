# aptcache

The `aptcache` role runs apt-cacher-ng (acng) on a host, on its loopback, for Ubuntu's archive.
Its lines sit in `mise.host.toml` and `mise.guest.toml` ([The frame](../frame/README.md)); it has no
unit of its own yet. The host's apt reaches acng by [the probe](#the-probe). A guest's probe finds no
port until a later change gives the guest its device.

## What it serves

acng serves Ubuntu's archive alone. [acng.conf](files/acng.conf) sets `ForceManaged`, so that a
request outside the remap's prefixes gets 403, and `PassThroughPattern: ^$`, so that no CONNECT and
no other host passes. `VfilePatternEx` adds `cnf/Commands-*.xz`, which `ForceManaged` refuses by its
plain name. It binds `127.0.0.1:3142`. An HTTPS source never passes through it: apt asks
a cache for `http://` URIs alone.

The remap `uburep` maps Ubuntu's archive, security and ports, and each backend, to the backends
alone. acng fetches from them whatever host a request names.

## The backends

`/etc/apt-cacher-ng/backends_ubuntu` holds the host's own mirrors, one URL a line. mise renders it
from `ws ubuntu host apt-cache mirrors`, which prints:

1. each `http://` word of a `URIs:` field of `/etc/apt/sources.list.d/ubuntu.sources`, but of a
   stanza with `Enabled: no` or with no `deb` in its `Types:`;
2. for a `mirror+file:` word, the first field of each `http://` line of that file, as on GitHub's
   runners;
3. Ubuntu's own archive and security for amd64, or ports for arm64, last.

The list is never empty: acng fails to start on an empty remap. The package's postinst builds its
own list from `deb` lines alone, none of which a deb822 file holds, so ws writes the file before
the package. A changed source changes the file once and restarts acng once.

## The files and the package

ws writes `/etc/apt-cacher-ng/acng.conf` before the package. The postinst then starts acng on ws's
config, never on the package's, which listens on every address, and dpkg keeps it under
`--force-confold`.

## The store

The store is the package's, `/var/cache/apt-cacher-ng`, on the host's root filesystem. The package's
`/etc/cron.daily/apt-cacher-ng`, which the role's `apt:cron` keeps, expires a file that no index has
named for `ExThreshold`, 4, days. acng has no size or quota option, so a guest that fetches many
real files can fill the disk.

## The probe

`/usr/local/sbin/ws-apt-cache-detect`, [one file](files/ws-apt-cache-detect) for both sides, is
apt's `Proxy-Auto-Detect` script, which [30ws-apt-cache](files/30ws-apt-cache) names. apt runs it as
`_apt`, for each `http://` URI, and for a `mirror+file:` source with the mirror's URI. It prints
`http://127.0.0.1:3142` where the URI is Ubuntu's archive, security or ports, or a line of the
host's `backends_ubuntu`, and acng answers an HTTP request in 2 seconds. Else it prints `DIRECT`:
any other source, a missing listener, or a port that accepts and closes. So apt never waits on a
missing cache. An HTTPS source gets no probe, and never passes through acng. The probe checks for
an HTTP answer, not for acng: where nothing holds the port, any local user can bind it, and apt
then sends its Ubuntu requests there. The signatures of InRelease still guard the content, but
that user can withhold or replay indexes.

A host's first run downloads its packages before acng exists, so those go `DIRECT`. A guest has no
backends file, so its probe knows Ubuntu's three hosts alone.
