# shellcheck shell=bash disable=SC2154 # checks-test.sh sets tmp and dir.
# The cases of forks-life.sh. checks-test.sh sources the file after forks-cases.sh, whose lists it
# reads, with expect, the stand-ins and the wrappers.

# forks-life.sh: a fork's marker file and ws.
MARKER=ws-check-24-run expect "a fork that holds its marker" ok life marker_is g1-1 ws-check-24-run
MARKER=other expect "a fork that holds another marker" fail life marker_is g1-1 ws-check-24-run
FORK_SHA=abc expect "a fork that holds the host's ws" ok life same_ws g1-1
FORK_SHA=def expect "a fork that holds another ws" fail life same_ws g1-1
mkdir "$tmp/state"
echo abc >"$tmp/state/24-sha"
echo aaa >"$tmp/state/24-run"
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
expect "a pass of waits" ok life waits 1 true
expect "no check and no step" fail life main
expect "a check that does not exist" fail life main 25 verify
expect "check 24 with check 27's step" ok life refused 2 main 24 run guest=g1 label=s1
expect "check 27 with a step of 24" ok life refused 2 main 27 prepare guest=g1
expect "a prepare with no guest" fail life main 24 prepare
# The forks that check 24's prepare makes, on a host that lists them.
made_out=$(printf '%s\n' "$guests_out" 'g1-1  g1  ws-check-24-run  running  /root' 'g1-2  g1  ws-check-24-stop  stopped  -')
# A prepare that fails partway keeps the labels of what it made, which clean then removes.
refused_stop() {
    rm -f "$state/24"
    # shellcheck disable=SC2329 # make_pair calls it
    forkrun() { [ "$3" != ws-check-24-stop ]; }
    (main 24 prepare guest=g1)
    main 24 clean && [ ! -e "$state/24" ]
}
WS_OUT=$made_out expect "a clean after a prepare whose stopped fork was refused" ok life refused_stop
REENTERED='"ws-check-27"' expect "a pane that Rex entered" ok life reentered g1 ws-check-27
REENTERED='""' expect "no pane that Rex entered" fail life reentered g1 ws-check-27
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
GRACE=1 WS_OUT=$forks_out expect "a fork that the guard kept" ok life kept g1 ws-check-19-f1
GRACE=1 WS_OUT=$forks_out expect "a fork that the pane removed" fail life kept g1 ws-check-19-f9
expect "check 27 with no label" fail life main 27 run guest=g1
