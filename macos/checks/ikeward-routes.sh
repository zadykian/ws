# shellcheck shell=bash
# ikeward.sh's readers of the routes and the yield, which it sources: what carries a network, its
# floor, and the networks that the daemons yield. They change nothing.

# run holds the daemons' states and the yield. Tests move it.
run=${WS_RUN:-/var/run}
yield_file=$run/ws-tunnel.yield

# daemon_ifaces prints the utun of each tunnel daemon whose state names one.
daemon_ifaces() {
    awk -F= '$1 == "interface" && $2 != "" { print $2 }' "$run"/ws-tunnel.*.state 2>/dev/null
}

# iface_of NETWORK prints the interface that carries the network's first host, the address after
# its own, whose odd last byte no class reads as a network. With no mask, route answers with the
# narrowest route that holds it: while on, ikeward's grant, or its halves over the floor.
iface_of() {
    local a=${1%/*}
    route -n get -inet "${a%.*}.$((${a##*.} + 1))" 2>&1 | awk '$1 == "interface:" { print $2 }'
}

# routed_by_daemon NETWORK succeeds where a tunnel daemon's utun carries the network.
routed_by_daemon() {
    local iface
    iface=$(iface_of "$1")
    if [ -n "$iface" ] && daemon_ifaces | grep -qxF "$iface"; then return 0; fi
    echo "$1's first host goes through '${iface:-no interface}', not a tunnel daemon's utun"
    return 1
}

# routed_by_ikeward NETWORK succeeds where a utun that no daemon owns carries the network.
routed_by_ikeward() {
    local iface
    iface=$(iface_of "$1")
    case $iface in
    utun*) ;;
    *)
        echo "$1's first host goes through '${iface:-no interface}', not a utun"
        return 1
        ;;
    esac
    if daemon_ifaces | grep -qxF "$iface"; then
        echo "$1's first host goes through a daemon's $iface, not ikeward's"
        return 1
    fi
}

# floor_stands NETWORK succeeds where the network's own route is a reject, its floor. With a mask,
# route answers with that prefix's own route, or with the default route where it has none.
floor_stands() {
    route -n get -inet "$1" 2>&1 | grep -Eq '^ *flags: <(.*,)?REJECT[,>]' && return 0
    echo "$1's own route is no reject: no floor stands there"
    return 1
}

# yield_holds NETWORK... succeeds where the yield file names each network.
yield_holds() {
    local net
    for net; do
        grep -qxF "$net" "$yield_file" 2>/dev/null || {
            echo "$yield_file does not name $net"
            return 1
        }
    done
}

# yield_gone succeeds where the yield file is missing or empty.
yield_gone() {
    [ ! -s "$yield_file" ] || {
        echo "$yield_file names $(tr '\n' ' ' <"$yield_file")"
        return 1
    }
}
