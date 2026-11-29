#!/bin/bash
# The real machine's checks of the secrets that a host keeps for its guests, as root on the host:
# ubuntu/checks/README.md. Run as
#
#   keeper.sh [CHECK...]
#
# CHECK is a check's number on the page. 12 is the TPM's seals and agents. 13 is a cloud VM's seals by
# the host's key, its swap and the provider's metadata. 14 is each guest's agent and the host's deploy
# key. 15 is what no guest holds. Without one, it runs 12 or 13 by the host's TPM, then 14 and 15.
# It prints a line a check, ok or FAIL, and exits 1 where any fails. It opens each credential and
# counts its bytes, and prints none. It changes nothing.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
tpm=/dev/tpmrm0
keys=/var/lib/ws/keys
store=/etc/credstore.encrypted
keeper=/var/lib/ws/keeper/keeper.cred

pass() { printf 'ok   %s\n' "$1"; }
fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    fails=$((fails + 1))
}

# check runs the command and prints ok where it succeeds, else FAIL with the last line it printed.
check() {
    local name=$1 out
    shift
    if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | tail -n 1)"; fi
}

guests() { "$ws" ubuntu host guests list | awk -F'\t' 'NF == 3 { print $1 }'; }

# seal_of prints the key that sealed a credential of systemd-creds: host, host+tpm2, or the ID of its
# header for any other. The file is Base64, and its header starts with the ID of the key's
# kind, as systemd's source defines each.
seal_of() {
    local id
    id=$(base64 -d <"$1" 2>/dev/null | od -An -v -tx1 -N16 | tr -d ' \n')
    case $id in
    5a1c6a86df9d4096b1d5a65e0862f19a) echo host ;;
    93a894094874449090caf2fc93cab553 | af4950a849134eb1a73846304ff30c05 | \
        1414258818a240cd900bce862db5c7b9 | afbfeaaceb6a4a3795419d135c47f37b) echo host+tpm2 ;;
    *) echo "${id:-no header}" ;;
    esac
}

# sealed_by succeeds where the file is sealed by the key KEY.
sealed_by() {
    local got
    [ -f "$1" ] || {
        echo "no $1"
        return 1
    }
    got=$(seal_of "$1")
    [ "$got" = "$2" ] || {
        echo "$1 is sealed by $got, not $2"
        return 1
    }
}

# opens succeeds where systemd-creds opens the credential NAME of FILE with no prompt: stdin is
# closed and a minute bounds it. The value goes to wc alone.
opens() {
    local n
    n=$(timeout 60 systemd-creds decrypt --name="$1" "$2" - </dev/null 2>/dev/null | wc -c)
    [ "$n" -gt 0 ] || {
        echo "$2 does not open as $1 with no prompt"
        return 1
    }
}

# seals checks that the keeper's identity and both tokens are sealed by KEY and open.
seals() {
    local key=$1 n=$2 name
    check "$n the keeper's identity is sealed by $key" sealed_by "$keeper" "$key"
    check "$n the keeper's identity opens with no prompt" opens ws-keeper "$keeper"
    for name in ws-github-token ws-git-tokens; do
        # An empty input has no credential: a host with no server besides GitHub has no ws-git-tokens.
        [ -e "$store/$name" ] || {
            pass "$n $name is absent, so its input is empty"
            continue
        }
        check "$n $name is sealed by $key" sealed_by "$store/$name" "$key"
        check "$n $name opens with no prompt" opens "$name" "$store/$name"
    done
}

# key_form succeeds where the key DIR/NAME is of the form SUFFIX alone: .tpm in the TPM, .cred sealed.
key_form() {
    local dir=$1 name=$2 suffix=$3 other=.cred
    [ "$suffix" = .tpm ] || other=.tpm
    [ -f "$dir/$name$suffix" ] && [ -f "$dir/$name.pub" ] || {
        echo "no $dir/$name$suffix beside its .pub"
        return 1
    }
    [ ! -e "$dir/$name$other" ] || {
        echo "$dir holds a $other too"
        return 1
    }
}

