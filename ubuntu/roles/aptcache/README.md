# aptcache

The `aptcache` role runs apt-cacher-ng (acng) on a host's loopback, as a cache of Ubuntu's archive
for the host's apt and its guests'. A guest then fetches a package the host already holds from
the host, and gains no path but to Ubuntu's archive.

## Limits

- acng caches Ubuntu's archive alone, from the host's own mirrors and from Ubuntu's. Any other
  source, and every HTTPS source, goes direct: apt asks a cache for `http://` URIs alone.
- apt goes direct wherever acng does not answer, so it never waits on a missing cache. A host's
  first run, which installs acng, fetches direct, and so does a guest without its device.
- The store has no size cap, as acng has no quota option. Its daily expiry removes only a file
  that no index names, so a guest that fetches many files can fill the host's disk.
- apt's probe checks for an HTTP answer on acng's port, not for acng. Where nothing holds the
  port, any local user can bind it and take the host's Ubuntu requests. InRelease's signatures
  still guard the content, but that user can withhold or replay indexes.
- A guest's ACLs drop the private ranges and the host's addresses, and the cache adds one narrow
  pass. A mirror on the LAN that the host's sources name serves Ubuntu's archive to the guests.
- acng holds an OOM score of -500, under the guests'
  ([incus](../incus/README.md#the-host-before-the-guests)). The run that first writes its drop-in
  restarts it once, before the guests' units.
- acng's report page can expire and delete the store. A password that ws draws once per host
  shuts it, and no one logs in with it.

## See also

- `ws ubuntu host apt-cache --help`: the commands that the role's units run.
- [The link to the cache](../incus/README.md#the-link-to-the-cache): the device by which a guest
  reaches acng.
- [The frame](../frame/README.md): how a role's mise files and units run.
