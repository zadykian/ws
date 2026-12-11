# shellcheck shell=bash disable=SC2154 # checks-test.sh sets tmp and dir.
# The cases of forks.sh, reach.sh's check 20 and mirrors.sh. checks-test.sh sources the file, with
# expect, the stand-ins and the wrappers.

bounds_is() { [ "$(bounds_of "$1")" = "$2" ]; }
expect "the bounds of the service's line" ok forks bounds_is \
    "the fork service listens at 3 sockets, and holds running 16, total 17, depth 2" "16 17 2"
expect "a line with no bounds" fail forks bounds_of "nothing to say"

# The host's list: name, parent, label, state and first directory.
forks_out=$(printf '%s\n' 'g1-1  g1  ws-check-19-f1  running  /root' 'g1-2  g1  ws-check-19-f2  stopped  -')
guests_out=$(printf 'g1\t10.100.0.10\tRUNNING')
# Beside check 19's: a fork below one of them, a fork that forks-life.sh keeps, and another guest's.
mixed_out=$(printf '%s\n' "$forks_out" 'g1-4  g1-1  ws-check-19-d2  running  /root' \
    'g1-3  g1  ws-check-23-run  running  /root' 'g2-1  g2  ws-check-19-f1  running  /root')
WS_OUT=$forks_out expect "a label that the host's list holds" ok forks listed_as g1 ws-check-19-f1 running
WS_OUT=$forks_out expect "a label that the list lacks" fail forks listed_as g1 ws-check-19-f9 running
WS_OUT=$forks_out expect "a label in another state" fail forks listed_as g1 ws-check-19-f2 running
WS_OUT=$guests_out expect "a guest that the host lists" ok forks begin g1
WS_OUT=$guests_out expect "a guest that it does not list" fail forks begin g2

labels_are() { [ "$(labels_of "${@:2}" | tr '\n' ' ')" = "$1" ]; }
WS_OUT=$mixed_out expect "the labels of check 19 alone" ok forks labels_are 'ws-check-19-f1 ws-check-19-f2 ' g1 ws-check-19-
WS_OUT=$forks_out expect "the labels of one check" ok forks labels_are 'ws-check-19-f2 ' g1 ws-check-19-f2
WS_OUT=$forks_out expect "the labels of another check" ok forks labels_are '' g1 ws-check-23

expect "a create refused at running" ok forks refused 75 sh -c 'exit 75'
expect "a create that passed" fail forks refused 75 true
expect "a refusal of another code" fail forks refused 75 sh -c 'exit 3'
# shellcheck disable=SC2034 # made and started read work
made_all() { work=$tmp && made g1 ws-check-19 2 && started 1 && started 2; }
expect "the forks that made starts, whose labels the service takes" ok forks made_all
# Check 19 makes no fork beside another guest's, as running and total count every guest's forks.
# shellcheck disable=SC2034 # made reads work
alone_first() {
    work=$(mktemp -d -p "$tmp") && check19 g1
    [ ! -e "$work/make-1.rc" ]
}
WS_OUT=$(printf '%s\n' 'g2-1  g2  mine  running  /root' 'holds running 2, total 3, depth 2') \
    expect "check 19 beside another guest's fork" ok forks alone_first
expect "a host that holds no fork" ok forks alone
WS_EXIT=1 expect "a host whose list fails" fail forks alone
expect "memory above a tenth" ok forks memory_ok 1000 101
expect "memory below a tenth" fail forks memory_ok 1000 99
# running_label takes the Nth running fork of check 19, whatever the number of its label.
label_is() { [ "$(running_label g1 "$1")" = "$2" ]; }
WS_OUT=$forks_out expect "the first running fork of the checks" ok forks label_is 1 ws-check-19-f1
WS_OUT=$forks_out expect "no second running fork" ok forks label_is 2 ''
# oldest_went reads the births that were saved: the first line is the oldest fork.
printf '%s\n' '2026-12-06T10:00:00Z g1-2' '2026-12-06T10:00:00Z g1-3' >"$tmp/born"
WS_OUT=$(printf '%s\n' 'g1-3  g1  ws-check-19-f3  running  /root') expect "the oldest fork that went" ok forks oldest_went "$tmp/born"
WS_OUT=$(printf '%s\n' 'g1-2  g1  ws-check-19-f2  running  /root') expect "a younger fork that went" fail forks oldest_went "$tmp/born"
WS_OUT=$(printf '%s\n' 'g1-2  g1  ws-check-19-f2  running  /root' 'g1-3  g1  ws-check-19-f3  running  /root') expect "no fork that went" fail forks oldest_went "$tmp/born"
WS_OUT='' expect "both forks that went" fail forks oldest_went "$tmp/born"
WS_OUT=$forks_out expect "forks within total" ok forks within 2
WS_OUT=$forks_out expect "forks beyond total" fail forks within 1
# A list that fails is no empty list: each check that reads it fails.
WS_EXIT=1 expect "a stop of the forks where the list fails" fail forks stop_ours g1
WS_EXIT=1 expect "no fork running where the list fails" fail forks none_run g1
WS_EXIT=1 expect "forks within total where the list fails" fail forks within 17
WS_EXIT=1 expect "no fork listed where the list fails" fail forks gone g1 ws-check-19-
expect "no fork of check 19 listed" ok forks gone g1 ws-check-19-
WS_OUT=$forks_out expect "a fork of check 19 listed" fail forks gone g1 ws-check-19-
nest_says() { [ "$(nest19 g1 | head -n 1)" = "$1" ]; }
WS_OUT=$forks_out expect "a nest in a running fork of check 19" ok forks nest_says 'ok   19 a fork of a fork passes'
WS_OUT='' expect "a nest with no fork of check 19 to nest in" ok forks nest_says \
    'FAIL 19 a fork of a fork passes: no fork of the check runs to nest in'
