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

# nft lists a chain from NFT_CHAINS, a file a chain named FAMILY-TABLE-CHAIN, so that a probe of the
# wrong chain or table fails. A call it does not know fails.
cat >"$bin/nft" <<'STUB'
#!/bin/sh
[ "$1 $2" = "list chain" ] && [ -e "$NFT_CHAINS/$3-$4-$5" ] || {
    echo "nft: the stand-in knows no call $*" >&2
    exit 1
}
cat "$NFT_CHAINS/$3-$4-$5"
STUB

# ss prints the listing that SS_LISTING holds.
cat >"$bin/ss" <<'STUB'
#!/bin/sh
cat "$SS_LISTING"
STUB

# curl reaches a mirror's debug server at 127.0.0.1:14501 alone, which prints VARS.
cat >"$bin/curl" <<'STUB'
#!/bin/sh
case "$*" in
*" http://127.0.0.1:14501/debug/vars") printf '%s\n' "${VARS:-}" ;;
*) exit 7 ;;
esac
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
# line to the file RAN where RAN is set. It keeps what scan.sh reads in SCANNED. It finds a guest's
# file, link, running daemon or a line that grep seeks where HELD is 0. A guest runs true as REACH
# says. A fork's mark is MARK, its marker file's text MARKER, the SHA-256 of its ws FORK_SHA and the
# address of its NIC ADDR and its ACLs ACLS. Rex enters the labels of REENTERED, makes the session
# SESSION and lists REX_OUT. A read of the forks' records prints those in SESSIONS. Where PROCS is
# set, pgrep matches its pattern against the processes that it lists, else it exits as CLAUDE says.
# Where CLAUDE_FOR is set, pgrep finds a claude on its first CLAUDE_FOR calls and none after,
# counted in the file CLAUDE_COUNT. ws prints WS_OUT, a line a call, and exits as WS_EXIT says: it
# lists no guest by default. ws-forks.service's invocation is FORKS_RUN. A fork refuses a label that
# ends in a dash and digits, the shape of a fork's name, as the service does.
cat >"$bin/incus" <<'STUB'
#!/bin/sh
case "$*" in
# A fork's create refuses a label that ends in a dash and digits, as the service does.
*"fork --label "*-[0-9]" -- "* | *"fork --label "*-[0-9][0-9]" -- "*)
    echo "the label ends in a dash and digits" >&2
    exit 64
    ;;
"file push"*) exit "${PUSH:-0}" ;;
*"cat /etc/ws/fork") echo "${MARK:-}" ;;
*"ws-check-marker") echo "${MARKER:-}" ;;
*"sha256sum /usr/local/bin/ws") echo "${FORK_SHA:-}  /usr/local/bin/ws" ;;
*"security.acls") echo "${ACLS:-ws-egress,ws-ingress}" ;;
*"device get "*" eth0 ipv4.address") echo "${ADDR:-}" ;;
*"rex do ws_reenter_forks"*) echo "${REENTERED:-}" ;;
*"rex do ws_forked_claude"*) echo "${SESSION:-}" ;;
*"rex actions" | *"rex ls") echo "${REX_OUT:-}" ;;
*"find /var/lib/ws/claude-sessions "*) cat "${SESSIONS:?}"/*.json ;;
*pgrep*)
    if [ -n "${PROCS:-}" ]; then
        for pat; do :; done
        grep -qE -- "$pat" "$PROCS"
        exit
    fi
    if [ -n "${CLAUDE_FOR:-}" ]; then
        n=$(cat "$CLAUDE_COUNT" 2>/dev/null || echo 0)
        echo $((n + 1)) >"$CLAUDE_COUNT"
        [ "$n" -lt "$CLAUDE_FOR" ]
        exit
    fi
    exit "${CLAUDE:-1}"
    ;;
*"-- true") exit "${REACH:-0}" ;;
*"-- bash /root/ws-scan.sh") cat >"${SCANNED:-/dev/null}" && echo "ok   no value" && exit "${RUN:-0}" ;;
*"test -e"* | *"link show"* | *"is-active"* | *" grep "*) exit "${HELD:-1}" ;;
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
