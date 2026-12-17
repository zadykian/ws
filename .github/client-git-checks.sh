# shellcheck shell=bash
# The client job's checks of mise bootstrap's units of git, which 56-keys.sh sources after ws's
# key's. The runner's ~/.gitconfig goes aside, and comes back as the case exits, on a signal too.
#
# shellcheck disable=SC2154 # tmp, restores and the functions are 56-keys.sh's
keygen=/etc/ws/agent-ssh-keygen

# git_restore removes the files that git's cases made, and puts the runner's ~/.gitconfig back.
git_restore() {
    rm -f ~/.gitconfig.*~
    [ -f "$tmp/gitconfig" ] || return 0
    rm -f ~/.gitconfig
    mv "$tmp/gitconfig" ~/.gitconfig
}
restores="$restores git_restore"
[ ! -f ~/.gitconfig ] || cp ~/.gitconfig "$tmp/gitconfig"
rm -f ~/.gitconfig ~/.gitconfig.*~

# signed makes a commit in a new repository, which git must sign and verify.
signed() {
    rm -rf "$tmp/repo"
    git init -q "$tmp/repo"
    git -C "$tmp/repo" commit -q --allow-empty -m ws || error "git cannot make a signed commit"
    git -C "$tmp/repo" verify-commit HEAD 2>/dev/null || error "git verify-commit refuses the signed commit"
    got=$(git -C "$tmp/repo" log -1 --format='%an <%ae> %G? %GS') || true
    [ "$got" = 'zadykian <me@zadykian.dev> G me@zadykian.dev' ] ||
        error "git log shows '$got' for the commit"
}

# gh: mise's gh must stand in /usr/local/bin as root's, 0755, and replace a gh that was there.
# With the files in place, a bootstrap must call sudo not once.
gh=$(cd / && mise -C /opt/ws/macos which gh) ||
    error "mise has no gh for /opt/ws"
printf '#!/bin/sh\n' | sudo tee /usr/local/bin/gh >/dev/null
boots
cmp -s /usr/local/bin/gh "$gh" || error "/usr/local/bin/gh is not mise's $gh"
owner=$(stat -f '%Su:%Sg %Lp' /usr/local/bin/gh)
[ "$owner" = "root:wheel 755" ] || error "/usr/local/bin/gh is $owner, not root:wheel 755"
client_mark
boots
calls=$(client_calls)
[ "$calls" = 0 ] || error "a bootstrap that changes nothing called sudo $calls times, not once"

# git's credential command for GitHub must be the gh in /usr/local/bin. git must sign a commit with
# seward's key and verify it.
for host in github.com gist.github.com; do
    [ "$(git config --global --includes --get-all "credential.https://$host.helper")" = \
        "$nl!/usr/local/bin/gh auth git-credential" ] ||
        error "git's credential command for $host is not /usr/local/bin/gh's"
done
[ "$(stat -f '%Su:%Sg %Lp' "$keygen" 2>/dev/null)" = "root:wheel 755" ] ||
    error "$keygen is missing, or not root:wheel 755"
signed
# The wrapper gives ssh-keygen seward's agent, so git signs whatever SSH_AUTH_SOCK names.
(SSH_AUTH_SOCK=$tmp/none && export SSH_AUTH_SOCK && signed && exit "$fail") || fail=1
# A ~/.gitconfig of the user's own must keep its mode, and the bootstrap a copy of the old file.
printf '[user]\n\temail = someone@example.com\n[commit]\n\tgpgSign = false\n' >~/.gitconfig
chmod 600 ~/.gitconfig
cp ~/.gitconfig "$tmp/own"
boots
[ -n "$(find ~/.gitconfig -perm 600)" ] || error "mise bootstrap changed ~/.gitconfig's mode 600"
cmp -s ~/.gitconfig.*~ "$tmp/own" || error "mise bootstrap kept no copy of the old ~/.gitconfig"
rm -f ~/.gitconfig ~/.gitconfig.*~
# With the user's file gone, the bootstrap passes again and its plan changes nothing.
boots
