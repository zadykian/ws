#!/bin/bash
# The host job's cases of the shell role, run as root in main after setup
# (.github/workflows/README.md#the-host-job). They check its line, its prompt and its keys.
set -euo pipefail

# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

# The shell's line refuses a link at ~/.bashrc. A dry run is enough, as the refusal is in the plan.
mv /root/.bashrc /root/.bashrc.orig
ln -s /etc/hostname /root/.bashrc
# ws unit picks its side by the directory mise runs in, so the call runs in the guest's.
if out=$(cd /opt/ws/ubuntu/guest && ws unit write --dry-run file/shell-bashrc-line 2>&1); then
    fail "ws unit write planned through a link at ~/.bashrc"
fi
must "a link at ~/.bashrc is refused" grep -q 'is a link to /etc/hostname' <<<"$out"
rm /root/.bashrc
mv /root/.bashrc.orig /root/.bashrc

# starship warns of a key it does not know on stderr and still exits 0, so the case fails on any
# warning. It reads the config that ws's bashrc names, by the link of the shell role.
config=$(sed -n 's/^export STARSHIP_CONFIG=//p' /etc/ws/bashrc)
must "ws's bashrc names starship's config, which ws wrote" test -f "$config"
warnings=$(STARSHIP_CONFIG=$config /usr/local/bin/starship print-config 2>&1 >/dev/null)
[ -z "$warnings" ] || echo "$warnings"
must "starship reads ws's config with no warning" test -z "$warnings"
version=$(/usr/local/bin/starship --version | sed -n '1s/^starship //p')
must "starship runs the version that its link names" test "$(readlink /usr/local/bin/starship)" = \
    "/root/.local/share/mise/installs/github-starship-starship/$version/starship"

# atuin's config and database, where ws's bashrc names them: the config is the one ws wrote, and
# the database sits on the history volume, which the guest mounts.
must "ws's bashrc names atuin's config, which ws wrote" test -f "$(sed -n \
    's/^export ATUIN_CONFIG_DIR=\([^ ]*\) .*/\1/p' /etc/ws/bashrc)/config.toml"
must "ws's bashrc keeps atuin's database on the history volume" grep -qx \
    'export ATUIN_CONFIG_DIR=[^ ]* ATUIN_DB_PATH=/var/lib/ws/history/history.db' /etc/ws/bashrc
must "the history volume is mounted" mountpoint -q /var/lib/ws/history
version=$(/usr/local/bin/atuin --version | sed -n '1s/^atuin \([^ ]*\).*/\1/p')
must "atuin runs the version that its link names" test "$(readlink /usr/local/bin/atuin)" = \
    "/root/.local/share/mise/installs/github-atuinsh-atuin/$version/atuin"

# fzf's keys and completion, zoxide's z and atuin's Ctrl+R, in an interactive bash under a pty, as
# ble.sh loads in no other. The rcfile reads ws's bashrc and prints before ble.sh attaches at the
# first prompt. Ctrl+T and Alt+C list by fd, which skips what git ignores, and .git. atuin binds
# Ctrl+R as a macro of a key that runs its widget, and leaves Up to ble.sh.
keys=$(mktemp -d)
mkdir "$keys/repo" "$keys/repo/sub" "$keys/repo/gone"
git -C "$keys/repo" init -q
printf 'ignored\ngone/\n' >"$keys/repo/.gitignore"
touch "$keys/repo/kept" "$keys/repo/ignored"
cat >"$keys/rc" <<EOF
. /etc/ws/bashrc
ble-bind -m emacs -P >"$keys/out"
cd "$keys/repo"
echo "z=\$(type -t z)" >>"$keys/out"
complete -p vim >>"$keys/out"
echo "files=\$(eval "\$FZF_CTRL_T_COMMAND" | sort | paste -sd ,)" >>"$keys/out"
echo "dirs=\$(eval "\$FZF_ALT_C_COMMAND" | sort | paste -sd ,)" >>"$keys/out"
exit
EOF
# script prints the session, which the case drops.
interactive() {
    env -i HOME=/root USER=root LANG=C.UTF-8 TERM=xterm PATH=/usr/local/bin:/usr/bin:/bin \
        timeout 60 script -qec "bash --rcfile $keys/rc -i" /dev/null </dev/null >/dev/null
}
must "an interactive bash reads ws's bashrc under a pty" interactive
must "Ctrl+T pastes a path that fzf picks" grep -qxF "ble-bind -m 'emacs' -x 'C-t' 'fzf-file-widget'" \
    "$keys/out"
must "Alt+C enters a directory that fzf picks" \
    grep -qx "ble-bind -m 'emacs' -c 'M-c' '.*\"__fzf_cd__\"'" "$keys/out"
must "** then Tab completes a path that fzf picks" \
    grep -qx 'complete .*-F _fzf_path_completion vim' "$keys/out"
must "z is zoxide's" grep -qx 'z=function' "$keys/out"
must "Ctrl+R searches atuin's history" grep -qx "ble-bind -m 'emacs' -s 'C-r' .*" "$keys/out"
must "atuin's widget runs from its key" grep -qx "ble-bind -m 'emacs' -x .* '__atuin_widget_run 0'" \
    "$keys/out"
must "Up stays ble.sh's walk of bash's history" \
    grep -qxF "ble-bind -m 'emacs' -f 'up' 'backward-line history'" "$keys/out"
must "fzf's files are fd's, less what git ignores" grep -qx 'files=.gitignore,kept' "$keys/out"
must "fzf's directories are fd's, less what git ignores" grep -qx 'dirs=sub/' "$keys/out"
rm -rf "$keys"
