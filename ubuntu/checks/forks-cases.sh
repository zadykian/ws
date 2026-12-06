# shellcheck shell=bash disable=SC2154 # checks-test.sh sets tmp and dir.
# The cases of forks.sh, reach.sh's check 20, forks-life.sh and mirrors.sh. checks-test.sh sources the file, with expect, the stand-ins and the wrappers.

bounds_is() { [ "$(bounds_of "$1")" = "$2" ]; }
expect "the bounds of the service's line" ok forks bounds_is \
    "the fork service listens at 3 sockets, and holds running 16, total 17, depth 2" "16 17 2"
expect "a line with no bounds" fail forks bounds_of "nothing to say"

# The host's list: name, parent, label, state and first directory.
forks_out=$(printf '%s\n' 'g1-1  g1  ws-check-19-1  running  /root' 'g1-2  g1  ws-check-19-2  stopped  -')
guests_out=$(printf 'g1\t10.100.0.10\tRUNNING')
WS_OUT=$forks_out expect "a label that the host's list holds" ok forks listed_as g1 ws-check-19-1 running
WS_OUT=$forks_out expect "a label that the list lacks" fail forks listed_as g1 ws-check-19-9 running
WS_OUT=$forks_out expect "a label in another state" fail forks listed_as g1 ws-check-19-2 running
WS_OUT=$guests_out expect "a guest that the host lists" ok forks begin g1
WS_OUT=$guests_out expect "a guest that it does not list" fail forks begin g2

labels_are() { [ "$(labels_of "${@:2}" | tr '\n' ' ')" = "$1" ]; }
WS_OUT=$forks_out expect "the labels of these checks" ok forks labels_are 'ws-check-19-1 ws-check-19-2 ' g1
WS_OUT=$forks_out expect "the labels of one check" ok forks labels_are 'ws-check-19-2 ' g1 ws-check-19-2
WS_OUT=$forks_out expect "the labels of another check" ok forks labels_are '' g1 ws-check-23

expect "a create refused at running" ok forks refused 75 sh -c 'exit 75'
expect "a create that passed" fail forks refused 75 true
expect "a refusal of another code" fail forks refused 75 sh -c 'exit 3'
expect "memory above a tenth" ok forks memory_ok 1000 101
expect "memory below a tenth" fail forks memory_ok 1000 99
# running_label takes the Nth running fork of check 19, whatever the number of its label.
label_is() { [ "$(running_label g1 "$1")" = "$2" ]; }
WS_OUT=$forks_out expect "the first running fork of the checks" ok forks label_is 1 ws-check-19-1
WS_OUT=$forks_out expect "no second running fork" ok forks label_is 2 ''
# oldest_went reads the births that were saved: the first line is the oldest fork.
printf '%s\n' '2026-12-06T10:00:00Z g1-2' '2026-12-06T10:00:00Z g1-3' >"$tmp/born"
WS_OUT=$(printf '%s\n' 'g1-3  g1  ws-check-19-3  running  /root') expect "the oldest fork that went" ok forks oldest_went "$tmp/born"
WS_OUT=$(printf '%s\n' 'g1-2  g1  ws-check-19-2  running  /root') expect "a younger fork that went" fail forks oldest_went "$tmp/born"
WS_OUT=$(printf '%s\n' 'g1-2  g1  ws-check-19-2  running  /root' 'g1-3  g1  ws-check-19-3  running  /root') expect "no fork that went" fail forks oldest_went "$tmp/born"
WS_OUT='' expect "both forks that went" fail forks oldest_went "$tmp/born"
expect "forks within total" ok forks within 17 17
expect "forks beyond total" fail forks within 17 18

expect "a write that the pool refused" ok forks pool_refused "dd: error writing '/root/fill-3': No space left on device"
expect "a write that its quota refused" fail forks pool_refused "dd: error writing '/root/fill-3': Disk quota exceeded"
expect "no write that failed" fail forks pool_refused ""

MARK=g1-1 expect "a fork that holds its mark" ok forks marked g1-1
MARK=g1 expect "a fork whose mark names its parent" fail forks marked g1-1
expect "the same on forks.sh" ok forks no_guest 19

# vpn4 lists the addresses of the VPN's guests and of their forks.
cat >"$tmp/vpn4" <<'SET'
table ip ws_guest_out {
	set vpn4 {
		type ipv4_addr
		elements = { 10.100.0.10, 10.100.0.230,
			     10.100.0.231 }
	}
}
SET
export NFT_SET=$tmp/vpn4
expect "an address in vpn4" ok reach in_vpn4 10.100.0.230
expect "the last address of vpn4" ok reach in_vpn4 10.100.0.231
expect "an address that vpn4 lacks" fail reach in_vpn4 10.100.0.23
expect "an address that vpn4 still holds, as absent" fail reach absent_from_vpn4 10.100.0.10
expect "an address that vpn4 lacks, as absent" ok reach absent_from_vpn4 10.100.0.99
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

