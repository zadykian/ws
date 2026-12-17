# shellcheck shell=bash disable=SC2154 # checks-test.sh sets tmp and dir.
# The cases of forks.sh, reach.sh's check 20 and registry-probes.sh. checks-test.sh sources the
# file, with expect, the stand-ins and the wrappers.

bounds_is() { [ "$(bounds_of "$1")" = "$2" ]; }
expect "the bounds of the service's line" ok forks bounds_is \
    "the fork service listens at 3 sockets, and holds running 16, total 17, depth 2" "16 17 2"
expect "a line with no bounds" fail forks bounds_of "nothing to say"

# The host's list: name, parent, label, state and first directory.
forks_out=$(printf '%s\n' 'g1-1  g1  ws-check-19-f1  running  /root' 'g1-2  g1  ws-check-19-f2  stopped  -')
guests_out=$(printf 'g1\t10.99.0.10\tRUNNING')
# Beside check 19's: a fork below one of them, a fork that forks-life.sh keeps, and another guest's.
mixed_out=$(printf '%s\n' "$forks_out" 'g1-4  g1-1  ws-check-19-d2  running  /root' \
    'g1-3  g1  ws-check-24-run  running  /root' 'g2-1  g2  ws-check-19-f1  running  /root')
WS_OUT=$forks_out expect "a label that the host's list holds" ok forks listed_as g1 ws-check-19-f1 running
WS_OUT=$forks_out expect "a label that the list lacks" fail forks listed_as g1 ws-check-19-f9 running
WS_OUT=$forks_out expect "a label in another state" fail forks listed_as g1 ws-check-19-f2 running
WS_OUT=$guests_out expect "a guest that the host lists" ok forks begin g1
WS_OUT=$guests_out expect "a guest that it does not list" fail forks begin g2

labels_are() { [ "$(labels_of "${@:2}" | tr '\n' ' ')" = "$1" ]; }
WS_OUT=$mixed_out expect "the labels of check 19 alone" ok forks labels_are 'ws-check-19-f1 ws-check-19-f2 ' g1 ws-check-19-
WS_OUT=$forks_out expect "the labels of one check" ok forks labels_are 'ws-check-19-f2 ' g1 ws-check-19-f2
WS_OUT=$forks_out expect "the labels of another check" ok forks labels_are '' g1 ws-check-24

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
# shellcheck disable=SC2329 # nest19 calls nested
nest_says() {
    nested() { [ "$2" = ws-check-19-f1 ] && return 77; }
    [ "$(nest19 g1 | head -n 1)" = "$1" ]
}
WS_OUT=$forks_out expect "a nest in a running fork of check 19" ok forks nest_says 'ok   19 a fork below depth exits 77'
WS_OUT='' expect "a nest with no fork of check 19 to nest in" ok forks nest_says \
    'FAIL 19 a fork below depth exits 77: no fork of the check runs to nest in'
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
    local out
    out=$(main 26 guest=g1 "count=$1" 2>&1 >/dev/null)
    [[ $out == *"N a number above 0"* ]]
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

# fork20 runs a function of check 20 with the stand-in ws and an incus that logs each removal of a
# fork to removed.
# shellcheck disable=SC2034,SC2329 # reach.sh reads the values and calls the functions
fork20() {
    ws=$tmp/bin/ws
    incus() {
        case "$*" in
        *" fork remove "*) echo "$2 ${*: -1}" >>"$tmp/removed" ;;
        *) command incus "$@" ;;
        esac
    }
    "$@"
}
# shellcheck disable=SC2034,SC2329 # reach.sh reads the values and calls the functions
swept20() {
    named=(lab build)
    fork_checks() { :; }
    check20
}
WS_OUT=$(printf '%s\t%s\t%s\trunning\t/root\n' lab-1 lab ws-check-20-first build-1 build ws-check-20-second \
    lab-2 lab ws-check-24-run) reach fork20 swept20 >/dev/null 2>&1
expect "check 20 removes its two forks as it exits, and no other check's" ok \
    test "$(cat "$tmp/removed" 2>/dev/null)" = "$(printf 'lab ws-check-20-first\nbuild ws-check-20-second')"

# A mirror's counters hold the hits of the manifests and of the blobs.
hits_are() { [ "$(hits_in "$1")" = "$2" ]; }
expect "the hits of a mirror's counters" ok probes hits_are '{"proxy":{"blobs":{"Requests":9,"Hits":3},"manifests":{"hits": 4}}}' 7
expect "counters of no hit" ok probes hits_are '{"proxy":{"blobs":{"Requests":9,"Hits":0}}}' 0
expect "no counters" ok probes hits_are '' 0