lockout_set() {
    local out
    out=$("$ws" ubuntu host tpm lockout 2>&1) || return 1
    [ -z "$out" ] || {
        echo "$out"
        return 1
    }
}

# agent_pid connects to a guest's agent, which starts its service by the socket, and prints the
# service's main process.
agent_pid() {
    local pid
    SSH_AUTH_SOCK=/run/ws/guests/$1/agent.sock ssh-add -L >/dev/null || {
        echo "the agent of $1 lists no key"
        return 1
    }
    pid=$(systemctl show -p MainPID --value "ws-agent@$1.service")
    [ -n "$pid" ] && [ "$pid" != 0 ] || {
        echo "ws-agent@$1.service has no process"
        return 1
    }
    echo "$pid"
}

# tpm_agent succeeds where a guest's ssh-tpm-agent started by its socket. It runs as a user of its
# own in the group tss, and sees the one directory of its keys.
tpm_agent() {
    local g=$1 pid tss seen
    pid=$(agent_pid "$g") || {
        echo "$pid"
        return 1
    }
    systemctl show -p TriggeredBy --value "ws-agent@$g.service" | grep -qw "ws-agent@$g.socket" || {
        echo "ws-agent@$g.service is not its socket's"
        return 1
    }
    [ "$(ps -o uid= -p "$pid" | tr -d ' ')" != 0 ] || {
        echo "ws-agent@$g.service runs as root"
        return 1
    }
    tss=$(getent group tss | cut -d: -f3)
    awk '$1 == "Groups:"' "/proc/$pid/status" | grep -qw "$tss" || {
        echo "ws-agent@$g.service is not in the group tss"
        return 1
    }
    seen=$(find "/proc/$pid/root$keys" "/proc/$pid/root$keys/guests" -mindepth 1 -maxdepth 1 -printf '%f ')
    [ "$seen" = "guests $g " ] || {
        echo "ws-agent@$g.service sees $seen under $keys"
        return 1
    }
}

check12() {
    local g
    check "12 the fact tpm holds" test -e "$tpm"
    check "12 the TPM's lockoutAuth is set" lockout_set
    seals host+tpm2 12
    check "12 the host's deploy key is in the TPM" key_form "$keys/host" deploy .tpm
    for g in $(guests); do
        check "12 the key of $g is in the TPM" key_form "$keys/guests/$g" sign .tpm
        check "12 the agent of $g starts by its socket, in tss, and sees its own keys alone" tpm_agent "$g"
    done
}

