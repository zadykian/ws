#!/bin/bash
# The real machine's checks of forks over a host's reboot and a host's ws update, run as root on
# the host (ubuntu/checks/forks.md) as
#
#   forks-life.sh CHECK STEP [guest=NAME] [label=LABEL] [wait=SECONDS]
#
# Checks 23 and 24 take two runs, with a step by hand between them. STEP prepare makes a running
# fork and a stopped one of the guest. For 23 it also makes two forked sessions of the guest's Rex
# and a fork of a fork. It keeps their names in /var/tmp/ws-forks-check. Then the host reboots (23),
# or runs ws update and ws ubuntu host setup (24). STEP verify reads the names and checks. STEP
# clean removes the forks that the checks made, and the state. The script prints a line a check,
# ok, FAIL or info, and exits 1 where any fails. No trap removes the forks, which the step by hand
# needs.
#
# Check 27 is one run, STEP run with guest and label. A session of Rex's app forked a claude, in a
# directory whose repository holds a commit of the fork's. The run ends that claude, and the guard
# keeps the fork. It waits for the fork's idle stop and has the guest's Rex enter the pane again.
# Then it finds the fork up with a claude that resumes the record's conversation.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
state=/var/tmp/ws-forks-check
guest=''
check_no=''
step=''
marker=/root/ws-check-marker
label=''
wait=900

# shellcheck source=ubuntu/checks/forks-lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/forks-lib.sh"
# shellcheck source=ubuntu/checks/forks-rex.sh
. "$(dirname "${BASH_SOURCE[0]}")/forks-rex.sh"

# marker_is succeeds where the fork's file of the checks holds the label.
marker_is() { [ "$(incus exec "$1" -- cat "$marker" 2>/dev/null)" = "$2" ]; }

# shown_in succeeds where the guest shows the fork's /root at /forks/NAME with the label's file.
shown_in() { [ "$(incus exec "$1" -- cat "/forks/$2$marker" 2>/dev/null)" = "$3" ]; }

# unmounted succeeds where the host shows no mount at the fork's directory in its ancestors' view.
unmounted() { ! findmnt -n "/var/lib/ws/forks/$1" >/dev/null 2>&1; }

# in_sets succeeds where owned4, the host's set of the guests' sources, holds the fork's address.
# Where the fork's NIC holds the VPN's ACL, vpn4 holds it too.
in_sets() {
    local addr
    addr=$(incus config device get "$1" eth0 ipv4.address)
    if [ -z "$addr" ] || ! nft list set bridge ws_sources owned4 | grep -qwF "$addr"; then
        echo "owned4 holds no address of $1"
        return 1
    fi
    case $(incus config device get "$1" eth0 security.acls) in
    *ws-egress-vpn*)
        nft list set ip ws_guest_out vpn4 | grep -qwF "$addr" || {
            echo "vpn4 holds no $addr of $1"
            return 1
        }
        ;;
    esac
}

# host_sha and fork_sha print the SHA-256 of ws on the host and in the fork.
host_sha() { sha256sum /usr/local/bin/ws | cut -d' ' -f1; }
fork_sha() { incus exec "$1" -- sha256sum /usr/local/bin/ws | cut -d' ' -f1; }

# same_ws succeeds where the fork holds the host's ws.
same_ws() { [ "$(fork_sha "$1")" = "$(host_sha)" ]; }

# differs succeeds where the file holds a value and VALUE is another. An empty one, as a failed
# read leaves, shows no change.
differs() {
    local was
    was=$(cat "$1" 2>/dev/null)
    [ -n "$was" ] && [ -n "$2" ] && [ "$was" != "$2" ] || {
        echo "saved '$was', now '$2'"
        return 1
    }
}

# ws_changed succeeds where the host's ws is no longer the one that the prepare saw.
ws_changed() { differs "$state/24-sha" "$(host_sha)"; }

# forks_run prints the invocation of ws-forks.service, which a start of the service changes.
forks_run() { systemctl show -p InvocationID --value ws-forks.service; }

# service_restarted succeeds where the service started since the prepare.
service_restarted() { differs "$state/24-run" "$(forks_run)"; }

# make_pair makes the guest's running fork of the label RUN and its stopped fork of the label
# STOP, each with the marker file. It keeps the guest and the labels in the state file first, so
# that clean removes what a prepare that failed partway made.
make_pair() {
    local g=$1 run=$2 stop=$3
    # shellcheck disable=SC2016 # the fork's shell expands them
    mkdir -p "$state" && printf '%s\n' "$g" "$run" "$stop" >"$state/$check_no" &&
        forkrun 900 "$g" "$run" sh -c 'echo "$1" >"$2"' sh "$run" "$marker" &&
        forkrun 900 "$g" "$stop" sh -c 'echo "$1" >"$2"' sh "$stop" "$marker" &&
        "$ws" ubuntu host forks stop "$(name_of "$g" "$stop")"
}

