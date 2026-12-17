# shellcheck shell=bash
# The client job's check of ws's login key, which 56-keys.sh sources before git's. The runner runs
# no sshd, so ssh -G is the proof.
#
# shellcheck disable=SC2154 # error is 56-keys.sh's
ws=/etc/ws/ssh_config

# ssh -G gives ws those three settings, a path from the home by ~/.
got=$(ssh -T -G ws | awk '$1 ~ /^identit(iesonly|yagent|yfile)$/' | sed "s|^\([a-z]*\) $HOME/|\1 ~/|")
want=$(printf '%s\n' 'identitiesonly yes' 'identityagent ~/.ssh/seward.sock' 'identityfile ~/.ssh/ws-auth.pub')
[ "$got" = "$want" ] || error "ssh -G ws gives '$got', not '$want'"
# No block of the file holds a file key's UseKeychain or AddKeysToAgent.
! grep -qE '^    (UseKeychain|AddKeysToAgent) ' "$ws" || error "$ws holds a file key's lines"
