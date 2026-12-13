#!/bin/bash
# The zshrc, oh-my-zsh, starship, fzf, zoxide and atuin that an interactive zsh loads, and the
# resets it prints before each prompt.

set -eo pipefail

fail=0
cmp -s /etc/ws/zshrc macos/roles/zsh/files/zshrc ||
    {
        echo '::error::/etc/ws/zshrc is not macos/roles/zsh/files/zshrc'
        fail=1
    }
[ "$(tail -n 1 ~/.zshrc)" = 'source /etc/ws/zshrc' ] ||
    {
        echo '::error::~/.zshrc does not end with the line that sources the hook'
        fail=1
    }

# pin PATH is the commit that mise.macos.toml names for ~/PATH, and the clone's head.
pin() {
    want=$(grep -F "\"~/$1\"" macos/roles/zsh/mise.macos.toml | sed -E 's/.*ref = "([0-9a-f]{40})".*/\1/')
    [ -n "$want" ] && [ "$(git -C ~/"$1" rev-parse HEAD)" = "$want" ] ||
        {
            echo "::error::~/$1 is not at the commit of macos/roles/zsh/mise.macos.toml"
            fail=1
        }
}
pin .oh-my-zsh
pin .oh-my-zsh/custom/plugins/zsh-autosuggestions
pin .oh-my-zsh/custom/plugins/zsh-syntax-highlighting

# An interactive zsh with only a home loads the git plugin and the two others. It keeps oh-my-zsh's
# update off, and has ~/.local/bin first on PATH.
# shellcheck disable=SC2016 # zsh expands the script's variables, not bash
env -i HOME="$HOME" zsh -ic '
    alias gst >/dev/null && alias genpass >/dev/null &&
        whence -w _zsh_autosuggest_start >/dev/null && whence -w _zsh_highlight >/dev/null &&
        zstyle -s ":omz:update" mode mode && [[ $mode == disabled ]] &&
        [[ ${path[1]} == $HOME/.local/bin ]]' </dev/null ||
    {
        echo '::error::zsh -i lacks a plugin, an alias, the update setting or ~/.local/bin first on PATH'
        fail=1
    }

# A login zsh, whose PATH is the system's, edits by the fresh role's wrapper.
# shellcheck disable=SC2016 # zsh expands the script's variables, not bash
env -i HOME="$HOME" zsh -lic '
    [[ $EDITOR == fresh && $VISUAL == fresh && $(whence -p fresh) == /usr/local/bin/fresh ]]' </dev/null ||
    {
        echo "::error::zsh -li's EDITOR or VISUAL is not fresh, or fresh is not /usr/local/bin/fresh"
        fail=1
    }

# starship is mise's, root's and 0755. It reads ws's config, which the zshrc names, with no
# warning: it warns of a key it does not know on stderr and still exits 0.
from=$(cd / && mise -C /opt/ws/macos which starship) && cmp -s /usr/local/bin/starship "$from" &&
    [ "$(stat -f %u:%g:%Lp /usr/local/bin/starship)" = 0:0:755 ] ||
    {
        echo "::error::/usr/local/bin/starship is not mise's starship, root's and 0755"
        fail=1
    }
config=$(sed -n 's/^export STARSHIP_CONFIG=//p' /etc/ws/zshrc)
cmp -s "$config" internal/shellcfg/starship.toml &&
    warnings=$(STARSHIP_CONFIG=$config /usr/local/bin/starship print-config 2>&1 >/dev/null) &&
    [ -z "$warnings" ] ||
    {
        echo "::error::the zshrc's starship config '$config' is not ws's, or starship warns: ${warnings-}"
        fail=1
    }

# atuin is mise's, root's and 0755, as starship. It reads ws's config, where the zshrc names it.
from=$(cd / && mise -C /opt/ws/macos which atuin) && cmp -s /usr/local/bin/atuin "$from" &&
    [ "$(stat -f %u:%g:%Lp /usr/local/bin/atuin)" = 0:0:755 ] ||
    {
        echo "::error::/usr/local/bin/atuin is not mise's atuin, root's and 0755"
        fail=1
    }
config=$(sed -n 's/^export ATUIN_CONFIG_DIR=//p' /etc/ws/zshrc)
cmp -s "$config/config.toml" internal/shellcfg/atuin.toml ||
    {
        echo "::error::the zshrc's atuin config '$config/config.toml' is not ws's"
        fail=1
    }

