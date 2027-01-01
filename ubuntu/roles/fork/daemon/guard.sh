#!/usr/bin/env bash
# Prints each git worktree below the directory $1: its path, the count of its repository's commits
# since the birth $2, in Unix seconds, and its git status. A NUL ends each, and one more ends the
# worktree. guard.go runs it in a fork, and reads no answer of a run that fails.
set -euo pipefail
shopt -s inherit_errexit
export LC_ALL=C

# The birth's own second is the parent's, and ctime tells, as a command may set any other time.
young=(-newerct "@$2.999999999")
# Memory holds the lists, so that the search runs on a full pool, where clean forks must still go.
lists=$(mktemp -d "${TMPDIR:-/dev/shm}/ws-guard.XXXXXX")

# stopped ends the run, whose standard error is fd 3. Of one that fails, it prints the .git at hand
# and the fault.
stopped() {
    local code=$?
    if ((code)) && [[ -n ${hit-} ]]; then
        printf '%s: %s\n' "$hit" "$(<"$lists/fault")" >&3
    fi
    rm -rf "$lists"
}
exec 3>&2
trap stopped EXIT

# g runs git on the .git of $dir, so that git climbs from a broken one to no repository above it.
# It writes no index, starts no fsmonitor, and reads a repository of any owner.
g() {
    git -c safe.directory='*' -c core.fsmonitor=false --no-optional-locks -C "$dir" --git-dir="$dir/.git" "$@"
}

# search writes what find prints to the file $1. find fails where a directory goes as it reads, so
# it has three tries.
search() {
    local out=$1
    shift
    find "$@" >"$out" || find "$@" >"$out" || find "$@" >"$out"
}

# unchanged fails the run, for the reason $1, where anything changed since the birth in the
# directories after it, or below.
unchanged() {
    local why=$1
    shift
    search "$lists/changed" -H "$@" -xdev "${young[@]}" -print -quit
    if [[ -s $lists/changed ]]; then
        printf '%s, and %s changed since the birth\n' "$why" "$(<"$lists/changed")" >&2
        exit 1
    fi
}

# homes sets $homes to $dir and the git directory of $hit, which lies elsewhere where .git is a file
# or a link: a commit there changes nothing in $dir.
homes() {
    local at=$hit
    homes=("$dir")
    if [[ -f $hit ]]; then
        at=$(<"$hit")
        at=${at#gitdir: }
        [[ $at == /* ]] || at=$dir/$at
    fi
    [[ ! -d $at ]] || homes+=("$at")
}

# reads reads the repository of $hit: $common and $top, and into lists its status and its unpushed
# commits. As a condition it runs with no errexit, so each read returns its own fault.
reads() {
    local bare
    common=$(g rev-parse --path-format=absolute --git-common-dir) || return
    bare=$(g rev-parse --is-bare-repository) || return
    top=$dir
    : >"$lists/status" || return
    if [[ $bare == false ]]; then
        top=$(g rev-parse --show-toplevel) || return
        g status --porcelain=v1 -z --untracked-files=all >"$lists/status" || return
    fi
    [[ -n ${counted[$common]-} ]] || g rev-list --all --not --remotes >"$lists/unpushed"
}

# count sets $commits to the count of the commits of $common that no remote holds and whose object
# was written since the birth. An object's time is its loose file's, or its pack's index's. It may
# lie in a repository that this one borrows from, which git names as an alternate.
count() {
    local index stores
    commits=0
    sort -o "$lists/unpushed" "$lists/unpushed"
    [[ -s $lists/unpushed ]] || return 0
    g -c core.quotePath=false count-objects -v | sed -n 's/^alternate: //p' >"$lists/stores"
    mapfile -t stores <"$lists/stores"
    stores+=("$common/objects")
    # A gc moves an object from a loose file to a pack, so the packs come last.
    search "$lists/loose" -H "${stores[@]}" -mindepth 2 -maxdepth 2 -type f "${young[@]}" -printf '%P\n'
    tr -d / <"$lists/loose" | sort | comm -12 "$lists/unpushed" - >"$lists/own"
    search "$lists/packs" -H "${stores[@]}" -mindepth 2 -maxdepth 2 -name '*.idx' "${young[@]}" -print0
    while IFS= read -r -d '' index; do
        g show-index <"$index" | cut -d ' ' -f 2 | comm -12 "$lists/unpushed" - >>"$lists/own"
    done <"$lists/packs"
    commits=$(sort -u "$lists/own" | wc -l)
}

# A .git that is a file comes last, as a linked worktree's is: the commits count once, on the first
# hit of their repository. A directory comes before those below it.
search "$lists/hits" "$1" -xdev -name .git -prune \( -type f -printf '2%h\0' -o -printf '1%h\0' \)
sort -z -o "$lists/hits" "$lists/hits"
mapfile -d '' -t dirs <"$lists/hits"
declare -A counted=()
for dir in "${dirs[@]}"; do
    dir=${dir#?}
    dir=${dir:-/}
    hit=${dir%/}/.git
    exec 2>"$lists/fault"
    if ! reads 2>"$lists/unread"; then
        homes
        unchanged "git does not read it: $(<"$lists/unread")" "${homes[@]}"
        continue
    fi
    commits=0
    if [[ -z ${counted[$common]-} ]]; then
        counted[$common]=1
        count
    fi
    # A copy of a submodule's directory still names the submodule as its worktree.
    [[ $top == "$dir" ]] || unchanged "its worktree is $top" "$dir"
    printf '%s\0%s\0' "$top" "$commits"
    cat "$lists/status"
    printf '\0'
done
