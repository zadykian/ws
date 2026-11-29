# agent

The `agent` role keeps each guest's SSH key on its host, which serves it to the guest by an ssh
agent. A guest's root signs while the guest runs, but holds no copy to take elsewhere. Its Go is
in this directory, and its commands are `ws ubuntu host agent`.

## ws's agent

On a host with no TPM, `ws ubuntu host agent serve NAME` serves a key that the host's key seals.
systemd opens the seal by `LoadCredentialEncrypted=`, and gives the service the key as the file
NAME of `$CREDENTIALS_DIRECTORY`. The command parses it, takes the one socket that systemd passes,
and answers each connection there until SIGTERM. `--comment` names the key in the agent's list,
as its `.pub` does.

The agent lists its one key and signs with it. It refuses to add, remove, lock or unlock a key.
So `ssh-add -D` or a lock in a guest stops none of that guest's own signing.

- **Not OpenSSH's `ssh-agent`:** it drops a peer whose uid is neither 0 nor its own, and a
  guest's proxy connects as the guest's id, which has no user.
- **Not the keyring of `golang.org/x/crypto`:** it takes `ssh-add -D` and a lock, so a guest's
  root would stop its own signing until a restart.