# make_sessions makes two forked sessions of the guest's Rex, each with its claude recorded, and a
# fork of its fork of the label RUN. It appends each label to the state file as it makes it.
make_sessions() {
    local g=$1 run=$2 nest=$3 first second
    first=$(session "$g") && echo "$first" >>"$state/$check_no" && sleep 2 &&
        second=$(session "$g") && printf '%s\n' "$second" "$nest" >>"$state/$check_no" || return 1
    waits 900 listed_as "$g" "$first" running && waits 900 listed_as "$g" "$second" running &&
        waits 180 recorded_in "$(name_of "$g" "$first")" && waits 180 recorded_in "$(name_of "$g" "$second")" &&
        forkrun 900 "$g" "$run" "$ws" ubuntu guest fork run --name "$nest" -- true
}

# prepared reads the state file into g, run, stop, and for 23 the two sessions' labels, first and
# second, and nest. It fails where the file lacks any of the first three: check 24 keeps no more.
prepared() {
    local lines=()
    [ ! -s "$state/$check_no" ] || mapfile -t lines <"$state/$check_no"
    g=${lines[0]:-} run=${lines[1]:-} stop=${lines[2]:-}
    first=${lines[3]:-} second=${lines[4]:-} nest=${lines[5]:-}
    [ -n "$g" ] && [ -n "$run" ] && [ -n "$stop" ] || {
        fail "$check_no a prepare ran" "no guest and labels in $state/$check_no: run STEP prepare first"
        return 1
    }
}

# clean_sessions kills each session of check 23 that the state names and removes its fork, whose
# label starts with no ws-check-. Check 24 made none.
clean_sessions() {
    local l
    for l in "${@:2}"; do
        [ -n "$l" ] || continue
        rex_in "$1" kill "$l" >/dev/null 2>&1 || true
        incus exec "$1" -- "$ws" ubuntu guest fork remove --force --tree "$l" >/dev/null 2>&1 || true
    done
}

prepare() {
    local run=ws-check-$check_no-run stop=ws-check-$check_no-stop
    [ -n "$guest" ] || {
        echo "STEP prepare needs guest=NAME" >&2
        return 2
    }
    begin "$guest" || return
    make_pair "$guest" "$run" "$stop" || {
        fail "$check_no the pair is made" "a fork was refused or its stop failed"
        return
    }
    check "$check_no the host lists $run running" listed_as "$guest" "$run" running
    check "$check_no the host lists $stop stopped" listed_as "$guest" "$stop" stopped
    check "$check_no the running fork holds the marker" marker_is "$(name_of "$guest" "$run")" "$run"
    if [ "$check_no" = 23 ]; then
        make_sessions "$guest" "$run" ws-check-23-n || {
            fail "23 the sessions are made" "a forked session of $guest's Rex, its record or the nested fork failed: run claude in /root once, to trust it"
            return
        }
        check "23 the nested fork runs" listed_as "$(name_of "$guest" "$run")" ws-check-23-n running
        return 0
    fi
    host_sha >"$state/24-sha"
    forks_run >"$state/24-run"
    check "24 the running fork holds the host's ws before the update" same_ws "$(name_of "$guest" "$run")"
}

# sessions_back checks the two forked sessions and the fork of a fork after the reboot. Their forks
# run and sit in the sets, and Rex lists both actions and both sessions. One press of
# ws_reenter_forks enters both panes, each fork's claude resumes its record, and a second press
# enters none.
sessions_back() {
    local g=$1 r=$2 first=$3 second=$4 nest=$5 f l n
    for l in "$first" "$second"; do
        check "23 the host lists $l running" waits 180 listed_as "$g" "$l" running
        f=$(name_of "$g" "$l")
        check "23 the sets hold the address of $f" in_sets "$f"
    done
    n=$(name_of "$r" "$nest")
    check "23 the fork $nest of $r runs" listed_as "$r" "$nest" running
    check "23 the sets hold the address of $n" in_sets "$n"
    check "23 Rex lists both actions" rex_says "$g" actions ws_forked_claude ws_reenter_forks
    check "23 Rex lists both sessions" waits 120 rex_says "$g" ls "$first" "$second"
    check "23 one press enters both panes" reentered "$g" "$first" "$second"
    for l in "$first" "$second"; do
        check "23 the claude of $l resumes its record" waits 180 resumed "$(name_of "$g" "$l")"
    done
    check "23 a second press enters no pane" press_none "$g"
}

