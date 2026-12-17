#!/bin/bash
# The real machine's checks of forks over a host's ws update, run as root on the host
# (ubuntu/checks/forks.md) as
#
#   forks-life.sh CHECK STEP [guest=NAME] [label=LABEL] [wait=SECONDS]
#
# Check 24 takes two runs, with a step by hand between them. STEP prepare makes a running fork and
# a stopped one of the guest, and keeps their names in /var/tmp/ws-forks-check. Then the host runs
# ws update and ws ubuntu host setup. STEP verify reads the names and checks. STEP clean removes
# the forks that the check made, and the state. The script prints a line a check, ok, FAIL or info,
# and exits 1 where any fails. No trap removes the forks, which the step by hand needs.
#
# Check 27 is one run, STEP run with guest and label. rex do ws_forked_claude in the guest forked a
# claude, in a directory whose repository holds a commit of the fork's. The run ends that claude,
# and the guard keeps the fork. It waits for the fork's idle stop and has the guest's Rex enter the
# pane again. Then it finds the fork up with a claude that resumes the record's conversation.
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
# shellcheck source=ubuntu/checks/ws-sha.sh
. "$(dirname "${BASH_SOURCE[0]}")/ws-sha.sh"
# shellcheck source=ubuntu/checks/forks-rex.sh
. "$(dirname "${BASH_SOURCE[0]}")/forks-rex.sh"

# marker_is succeeds where the fork's file of the checks holds the label.
marker_is() { [ "$(incus exec "$1" -- cat "$marker" 2>/dev/null)" = "$2" ]; }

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

# prepared reads the state file into g, run and stop. It fails where the file lacks any of them.
prepared() {
    local lines=()
    [ ! -s "$state/$check_no" ] || mapfile -t lines <"$state/$check_no"
    g=${lines[0]:-} run=${lines[1]:-} stop=${lines[2]:-}
    [ -n "$g" ] && [ -n "$run" ] && [ -n "$stop" ] || {
        fail "$check_no a prepare ran" "no guest and labels in $state/$check_no: run STEP prepare first"
        return 1
    }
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
    host_sha >"$state/24-sha"
    forks_run >"$state/24-run"
    check "24 the running fork holds the host's ws before the update" same_ws "$(name_of "$guest" "$run")"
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
    incus exec "$n" -- pkill -TERM -f '[c]laude' || info "no claude of $n took SIGTERM"
    check "27 the guard keeps $n" kept "$guest" "$label"
    info "$n waits for its idle stop: up to $wait seconds"
    waits "$wait" listed_as "$guest" "$label" stopped || info "$n is not stopped after $wait seconds"
    check "27 the guest's Rex enters the pane of $label" reentered "$guest" "$label"
    check "27 the host lists $label running" waits 120 listed_as "$guest" "$label" running
    check "27 the claude of $n resumes its record" waits 120 resumed "$n"
}

main() {
    local arg usage='usage: forks-life.sh 24 prepare|verify|clean | 27 run guest=NAME label=LABEL'
    for arg in "$@"; do
        case $arg in
        24 | 27) check_no=$arg ;;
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
    [[ $check_no-$step =~ ^(24-(prepare|verify|clean)|27-run)$ ]] || {
        echo "$usage" >&2
        return 2
    }
    case $step in
    prepare) prepare || return ;;
    verify) check"$check_no" ;;
    run) check27 || return ;;
    clean)
        prepared || return
        sweep "$g" "ws-check-$check_no-"
        rm -f "$state/$check_no" "$state/$check_no-sha" "$state/$check_no-run"
        ;;
    esac
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
