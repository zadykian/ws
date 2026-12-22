// Package gitproxy is the gitproxy role: a git proxy a guest, which adds the host's tokens to the
// guest's calls to GitHub. Its daemon is in daemon.
package gitproxy

import "github.com/zadykian/ws/ubuntu/guestsockets"

// Sockets are each guest's socket, whose service is the guest's git proxy.
const Sockets = guestsockets.Prefix("ws-git-proxy")
