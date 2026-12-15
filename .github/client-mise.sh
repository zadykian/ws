# shellcheck shell=bash
# The client cases that run mise bootstrap source this file. It sets up the Mac as the runbook does,
# by ws macos setup on the tree in /opt/ws as it stands.

# client_trace holds the sudo that counts its calls.
client_trace=$RUNNER_TEMP/ws-trace

# client_tree puts this commit's tree in /opt/ws, root's as on a Mac, as setup's guard refuses a
# directory that others may change. It drops the role apps, whose casks each job would download, and
# desktop's wallpaper, which a runner with no screen cannot read.
client_tree() {
    sudo mkdir -p /opt /usr/local/share
    sudo chown root:wheel /opt /usr/local/share
    sudo chmod 755 /opt /usr/local/share
    sudo rm -rf /opt/ws
    sudo mkdir -p /opt/ws
    git archive HEAD | sudo tar -x -C /opt/ws
    sudo rm -rf /opt/ws/macos/roles/apps
    sudo rm -f /opt/ws/macos/roles/desktop/units.toml.tmpl
    sudo sed -i '' -E '/^"(brew:wallpaper|ws:state\/wallpaper)" =/d' /opt/ws/macos/roles/desktop/mise.macos.toml
    sudo chown -R root:wheel /opt/ws
    sudo chmod -R go-w /opt/ws
}

# client_trace_sudo writes the sudo that records each call, once.
client_trace_sudo() {
    if [ ! -x "$client_trace/sudo" ]; then
        mkdir -p "$client_trace"
        printf '#!/bin/sh\nprintf "sudo %%s\\n" "$*" | cut -c1-160 >>"%s/calls"\nexec /usr/bin/sudo "$@"\n' \
            "$client_trace" >"$client_trace/sudo"
        chmod 755 "$client_trace/sudo"
    fi
}

# client_setup ARG... runs /usr/local/bin/ws macos setup --in-place ARG... as the user, with no
# terminal. A sudo first on PATH writes a line for each call to $client_trace/calls, which client_mark
# empties and client_calls counts.
client_setup() {
    client_trace_sudo
    (cd / && PATH="$client_trace:$PATH" /usr/local/bin/ws macos setup --in-place "$@" </dev/null)
}

# client_bootstrap [plan ARG...] runs setup, which installs mise and runs mise bootstrap. The plan with
# --detailed-exitcode runs setup --plan, which exits 0 and 2 as mise's does. Any other plan runs
# mise's own, for a case that reads what it prints, as the bootstrap's first change is not done.
client_bootstrap() {
    case $* in
    '') client_setup ;;
    'plan --detailed-exitcode') client_setup --plan ;;
    *) client_tree_mise bootstrap "$@" ;;
    esac
}

# client_tree_mise ARG... runs mise -C /opt/ws/macos ARG... as the user, with no terminal, as the
# runbook runs it, with client_setup's sudo.
client_tree_mise() {
    client_trace_sudo
    (cd / && PATH="$client_trace:$PATH" mise -C /opt/ws/macos "$@" </dev/null)
}

# locked TOOL prints the version of TOOL's first entry in the Mac's locks in /opt/ws: the shared
# files' and the env's. So a case holds no copy of the pin. It fails where neither holds TOOL.
locked() {
    awk -v bare="[[tools.$1]]" -v quoted="[[tools.\"$1\"]]" '
        FNR == 1 { found = 0 }
        $0 == bare || $0 == quoted { found = 1; next }
        found && /^version = / { gsub(/"/, "", $3); print $3; done = 1; exit }
        found && /^\[/ { found = 0 }
        END { exit !done }' /opt/ws/macos/mise/mise.lock /opt/ws/macos/mise/mise.macos.lock
}

# client_cask CASK fails unless mise's packages status names CASK as a package that mise manages.
# mise's casks need no Homebrew.
client_cask() {
    client_tree_mise bootstrap packages status --json | jq -e --arg c "$1" '[.. | objects |
        select(any(.[]; . == $c or . == "brew-cask:" + $c)) | .managed_by] | any(. == "mise")' \
        >/dev/null
}

# client_mark empties the list of sudo's calls.
client_mark() {
    mkdir -p "$client_trace"
    : >"$client_trace/calls"
}

# client_calls prints the number of sudo's calls since client_mark, then the calls themselves on stderr.
client_calls() {
    sort "$client_trace/calls" | uniq -c | sort -rn | head -12 >&2
    wc -l <"$client_trace/calls" | tr -d ' '
}