# forks-life.sh: a fork's marker file and ws, and the host's owned4 set.
MARKER=ws-check-23-run expect "a fork that holds its marker" ok life marker_is g1-1 ws-check-23-run
MARKER=other expect "a fork that holds another marker" fail life marker_is g1-1 ws-check-23-run
MARKER=ws-check-23-run expect "a guest that shows the fork's root" ok life shown_in g1 g1-1 ws-check-23-run
expect "a guest that shows no root" fail life shown_in g1 g1-1 ws-check-23-run
expect "a directory with no mount" ok life unmounted g1-1
FORK_SHA=abc expect "a fork that holds the host's ws" ok life same_ws g1-1
FORK_SHA=def expect "a fork that holds another ws" fail life same_ws g1-1
mkdir "$tmp/state"
printf '%s\n' g1 ws-check-23-run ws-check-23-stop s261206143015 s261206143017 ws-check-23-n >"$tmp/state/23"
echo abc >"$tmp/state/24-sha"
echo aaa >"$tmp/state/24-run"
state_is() {
    check_no=23 prepared && [ "$g $run $stop $first $second $nest" = "g1 ws-check-23-run ws-check-23-stop s261206143015 s261206143017 ws-check-23-n" ]
}
expect "the state that a prepare kept" ok life state_is
expect "no state of the check" fail life prepared
changed_to() {
    # shellcheck disable=SC2329 # ws_changed calls it
    host_sha() { echo "$1"; }
    ws_changed
}
expect "a host's ws that is the saved one" fail life ws_changed
expect "a service that never restarted" fail life service_restarted
FORKS_RUN=bbb expect "a service that restarted" ok life service_restarted
expect "a host's ws that changed" ok life changed_to def
ADDR=10.100.0.230 expect "an address that owned4 holds" ok life in_sets g1-1
ADDR=10.100.0.23 expect "an address that owned4 lacks" fail life in_sets g1-1
expect "a fork with no address" fail life in_sets g1-1
ADDR=10.100.0.230 ACLS=ws-egress-vpn,ws-ingress expect "a VPN fork that vpn4 holds" ok life in_sets g1-1
ADDR=10.100.0.23 ACLS=ws-egress-vpn,ws-ingress expect "a VPN fork that vpn4 lacks" fail life in_sets g1-1
expect "a pass of waits" ok life waits 1 true
expect "no check and no step" fail life main
expect "a check that does not exist" fail life main 25 verify
expect "a prepare with no guest" fail life main 23 prepare
expect "the same on forks-life.sh" ok life no_guest 23 prepare guest=g1
REENTERED='"ws-check-27"' expect "a pane that Rex entered" ok life reentered g1 ws-check-27
REENTERED='""' expect "no pane that Rex entered" fail life reentered g1 ws-check-27
REENTERED='"s261206143015 s261206143017"' expect "both panes that Rex entered" ok life reentered g1 s261206143015 s261206143017
REENTERED='"s261206143015"' expect "one of two panes that Rex entered" fail life reentered g1 s261206143015 s261206143017
REENTERED='""' expect "a press that entered none" ok life press_none g1
REENTERED='"s261206143015"' expect "a press that entered a pane" fail life press_none g1
session_is() { [ "$(session "$1")" = "$2" ]; }
SESSION='"s261206143015"' expect "a session that Rex made" ok life session_is g1 s261206143015
expect "no session that Rex made" fail life session_is g1 s261206143015
REX_OUT=$(printf '%s\n' ws_forked_claude ws_reenter_forks) expect "the actions that Rex lists" ok life rex_says g1 actions ws_forked_claude ws_reenter_forks
REX_OUT=ws_forked_claude expect "an action that Rex lacks" fail life rex_says g1 actions ws_forked_claude ws_reenter_forks
CLAUDE=0 expect "a fork that runs a claude" ok life claude_runs g1-1
CLAUDE=0 RECORD_ID=7f2a expect "a claude that resumes the record's id" ok life resumed g1-1
CLAUDE=0 expect "a claude beside a record of no id" fail life resumed g1-1
RECORD_ID=7f2a expect "a record with no claude" fail life resumed g1-1
GRACE=1 expect "a claude that ends" ok life claude_ended g1-1
GRACE=1 CLAUDE_FOR=1 CLAUDE_COUNT=$tmp/pgrep expect "a claude that runs at the first probe and ends after" ok life claude_ended g1-1
rm -f "$tmp/pgrep"
GRACE=1 CLAUDE=0 expect "a claude that never ends" fail life claude_ended g1-1
GRACE=1 WS_OUT=$forks_out expect "a fork that the guard kept" ok life kept g1 ws-check-19-1
GRACE=1 WS_OUT=$forks_out expect "a fork that the pane removed" fail life kept g1 ws-check-19-9
expect "a fork that runs no claude" fail life claude_runs g1-1
HELD=0 expect "a fork that holds its record" ok life recorded_in g1-1
expect "a fork that holds none" fail life recorded_in g1-1
expect "check 27 with no label" fail life main 27 run guest=g1
expect "check 27 with the host listing no guest" ok life no_guest 27 run guest=g1 label=s1