ours_are() { [ "$(ours19 g1 | awk '{ printf "%s ", $1 }')" = "$1" ]; }
WS_OUT=$mixed_out expect "check 19's forks of a guest, and those below them" ok forks ours_are 'g1-1 g1-2 g1-4 '
WS_OUT=$mixed_out expect "a fork of check 19 that runs" fail forks none_run g1
WS_OUT=$(sed '/^g1-[14] /d' <<<"$mixed_out") expect "other checks' forks that run" ok forks none_run g1

expect "a write that the pool refused" ok forks pool_refused "dd: error writing '/root/fill-3': No space left on device"
expect "a write that its quota refused" fail forks pool_refused "dd: error writing '/root/fill-3': Disk quota exceeded"
expect "no write that failed" fail forks pool_refused ""
# A count of no fork would make no fork fill the pool, and check 26 would pass with no write
# refused.
count_refused() {
    local rc=0
    main 26 guest=g1 "count=$1" >/dev/null 2>&1 || rc=$?
    [ "$rc" = 2 ]
}
expect "a count of no fork" ok forks count_refused 0
expect "a count of zeros" ok forks count_refused 00
expect "a count that is no number" ok forks count_refused abc
expect "a count of three forks" fail forks count_refused 3
# shellcheck disable=SC2329 # pool_back calls sleep and zpool
pool_says() {
    sleep() { :; }
    zpool() { echo 1073741824; }
    [ "$(pool_back 10737418240)" = "$1" ]
}
expect "a pool short of its bound" ok forks pool_says 'the pool holds 1073741824 bytes free, below 8589934592'

MARK=g1-1 expect "a fork that holds its mark" ok forks marked g1-1
MARK=g1 expect "a fork whose mark names its parent" fail forks marked g1-1
expect "the same on forks.sh" ok forks no_guest 19

# vpn4 lists the addresses of the VPN's guests and of their forks. nft's stand-in reads a set by
# its family, table and name.
mkdir "$tmp/sets"
cat >"$tmp/sets/ip-ws_guest_out-vpn4" <<'SET'
table ip ws_guest_out {
	set vpn4 {
		type ipv4_addr
		elements = { 10.100.0.10, 10.100.0.230,
			     10.100.0.231 }
	}
}
SET
export NFT_SETS=$tmp/sets
expect "an address in vpn4" ok reach in_vpn4 10.100.0.230
expect "the last address of vpn4" ok reach in_vpn4 10.100.0.231
expect "an address that vpn4 lacks" fail reach in_vpn4 10.100.0.23
expect "an address that vpn4 still holds, as absent" fail reach absent_from_vpn4 10.100.0.10
expect "an address that vpn4 lacks, as absent" ok reach absent_from_vpn4 10.100.0.99

# fork20 runs a function of check 20 with the stand-in ws and an incus that logs each removal of a
# fork to removed. Its exec runs a fork's sh here, and fails where DOWN is set, as on a stopped
# fork. There nc reaches the fork's sshd as SSHD says, and else as NC says.
# shellcheck disable=SC2034,SC2329 # reach.sh reads the values and calls the functions
fork20() {
    ws=$tmp/bin/ws vpn_tcp=10.200.0.5:443
    incus() {
        [ -z "${DOWN:-}" ] || {
            echo "Error: Instance is not running" >&2
            return 1
        }
        case "$*" in
        *" fork remove "*) echo "$2 ${*: -1}" >>"$tmp/removed" ;;
        *"/dev/tcp/127.0.0.1/22"*) return "${SSHD:-0}" ;;
        *"/dev/tcp/"*) return "${NC:-1}" ;;
        *"sh -c "*) shift 5 && bash -c "$@" ;;
        *) command incus "$@" ;;
        esac
    }
    nc() { case "$*" in *" 127.0.0.1 22") return "${SSHD:-0}" ;; *) return "${NC:-1}" ;; esac }
    export -f nc
    "$@"
}
# shellcheck disable=SC2034,SC2329 # reach.sh reads the values and calls the functions
swept20() {
    named=(lab build)
    private_guest() { echo lab; }
    vpn_fork_checks() { :; }
    check20
}
WS_OUT=$(printf '%s\t%s\t%s\trunning\t/root\n' lab-1 lab ws-check-20-vpn build-1 build ws-check-20-other \
    lab-2 lab ws-check-23-run) reach fork20 swept20 >/dev/null 2>&1
