#!/bin/sh
# Writes the stand-ins for the tools that the checks call into DIR, which checks-test.sh puts first
# on its PATH. Each answers as the real tool does, from the files and the variables the test sets,
# and none calls the machine's own tool. Run as
#
#   stand-ins.sh DIR
set -eu

bin=$1

# ufw prints the status that UFW_STATUS holds.
cat >"$bin/ufw" <<'STUB'
#!/bin/sh
cat "$UFW_STATUS"
STUB

# ip answers for the host's uplink enp5s0. A call it does not know fails.
cat >"$bin/ip" <<'STUB'
#!/bin/sh
case "$*" in
"-4 route show default") echo "default via 192.168.1.1 dev enp5s0 proto dhcp src 192.168.1.10 metric 100" ;;
"-4 -o addr show dev enp5s0")
    printf '%s\n' '2: enp5s0    inet 192.168.1.10/24 metric 100 brd 192.168.1.255 scope global dynamic enp5s0\       valid_lft 85841sec preferred_lft 85841sec'
    ;;
*)
    echo "ip: the stand-in knows no call $*" >&2
    exit 1
    ;;
esac
STUB

# ss prints the listing that SS_LISTING holds.
cat >"$bin/ss" <<'STUB'
#!/bin/sh
cat "$SS_LISTING"
STUB

# systemctl names ws-forks' run's ID. journalctl's export is LOGGED, where logger appends.
cat >"$bin/systemctl" <<'STUB'
#!/bin/sh
case "$*" in
"show -p InvocationID --value ws-forks.service") echo "${FORKS_RUN:-aaa}" ;;
*) exit 1 ;;
esac
STUB
cat >"$bin/journalctl" <<'STUB'
#!/bin/sh
case "$*" in
--sync) exit 0 ;;
*"-o export --no-pager") exec cat "${LOGGED:-/dev/null}" ;;
esac
exit 1
STUB
cat >"$bin/logger" <<'STUB'
#!/bin/sh
printf 'MESSAGE=%s\n' "$*" >>"${LOGGED:-/dev/null}"
STUB

# systemd-creds opens a credential to a made-up value, git's tokens as their TOML.
cat >"$bin/systemd-creds" <<'STUB'
#!/bin/sh
case "$*" in
*ws-git-tokens*) printf '["https://git.invalid"]\ntoken = "made-up-git"\n' ;;
*ws-github-review-app-private-key*) printf made-up-review ;;
*ws-review-claude-token*) printf made-up-claude ;;
*ws-dns-token*) printf made-up-dns ;;
*) printf made-up-github ;;
esac
STUB

# incus pushes a file and runs a guest's script as PUSH and RUN say, and writes that run's command
# line to the file RAN where RAN is set. It keeps what scan.sh reads in SCANNED. A fork's marker
# file's text is MARKER and the SHA-256 of its ws FORK_SHA. Rex enters the labels of REENTERED. A
# read of the forks' records prints those in SESSIONS, and pgrep matches its pattern against the
# processes that PROCS lists. ws prints WS_OUT, a line a call, and exits as WS_EXIT says: it lists
# no guest by default. ws-forks.service's invocation is FORKS_RUN.
cat >"$bin/incus" <<'STUB'
#!/bin/sh
case "$*" in
"file push"*) exit "${PUSH:-0}" ;;
*"ws-check-marker") echo "${MARKER:-}" ;;
*"sha256sum /usr/local/bin/ws") echo "${FORK_SHA:-}  /usr/local/bin/ws" ;;
*"rex do ws_reenter_forks"*) echo "${REENTERED:-}" ;;
*"find /var/lib/ws/claude-sessions "*) cat "${SESSIONS:?}"/*.json ;;
*pgrep*)
    for pat; do :; done
    grep -qE -- "$pat" "${PROCS:-/dev/null}"
    ;;
*"-- bash /root/ws-scan.sh") cat >"${SCANNED:-/dev/null}" && echo "ok   no value" && exit "${RUN:-0}" ;;
*bash*)
    [ -z "${RAN:-}" ] || echo "$*" >"$RAN"
    echo "ok   fine" && exit "${RUN:-0}"
    ;;
esac
STUB
printf '#!/bin/sh\necho 1\n' >"$bin/docker"
cat >"$bin/ws" <<'STUB'
#!/bin/sh
[ -z "${WS_OUT:-}" ] || printf '%s\n' "$WS_OUT"
exit "${WS_EXIT:-0}"
STUB

chmod +x "$bin"/*
