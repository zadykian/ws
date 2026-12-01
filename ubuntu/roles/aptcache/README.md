# aptcache

The `aptcache` role runs apt-cacher-ng (acng) on a host, on its loopback, for Ubuntu's archive.
Its lines sit in `mise.host.toml` ([The frame](../frame/README.md)); it has no unit of its own yet.
No client uses it in this form: the host's apt and its guests' reach it by later changes.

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
