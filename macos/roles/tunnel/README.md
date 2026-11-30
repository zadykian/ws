# The tunnel daemons

`ws macos tunnel run --server NAME` is the daemon of one server ([The Mac](../../README.md)).
Each has its own utun and its own directory, `/etc/ws/tunnel/NAME`, with `tunnel.conf` and
`routes.d`. The Mac's key sits beside the directories. A daemon reads the other servers' directories
too, so that two of them keep apart. It writes nothing there.

## Networks

A network that two servers' `routes.d` hold goes through neither tunnel: each daemon leaves out
what any other holds, by overlap, and logs `leaves NETWORK out: server NAME's routes.d holds
NETWORK` at each read. Neither depends on which reads first.

A network that holds another server's endpoint goes out as one that holds the daemon's own: the
packets of that server's tunnel must not enter this one. The endpoints are the other's
`WS_LAN_ADDRESS` and its `WS_REMOTE`, as the resolver gives it at the start of each round and at
each read. The daemon looks up the other servers' remotes at once, with 2 s for them all. One
with no answer by then counts as unresolved, as one that fails does, until the next round or read.

## Routes

A daemon deletes a route only where `route -n get` names the network itself, by its destination and
mask, and says the route goes through its own utun. Any other answer counts as gone: a lookup with
a mask answers with the default where the network has no route of its own. A /32 counts with no
mask line, as a host route's answer may hold none. A daemon leaves a route that goes through
another utun or the Mac's own interface alone, and logs
`leaves the route to NETWORK alone: it goes through IFACE, not UTUN`. macOS's `route` exits 0 where
an add or a delete fails, so a daemon reads `route -n get` after each, and counts it done only
where the table shows it.

## A yield

`/var/run/ws-tunnel.yield`, root's, holds the networks that another owner routes in place of the
tunnels, a network a line. Each daemon reads it at its start and at each read. It leaves out each
of its networks that a yielded one holds, equal or narrower, and logs `leaves NETWORK out, as it
yields YIELDED to another owner`. It deletes that network's route by the rule above. A wider
network stays routed, as the other owner's narrower routes win by length. Once the file is gone, a
read routes the networks again.

A daemon leaves a `-reject` route to `127.0.0.1` at each yielded network that holds one of its
networks, also one that it left out before. No packet goes in clear before the other owner's floor
stands there. One step is the exception: a network that equals its yielded one goes in clear
between the delete of its route and its reject. The reject sits at the yielded prefix, not a
narrower one, which would win over the other owner's routes by length. A reject that stands there
already stays, and the daemon takes it as its own, as after a restart. Each time it routes, the
daemon reads the table at its rejects. One that another program deleted it logs as
`finds the -reject route to NETWORK gone`, and adds again where the yield holds it. Where a
reject's add fails, and no route stands at its prefix, the daemon keeps the routes under it, and
puts back a route that it deleted there. It tries again the next time it routes, and its state
leaves that network out of the yield it took. Where another route stands at the prefix, the
networks under it follow that route, and the deletes go on.

A daemon routes a network again over a reject at its prefix, whoever added it. Where that add
fails, it puts the reject back. The daemon lets go of a reject that the yield no longer holds, with
no delete, as it may stand for another daemon's network too. It keeps one that holds a network
whose add failed where no route of that network's own stands, as the network would go in clear. Its
stop deletes no reject.

A missing file yields nothing, and a daemon skips a line that is no IPv4 network. A reboot clears
the file. `ws macos tunnel status` prints the rejects that the daemon holds, as `yielded to another
owner: NETWORKS`, and none where no network of its lies under the yield. Its state keeps the yield
that the routes took apart, for a caller that waits. A reject that a failed take-back keeps counts
as still yielded, so the caller does not read the take-back as done.

`sudo /usr/local/bin/ws macos tunnel yield [CIDR...]` refuses a network that is no IPv4 network,
writes the file whole and has every loaded daemon read it, by SIGHUP. With no network it removes
the file. It returns once each daemon's state shows the change, as a caller that goes on at once
races the daemons. It fails after 5 s, or on a failed signal, and names the daemon. The yield is
no file of `routes.d`, which only adds networks, and whose sum launchd's unit keeps in its stamp.

`/var/run/ws-tunnel.rejects`, root's, records each yielded network whose reject may still stand,
and takes a yield's networks before the yield file. Once each daemon took the change, `yield`
deletes the reject at each recorded network that the yield no longer holds, as root, also where no
daemon is loaded. The record then holds the yield. A failed wait deletes none. A reject that still
stands after its delete keeps its line, and `yield` fails and names it.

## Reading again

Each daemon's job in launchd's unit of the tunnel lists every server's `tunnel.conf` and
`routes.d`. So a bootstrap that changes one sends every loaded daemon a SIGHUP, and each counts
that server's endpoints and networks at once.

`ws macos tunnel routes`, and the removal of a server's daemon by `ws macos tunnel
conf`, have every loaded daemon read again, by SIGHUP. A daemon routes at once what a gone server
held.

## The cable

The cable reaches one server, the one whose file has `WS_CABLE_SERVICE`, and its guests. Their
`tunnel.conf` says `WS_CABLE=yes`, and only their daemons and the server's direct way try
`10.77.0.1`, first, each at its own port. The other servers leave the cable out, as they would try
an address that is no server of theirs.

## A new copy of ws

A daemon looks at root's copy of `ws`, `/usr/local/bin/ws`, at each tick, 10 s after the last.
Where a new file took its place, as install.sh does, it logs `root's copy of
ws is new; stops, for launchd to start the new one`, and launchd starts the new copy.
