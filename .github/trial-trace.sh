#!/bin/bash
# Trial of #1930 alone, never landed: traces setups and plans that change nothing.
#   trial-trace.sh plain   traces the host's and ci's plain runs, after host-checks.sh
#   trial-trace.sh task    traces the host's plan through the secrets task.
# Each trace goes to /root/trial. Nothing here fails the job.
set -uo pipefail
export HOME=/root
out=/root/trial
mkdir -p "$out"
here=$(cd "$(dirname "$0")" && pwd)
host_run=/opt/ws/ubuntu/host
guest_run=/opt/ws/ubuntu/guest
trace_opts=(-f -ttt --seccomp-bpf -s 200 -e 'trace=execve,clone,clone3,fork,vfork' -e signal=none)

stamp() { python3 -u "$here/trial-stamp.py"; }

# traced NAME COMMAND...: the command under strace, its output stamped, its status and wall time kept.
traced() {
    local name=$1 s e status=0
    shift
    s=$(date +%s.%N)
    strace "${trace_opts[@]}" -o "$out/$name.strace" "$@" </dev/null 2>&1 | stamp >"$out/$name.log"
    status=${PIPESTATUS[0]}
    e=$(date +%s.%N)
    printf '%s start=%s end=%s wall=%.3f status=%s cmd=%s\n' "$name" "$s" "$e" "$(awk "BEGIN{print $e - $s}")" "$status" "$*" |
        tee -a "$out/runs.txt"
}

# timed NAME COMMAND...: the command alone, its output stamped.
timed() {
    local name=$1 s e status=0
    shift
    s=$(date +%s.%N)
    "$@" </dev/null 2>&1 | stamp >"$out/$name.log"
    status=${PIPESTATUS[0]}
    e=$(date +%s.%N)
    printf '%s start=%s end=%s wall=%.3f status=%s cmd=%s\n' "$name" "$s" "$e" "$(awk "BEGIN{print $e - $s}")" "$status" "$*" |
        tee -a "$out/runs.txt"
}

# in_guest NAME COMMAND...: the command in ci under strace, its trace pulled back to the host.
in_guest() {
    local name=$1 s e status=0
    shift
    s=$(date +%s.%N)
    incus exec ci --env HOME=/root --env WS_TRIAL_TIMINGS=/root/trial-timings.txt -- \
        strace "${trace_opts[@]}" -o "/root/$name.strace" "$@" </dev/null 2>&1 | stamp >"$out/$name.log"
    status=${PIPESTATUS[0]}
    e=$(date +%s.%N)
    incus file pull "ci/root/$name.strace" "$out/$name.strace" || true
    printf '%s start=%s end=%s wall=%.3f status=%s cmd=%s\n' "$name" "$s" "$e" "$(awk "BEGIN{print $e - $s}")" "$status" "$*" |
        tee -a "$out/runs.txt"
}

command -v strace >/dev/null || apt-get install -y -qq strace >/dev/null
export WS_TRIAL_TIMINGS=$out/timings.txt

case ${1:?plain or task} in
plain)
    (cd "$host_run" && /usr/local/bin/ws unit list) >"$out/host-units.txt"
    echo "host units: $(wc -l <"$out/host-units.txt")"
    traced host-plan /usr/local/bin/ws ubuntu host setup --in-place --plan
    traced host-plan-2 /usr/local/bin/ws ubuntu host setup --in-place --plan
    traced host-run /usr/local/bin/ws ubuntu host setup --in-place
    # The parts of a plan alone, each in the host's run directory as mise runs them.
    cd "$host_run" || exit 0
    traced host-verify /usr/local/bin/ws unit verify
    traced host-pkg-status mise bootstrap packages status --json
    # shellcheck disable=SC2046 # one word a unit
    traced host-read-whole /usr/local/bin/ws unit read --whole $(cat "$out/host-units.txt")
    traced host-values-check /usr/local/bin/ws ubuntu host values check
    traced host-guests-check /usr/local/bin/ws ubuntu host incus guests --check
    timed host-exec-true incus exec ci -- true
    timed host-guest-ready incus exec ci -- sh -c 'systemctl is-system-running --wait >/dev/null 2>&1; cloud-init status --wait >/dev/null'
    timed host-guest-plan-exec incus exec ci -- sh -c 'exec /usr/local/bin/ws ubuntu guest setup --plan --in-place'
    timed host-mise-firewall /usr/local/bin/mise --no-config --no-env --no-hooks bootstrap __inspect-firewall-plan
    cd / || exit 0
    # mise's own account of a plan.
    timed host-plan-mise-debug env MISE_TIMINGS=1 MISE_LOG_LEVEL=debug /usr/local/bin/ws ubuntu host setup --in-place --plan
    # The guest's side, in ci.
    incus exec ci -- sh -c 'command -v strace >/dev/null || DEBIAN_FRONTEND=noninteractive apt-get install -y -qq strace >/dev/null' ||
        echo "no strace in ci"
    incus exec ci -- sh -c "cd $guest_run && /usr/local/bin/ws unit list" >"$out/guest-units.txt"
    echo "guest units: $(wc -l <"$out/guest-units.txt")"
    in_guest guest-plan /usr/local/bin/ws ubuntu guest setup --in-place --plan
    in_guest guest-plan-2 /usr/local/bin/ws ubuntu guest setup --in-place --plan
    in_guest guest-run /usr/local/bin/ws ubuntu guest setup --in-place
    # shellcheck disable=SC2046 # one word a unit
    in_guest guest-read-whole env -C "$guest_run" /usr/local/bin/ws unit read --whole $(cat "$out/guest-units.txt")
    in_guest guest-verify env -C "$guest_run" /usr/local/bin/ws unit verify
    incus file pull ci/root/trial-timings.txt "$out/guest-timings.txt" || true
    timed guest-plan-mise-debug incus exec ci --env MISE_TIMINGS=1 --env MISE_LOG_LEVEL=debug -- \
        /usr/local/bin/ws ubuntu guest setup --in-place --plan
    ;;
task)
    traced task-plan /usr/local/bin/ws ubuntu host setup --in-place --plan
    traced task-run /usr/local/bin/ws ubuntu host setup --in-place
    ;;
esac
python3 "$here/trial-digest.py" "$out" "$1" | tee "$out/digest-$1.txt"
exit 0