expect "check 20 removes its two forks as it exits, and no other check's" ok \
    test "$(cat "$tmp/removed" 2>/dev/null)" = "$(printf 'lab ws-check-20-vpn\nbuild ws-check-20-other')"
ADDR='' reach fork20 vpn_fork_checks lab-1 build-1 >"$tmp/vpn20" 2>&1
expect "a fork's NIC with no address, as in vpn4" fail grep -q '^ok   20 vpn4 holds' "$tmp/vpn20"
expect "a fork that reaches no VPN" ok reach fork20 reaches_none build-1 10.200.0.5:443
DOWN=yes expect "a fork whose exec fails, as one that reaches no VPN" fail reach fork20 reaches_none build-1 10.200.0.5:443
took=(reach fork20 took_over build-1 10.100.0.230 10.200.0.5:443)
expect "a fork that reaches no VPN under a stopped fork's address" ok "${took[@]}"
NC=0 expect "a fork that reaches the VPN under a stopped fork's address" fail "${took[@]}"
DOWN=yes expect "a fork whose exec fails, as one that took an address over" fail "${took[@]}"
NC=1 SSHD=1 expect "a fork whose nc fails each call, as one that took an address over" fail "${took[@]}"
NC=127 SSHD=127 expect "a fork with no nc, as one that took an address over" fail "${took[@]}"
address_is() { [ "$(fork_address "$1")" = "$2" ]; }
ADDR=10.100.0.230 expect "the address of a fork's NIC" ok reach address_is g1-1 10.100.0.230

# A mirror's config names its address, and then its debug server's. Its counters hold the hits of
# the manifests and of the blobs.
cat >"$tmp/mirror.yml" <<'YML'
# Written by github.com/zadykian/ws
version: 0.1
http:
  addr: 127.0.0.1:14401
  debug:
    addr: 127.0.0.1:14501
health:
  storagedriver:
    enabled: true
YML
hits_are() { [ "$(hits_in "$1")" = "$2" ]; }
debug_is() { [ "$(debug_addr "$1")" = "$2" ]; }
expect "the hits of a mirror's counters" ok mirrors hits_are '{"proxy":{"blobs":{"Requests":9,"Hits":3},"manifests":{"hits": 4}}}' 7
expect "counters of no hit" ok mirrors hits_are '{"proxy":{"blobs":{"Requests":9,"Hits":0}}}' 0
expect "no counters" ok mirrors hits_are '' 0
expect "the debug port of a mirror's config" ok mirrors debug_is "$tmp/mirror.yml" 127.0.0.1:14501
expect "a total of some hit" ok mirrors some_hit 7
expect "a total of no hit" fail mirrors some_hit 0
expect "the same on mirrors.sh" ok mirrors no_guest 25
# The stand-in's guest holds any image, as its incus passes a call that it does not know. Check 25
# then stops no mirror, so that its pull and rmi leave the guest's own image alone.
holder_kept() {
    # shellcheck disable=SC2329 # check25 calls it
    counted() { total_hits=1; }
    local out
    out=$(check25 g1)
    [[ $out != *"mirror stops"* ]]
}
expect "check 25 where the guest holds its image" ok mirrors holder_kept
# Two mirrors' configs, of which curl's stand-in answers the first's debug server alone.
mkdir "$tmp/one" "$tmp/two"
cp "$tmp/mirror.yml" "$tmp/one/docker.io.yml"
cp "$tmp/mirror.yml" "$tmp/two/docker.io.yml"
sed 's/14501/14502/' "$tmp/mirror.yml" >"$tmp/two/ghcr.io.yml"
# shellcheck disable=SC2034 # counted reads confs
counted_clean() { confs=$1 && counted && [ "$fails" -eq 0 ] && [ "$total_hits" -eq 3 ]; }
VARS='{"proxy":{"blobs":{"Hits":3}}}' expect "a mirror whose debug server answers" ok mirrors counted_clean "$tmp/one"
VARS='{"proxy":{"blobs":{"Hits":3}}}' expect "a mirror whose debug server does not answer" fail mirrors counted_clean "$tmp/two"
