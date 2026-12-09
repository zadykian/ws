# shellcheck shell=bash disable=SC2154 # checks-test.sh sets tmp and dir.
# The cases of forks-life.sh. checks-test.sh sources the file after forks-cases.sh, whose lists and
# sets it reads, with expect, the stand-ins and the wrappers.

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
printf '%s\n' g1 ws-check-24-run ws-check-24-stop >"$tmp/state/24"
state_24_is() { check_no=24 prepared && [ "$g $run $stop" = "g1 ws-check-24-run ws-check-24-stop" ]; }
expect "the three lines that check 24's prepare kept" ok life state_24_is
expect "a verify of check 24 whose forks are gone" fail life main 24 verify
changed_to() {
    local now=$1
    # shellcheck disable=SC2329 # ws_changed calls it
    host_sha() { echo "$now"; }
    ws_changed
}
expect "a host's ws that is the saved one" fail life ws_changed
expect "a service that never restarted" fail life service_restarted
FORKS_RUN=bbb expect "a service that restarted" ok life service_restarted
expect "a host's ws that changed" ok life changed_to def
expect "a host's ws with no sum" fail life changed_to ''
unsaved() {
    # shellcheck disable=SC2034 # the probes read state
    state=$tmp/none
    "$@"
}
expect "a ws with no saved sum" fail life unsaved ws_changed
expect "a service with no saved invocation" fail life unsaved service_restarted
# owned4 holds each guest's and running fork's address with its port: vpn4 lacks 10.100.0.240.
cat >"$tmp/sets/bridge-ws_sources-owned4" <<'SET'
table bridge ws_sources {
	set owned4 {
		type ipv4_addr . ifname
		elements = { 10.100.0.10 . "veth3f1c9a2e", 10.100.0.230 . "veth8b04d7c1",
			     10.100.0.240 . "veth5a6e2b90" }
	}
}
SET
ADDR=10.100.0.230 expect "an address that owned4 holds" ok life in_sets g1-1
ADDR=10.100.0.23 expect "an address that owned4 lacks" fail life in_sets g1-1
expect "a fork with no address" fail life in_sets g1-1
ADDR=10.100.0.230 ACLS=ws-egress-vpn,ws-ingress expect "a VPN fork that vpn4 holds" ok life in_sets g1-1
ADDR=10.100.0.240 ACLS=ws-egress-vpn,ws-ingress expect "a VPN fork that owned4 holds and vpn4 lacks" fail life in_sets g1-1
expect "a pass of waits" ok life waits 1 true
expect "no check and no step" fail life main
expect "a check that does not exist" fail life main 25 verify
expect "check 23 with check 27's step" ok life refused 2 main 23 run guest=g1 label=s1
expect "check 27 with a step of 23 and 24" ok life refused 2 main 27 prepare guest=g1
expect "a prepare with no guest" fail life main 23 prepare
expect "the same on forks-life.sh" ok life no_guest 23 prepare guest=g1
# Check 23's prepare, on a host that lists the forks it makes. The nested fork's run takes the
# running fork by its label, as a create refuses a fork's name.
prepared_23() {
    # shellcheck disable=SC2329 # make_sessions calls it
    sleep() { :; }
    main 23 prepare guest=g1
}
made_out=$(printf '%s\n' "$guests_out" 'g1-1  g1  ws-check-23-run  running  /root' 'g1-2  g1  ws-check-23-stop  stopped  -' \
    'g1-3  g1  s1  running  /root' 'g1-4  g1-1  ws-check-23-n  running  /root')
# Both sessions are s1, whose fork g1-3 holds its record.
mkdir "$tmp/records-23"
printf '{"fork":"g1-3","dir":"/root","id":"1d6e"}\n' >"$tmp/records-23/a1.json"
WS_OUT=$made_out MARKER=ws-check-23-run SESSION='"s1"' SESSIONS=$tmp/records-23 HELD=0 expect "a prepare of check 23" ok life prepared_23
# A prepare that fails partway keeps the labels of what it made, which clean then removes.
refused_stop() {
    rm -f "$state/23"
    # shellcheck disable=SC2329 # make_pair calls it
    forkrun() { [ "$3" != ws-check-23-stop ]; }
    (main 23 prepare guest=g1)
    main 23 clean && [ ! -e "$state/23" ]
}
WS_OUT=$made_out expect "a clean after a prepare whose stopped fork was refused" ok life refused_stop
# shellcheck disable=SC2329 # main calls the functions that it defines
one_session() {
    rm -f "$state/23" "$tmp/s1" "$tmp/calls"
    sleep() { :; }
    session() { [ ! -e "$tmp/s1" ] && : >"$tmp/s1" && echo s1; }
    (main 23 prepare guest=g1)
    incus() { echo "$*" >>"$tmp/calls"; }
    main 23 clean && grep -q -- "--tree s1" "$tmp/calls"
}
WS_OUT=$made_out MARKER=ws-check-23-run HELD=0 expect "a clean after a prepare whose second session failed" ok life one_session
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
# Two forks' records, the other fork's first, and the processes of a fork's claude. A record ends
# its line, as ws writes it.
mkdir "$tmp/sessions"
printf '{"fork":"g1-2","dir":"/root/ws","id":"9b3c"}\n' >"$tmp/sessions/0c41.json"
printf '{"fork":"g1-1","dir":"/root/ws","id":"7f2a"}\n' >"$tmp/sessions/5e8d.json"
export SESSIONS=$tmp/sessions
echo 'claude --resume 7f2a' >"$tmp/procs-7f2a"
echo 'claude --resume 9b3c' >"$tmp/procs-9b3c"
PROCS=$tmp/procs-7f2a expect "a claude that resumes the fork's own id" ok life resumed g1-1
PROCS=$tmp/procs-7f2a expect "a claude in a fork with no record" fail life resumed g1-3
PROCS=$tmp/procs-9b3c expect "a claude that resumes another fork's id" fail life resumed g1-1
PROCS=/dev/null expect "a record with no claude" fail life resumed g1-1
GRACE=1 expect "a claude that ends" ok life claude_ended g1-1
GRACE=1 CLAUDE_FOR=1 CLAUDE_COUNT=$tmp/pgrep expect "a claude that runs at the first probe and ends after" ok life claude_ended g1-1
rm -f "$tmp/pgrep"
GRACE=1 CLAUDE=0 expect "a claude that never ends" fail life claude_ended g1-1
GRACE=1 WS_OUT=$forks_out expect "a fork that the guard kept" ok life kept g1 ws-check-19-f1
GRACE=1 WS_OUT=$forks_out expect "a fork that the pane removed" fail life kept g1 ws-check-19-f9
expect "a fork that runs no claude" fail life claude_runs g1-1
expect "a fork that holds its record" ok life recorded_in g1-1
expect "a fork that holds none" fail life recorded_in g1-3
expect "check 27 with no label" fail life main 27 run guest=g1
expect "check 27 with the host listing no guest" ok life no_guest 27 run guest=g1 label=s1
