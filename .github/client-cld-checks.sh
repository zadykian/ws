#!/bin/bash
# The checks of the client job's cld cases (.github/client/97-cld.sh to 99-cld-clone.sh). A case
# runs them from the repository's root as bash .github/client-cld-checks.sh VERB [ARG]. Each
# failure is an ::error::, and the status 1.
#
# - bootstrap [N] runs ws macos setup N times, once by default.
# - release checks the cld that two runs installed, and ssh's lines.
# - lines yes|no: ssh -G gives ws the two lines that start cld's watcher with yes, and neither
#   with no.
# - watch LOG: ssh -G ws's LocalCommand, run by zsh and by sh as ssh runs it, must start the
#   watcher in a Ghostty pane alone. The case's stub cld writes a line to LOG at each start.
#   Elsewhere, and without cld, the line must start none and exit 0.
# - ssh writes ssh's file of hosts alone, by ws unit write, which installs no cask.
# - quiet: a setup must call sudo not once, and its plan exit 0.

set -u
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

fail=0
# The LocalCommand that ssh's unit writes, as ssh -G prints it.
# shellcheck disable=SC2016 # the line's $TERM_PROGRAM is for the shell that ssh runs
want='[ "$TERM_PROGRAM" != ghostty ] || [ ! -x %d/.local/bin/cld ] ||'
want="$want %d/.local/bin/cld restore tabs --watch"

# error MESSAGE... notes a failure.
error() {
    echo "::error::$*"
    fail=1
}

# bootstrap N runs ws macos setup N times, and stops at the first that fails.
bootstrap() {
    for run in $(seq "$1"); do
        client_bootstrap || {
            error "ws macos setup failed, at run $run of $1"
            return
        }
    done
}

# release checks the cld that two runs installed: it answers, and ssh has its lines. A release of
# cld counts as one with restore tabs, as its unit keeps it at the latest.
release() {
    ~/.local/bin/cld version || error "$HOME/.local/bin/cld version failed"
    lines yes
}

# lines yes|no checks ssh -G's PermitLocalCommand and LocalCommand for ws. An ssh that printed %d
# expanded would pass too.
lines() {
    expanded=$(printf '%s\n' "$want" | sed "s|%d|$HOME|g")
    config=$(ssh -T -G ws) || {
        error "ssh -G ws failed"
        return
    }
    permit=$(printf '%s\n' "$config" | awk '$1 == "permitlocalcommand" { print $2 }')
    command=$(printf '%s\n' "$config" | sed -n 's/^localcommand //p')
    if [ "$1" = yes ]; then
        [ "$permit" = yes ] || error "ssh -G ws gives permitlocalcommand '$permit', not yes"
        [ "$command" = "$want" ] || [ "$command" = "$expanded" ] ||
            error "ssh -G ws gives localcommand '$command', not '$want'"
    else
        [ "$permit" = no ] || error "ssh -G ws gives permitlocalcommand '$permit', not no"
        [ -z "$command" ] || error "ssh -G ws gives localcommand '$command', not none"
    fi
}

# try SHELL TERM_PROGRAM COMMAND runs COMMAND as ssh runs a LocalCommand, SHELL -c COMMAND, with
# TERM_PROGRAM set, or unset where empty, and notes a status other than 0.
try() {
    if [ -n "$2" ]; then
        TERM_PROGRAM=$2 "$1" -c "$3"
    else
        env -u TERM_PROGRAM "$1" -c "$3"
    fi
    status=$?
    [ "$status" = 0 ] || error "$1 -c, under TERM_PROGRAM '$2', exits $status: $3"
}

# watch LOG runs ssh -G ws's LocalCommand with %d as the home, and as a home without cld.
watch() {
    command=$(ssh -T -G ws | sed -n 's/^localcommand //p')
    if [ -z "$command" ]; then
        error "ssh -G ws gives no localcommand"
        return
    fi
    empty=$(mktemp -d) || exit 1
    home=$(printf '%s\n' "$command" | sed "s|%d|$HOME|g")
    none=$(printf '%s\n' "$command" | sed "s|%d|$empty|g")
    for shell in zsh sh; do
        : >"$1"
        for term in '' tmux Apple_Terminal; do
            try "$shell" "$term" "$home"
        done
        try "$shell" ghostty "$none"
        [ ! -s "$1" ] || error "$shell: the line started the watcher outside a Ghostty pane"
        try "$shell" ghostty "$home"
        [ "$(cat "$1")" = ghostty ] ||
            error "$shell: in a Ghostty pane, the stub logged '$(cat "$1")', not one start"
    done
    rmdir "$empty"
}

# ssh writes /etc/ws/ssh_config by ws unit write, as the user, from the tree, as the plugin does.
ssh_hosts() {
    (cd /opt/ws && /usr/local/bin/ws unit write file/ssh-config) ||
        error 'ws unit write file/ssh-config failed'
}

# quiet runs setup, which must call sudo not once, then its plan, which must exit 0.
quiet() {
    client_mark
    client_bootstrap || {
        error 'ws macos setup failed'
        return
    }
    calls=$(client_calls)
    [ "$calls" = 0 ] || error "ws macos setup called sudo $calls times, not once"
    client_bootstrap plan --detailed-exitcode || error "ws macos setup's plan exited $?, not 0"
}

case ${1-} in
bootstrap) bootstrap "${2-1}" ;;
release) release ;;
lines) lines "${2-}" ;;
watch) watch "${2:?usage: watch LOG}" ;;
ssh) ssh_hosts ;;
quiet) quiet ;;
*) error "usage: bash .github/client-cld-checks.sh bootstrap [N] | release | lines yes|no | watch LOG | ssh | quiet" ;;
esac
exit "$fail"
