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
printf '%s\n' g1 ws-check-23-run ws-check-23-stop >"$tmp/state/23"
echo abc >"$tmp/state/24-sha"
echo aaa >"$tmp/state/24-run"
state_is() { check_no=23 prepared && [ "$g $run $stop" = "g1 ws-check-23-run ws-check-23-stop" ]; }
expect "the state that a prepare kept" ok life state_is
expect "no state of the check" fail life prepared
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
expect "a prepare with no guest" fail life main 23 prepare
expect "the same on forks-life.sh" ok life no_guest 23 prepare guest=g1