check23() {
    local g run stop r s first second nest
    prepared || return
    info "the host is up: $(uptime -s)"
    check "23 ws-forks.service is active" systemctl is-active --quiet ws-forks.service
    check "23 the running fork returns" waits 180 listed_as "$g" "$run" running
    check "23 the stopped fork stays stopped" listed_as "$g" "$stop" stopped
    r=$(name_of "$g" "$run")
    s=$(name_of "$g" "$stop")
    [ -n "$r" ] && [ -n "$s" ] || {
        fail "23 the host lists both forks" "run '$r', stop '$s'"
        return
    }
    check "23 $r holds its own name as its mark" marked "$r"
    check "23 $r holds its marker file" waits 60 marker_is "$r" "$run"
    check "23 $r's Rex socket is inactive" rex_idle "$r"
    check "23 the sets hold the address of $r" in_sets "$r"
    check "23 $g shows the root of $r at /forks/$r" shown_in "$g" "$r" "$run"
    check "23 the host shows no mount at the directory of $r" unmounted "$r"
    check "23 the host starts $s" "$ws" ubuntu host forks start "$s"
    check "23 $s holds its marker file" marker_is "$s" "$stop"
    check "23 the sets hold the address of $s" in_sets "$s"
    check "23 $g shows the root of $s at /forks/$s" shown_in "$g" "$s" "$stop"
    sessions_back "$g" "$r" "$first" "$second" "$nest"
}

check24() {
    local g run stop r s
    prepared || return
    r=$(name_of "$g" "$run")
    s=$(name_of "$g" "$stop")
    [ -n "$r" ] && [ -n "$s" ] || {
        fail "24 the host lists both forks" "run '$r', stop '$s'"
        return
    }
    check "24 the host's ws changed since the prepare" ws_changed
    check "24 ws-forks.service started since the prepare" service_restarted
    check "24 the running fork $r takes the host's ws" waits 180 same_ws "$r"
    check "24 the stopped fork $s stays stopped" listed_as "$g" "$stop" stopped
    check "24 the host starts $s" "$ws" ubuntu host forks start "$s"
    check "24 $s holds the host's ws" waits 60 same_ws "$s"
}

check27() {
    local n
    [ -n "$guest" ] && [ -n "$label" ] || {
        echo "check 27 needs guest=NAME label=LABEL" >&2
        return 2
    }
    begin "$guest" || return
    n=$(name_of "$guest" "$label")
    [ -n "$n" ] || {
        fail "27 the host lists a fork of $label" "none: open a forked session of $guest first"
        return
    }
    check "27 a claude runs in $n" claude_runs "$n"
    check "27 the record of a conversation names $n" recorded_in "$n"
    check "27 the claude of $n ends on SIGTERM" claude_ended "$n"
    check "27 the guard keeps $n" kept "$guest" "$label"
    info "$n waits for its idle stop: up to $wait seconds"
    check "27 the idle sweep stops $n" waits "$wait" listed_as "$guest" "$label" stopped
    check "27 the guest's Rex enters the pane of $label" reentered "$guest" "$label"
    check "27 the host lists $label running" waits 120 listed_as "$guest" "$label" running
    check "27 the claude of $n resumes its record" waits 120 resumed "$n"
}

main() {
    local arg usage='usage: forks-life.sh 23|24 prepare|verify|clean | 27 run guest=NAME label=LABEL'
    for arg in "$@"; do
        case $arg in
        23 | 24 | 27) check_no=$arg ;;
        prepare | verify | clean | run) step=$arg ;;
        label=*) label=${arg#*=} ;;
        wait=*) wait=${arg#*=} ;;
        guest=*) guest=${arg#*=} ;;
        *)
            echo "$usage" >&2
            return 2
            ;;
        esac
    done
    # The two are parsed apart, so a step of another check is refused here.
    [[ $check_no-$step =~ ^(2[34]-(prepare|verify|clean)|27-run)$ ]] || {
        echo "$usage" >&2
        return 2
    }
    case $step in
    prepare) prepare || return ;;
    verify) check"$check_no" ;;
    run) check27 || return ;;
    clean)
        prepared || return
        clean_sessions "$g" "$first" "$second"
        sweep "$g" "ws-check-$check_no-"
        rm -f "$state/$check_no" "$state/$check_no-sha" "$state/$check_no-run"
        ;;
    esac
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