# An interactive zsh has no theme of oh-my-zsh's, and runs starship's hook after ws's, which stays
# first, where $? is the command's.
# shellcheck disable=SC2016 # zsh expands the script's variables, not bash
env -i HOME="$HOME" zsh -ic '
    [[ -z $ZSH_THEME && ${precmd_functions[1]} == ws_precmd ]] &&
        ((${precmd_functions[(I)prompt_starship_precmd]} > 1))' </dev/null ||
    {
        echo "::error::zsh -i keeps oh-my-zsh's theme, or lacks starship's hook after ws_precmd"
        fail=1
    }

# fzf's keys and completion, zoxide's z and atuin's Ctrl+R, in a login zsh: it finds Homebrew's
# formulae by /etc/paths.d. The fzf lines leave Ctrl+R to atuin, which leaves Up to zsh and is
# zsh-autosuggestions' one strategy. Ctrl+T and Alt+C list by fd, which skips .git and what git
# ignores.
keys=$(mktemp -d)
mkdir "$keys/sub" "$keys/gone"
git -C "$keys" init -q
printf 'ignored\ngone/\n' >"$keys/.gitignore"
touch "$keys/kept" "$keys/ignored"
# shellcheck disable=SC2016 # zsh expands the script's variables, not bash
out=$(cd "$keys" && env -i HOME="$HOME" zsh -lic '
    bindkey "^T"; bindkey "\ec"; bindkey "^R"; bindkey "^I"; whence -w z
    print -r "strategy=${(j:,:)ZSH_AUTOSUGGEST_STRATEGY}"
    bindkey | grep -q atuin-up-search && print -r up=atuin
    print -r "files=$(eval "$FZF_CTRL_T_COMMAND" | sort | paste -sd , -)"
    print -r "dirs=$(eval "$FZF_ALT_C_COMMAND" | sort | paste -sd , -)"' </dev/null 2>&1) || out=
rm -rf "$keys"
if ! grep -qxF '"^T" fzf-file-widget' <<<"$out" || ! grep -qxF '"^[c" fzf-cd-widget' <<<"$out" ||
    ! grep -qxF '"^I" fzf-completion' <<<"$out" || grep -q fzf-history-widget <<<"$out" ||
    ! grep -qxF 'z: function' <<<"$out"; then
    echo "::error::zsh -li lacks fzf's Ctrl+T, Alt+C or Tab, or zoxide's z, or gives fzf Ctrl+R: $out"
    fail=1
fi
if ! grep -qxF '"^R" atuin-search' <<<"$out" || ! grep -qx 'strategy=atuin' <<<"$out" ||
    grep -qx 'up=atuin' <<<"$out"; then
    echo "::error::zsh -li lacks atuin's Ctrl+R, suggests from more than atuin, or gives it Up: $out"
    fail=1
fi
if ! grep -qx 'files=.gitignore,kept' <<<"$out" || ! grep -qx 'dirs=sub/' <<<"$out"; then
    echo "::error::fzf's lists are not fd's, less what git ignores: $out"
    fail=1
fi

# prompt COMMAND SCREENS runs COMMAND in zsh -i, and checks that the resets come before each of its
# three prompts, the stand-in's line, COMMAND and exit. The alternate screen's reset, after ESC 7
# and the resets, comes SCREENS times, and the resets once more after each.
prompt() {
    out=$(printf 'ssh() { return 255; }\n%s\nexit 0\n' "$1" | zsh -i 2>/dev/null)
    esc=$(printf '\033')
    modes=$(grep -o "$esc\\[?2031l" <<<"$out" | wc -l || :)
    screens=$(grep -o "$esc\\[?25h${esc}7$esc\\[?1049l$esc" <<<"$out" | wc -l || :)
    [ "$((modes))" = $((3 + $2)) ] && [ "$((screens))" = "$2" ] ||
        {
            echo "::error::zsh -i on '$1': $((modes)) resets and $((screens)) of the alternate" \
                "screen; want $((3 + $2)) and $2"
            fail=1
        }
}
prompt 'ssh ws' 1
prompt '(exit 255)' 0
prompt true 0
exit "$fail"