# metadata prints the HTTP status that the provider's metadata address gives the command's curl,
# 000 for no answer. A provider wants a header of its own, so any status is an answer.
metadata() { "$@" curl -s -o /dev/null --max-time 5 -w '%{http_code}' http://169.254.169.254/; }

answers() { [ "$(metadata)" != 000 ]; }
no_answer() {
    local got
    got=$(metadata incus exec "$1" --)
    [ "$got" = 000 ] || {
        echo "the guest $1 got $got from 169.254.169.254"
        return 1
    }
}

zram_alone() { [ "$(swapon --show=NAME --noheadings)" = /dev/zram0 ]; }

# no_waagent_swap succeeds where the provider's agent swaps to no file: its last EnableSwap is n.
no_waagent_swap() {
    [ -e /etc/waagent.conf ] || return 0
    [ "$(awk -F= '$1 ~ /^ResourceDisk.EnableSwap/ { v = $2 } END { print v }' /etc/waagent.conf)" = n ] &&
        [ ! -e /mnt/swapfile ]
}

check13() {
    local g
    check "13 the fact tpm is off" test ! -e "$tpm"
    seals host 13
    check "13 the host's deploy key is sealed by the host's key" sealed_by "$keys/host/deploy.cred" host
    check "13 ufw is on" bash -c "ufw status | grep -qx 'Status: active'"
    check "13 zram is the one swap" zram_alone
    check "13 waagent swaps to no file" no_waagent_swap
    check "13 the host reaches the provider's metadata" answers
    for g in $(guests); do
        check "13 the key of $g is sealed by the host's key" sealed_by "$keys/guests/$g/sign.cred" host
        check "13 the guest $g reaches no metadata address" no_answer "$g"
        check "13 the guest $g reaches the internet" incus exec "$g" -- curl -fsS --max-time 15 -o /dev/null https://github.com
    done
}

# lists succeeds where the agent at SOCKET, in the guest where one is given, lists the key FILE alone.
lists() {
    local sock=$1 want=$2 g=${3:-}
    if [ -n "$g" ]; then
        incus exec "$g" -- env SSH_AUTH_SOCK="$sock" ssh-add -L | cmp -s - "$want"
    else
        SSH_AUTH_SOCK=$sock ssh-add -L | cmp -s - "$want"
    fi || {
        echo "the agent at $sock ${g:+in $g }lists other than $want"
        return 1
    }
}

p256() { ssh-keygen -lf "$1" | grep -qE '^256 SHA256:.*\(ECDSA\)$'; }

# fetched succeeds where the unit ran and its last run passed: Result stays success for a oneshot that
# never ran, and ExecMainExitTimestampMonotonic is 0 then.
fetched() {
    local u=ws-keep-fetch.service
    [ "$(systemctl show -p ExecMainExitTimestampMonotonic --value "$u")" != 0 ] &&
        [ "$(systemctl show -p Result --value "$u")" = success ]
}

check14() {
    local g pub
    check "14 the host's deploy key is P-256" p256 "$keys/host/deploy.pub"
    check "14 the host's agent lists its deploy key alone" lists /run/ws/host-agent.sock "$keys/host/deploy.pub"
    check "14 the host holds the secrets' clone" test -d /var/lib/ws/secrets/.git
    check "14 the keeper's fetch ran and its last run passed" fetched
    for g in $(guests); do
        pub=$keys/guests/$g/sign.pub
        check "14 the agent of $g lists its key alone" lists /var/lib/ws/agent/agent.sock "$pub" "$g"
        check "14 the guest $g holds its key's .pub" bash -c "incus exec $g -- cat /root/.ssh/ws-sign.pub | cmp -s - $pub"
    done
}

# Each file that a guest's secrets' run wrote of old, with the clone and the signing key.
held=(/etc/ws/git-tokens.toml /var/lib/ws/secrets /etc/ws/gh-token /etc/ws/env /etc/otelcol-contrib/claude.env /root/.ssh/ws-sign)

# holds_none succeeds where the guest holds no file of held, and no private key under root's .ssh.
holds_none() {
    local g=$1 f
    for f in "${held[@]}"; do
        if incus exec "$g" -- test -e "$f"; then
            echo "the guest $g holds $f"
            return 1
        fi
    done
    if incus exec "$g" -- grep -rqs 'PRIVATE KEY' /root/.ssh; then
        echo "the guest $g holds a private key under /root/.ssh"
        return 1
    fi
}

# no_token succeeds where the files hold no shape of a GitHub token. grep prints no line of them.
no_token() { ! "$@" grep -qsE 'gh[opsu]_[A-Za-z0-9]{36}|github_pat_' /root/.config/gh/hosts.yml; }

check15() {
    local g f
    for f in /etc/ws/git-tokens.toml /etc/ws/gh-token /etc/ws/env; do
        check "15 the host holds no $f" test ! -e "$f"
    done
    for g in $(guests); do
        check "15 the guest $g holds no secret of old" holds_none "$g"
        check "15 the guest $g's gh holds no token" no_token incus exec "$g" --
        check "15 the guest $g's miserc names the env guest alone" \
            incus exec "$g" -- grep -qxF 'ws = ["guest"]' /etc/mise/miserc.toml
    done
}

main() {
    local arg first=13
    [ ! -e "$tpm" ] || first=12
    [ $# -gt 0 ] || set -- "$first" 14 15
    for arg in "$@"; do
        case $arg in
        12) check12 ;;
        13) check13 ;;
        14) check14 ;;
        15) check15 ;;
        *)
            echo "keeper.sh: no check $arg here" >&2
            exit 2
            ;;
        esac
    done
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
