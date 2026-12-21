package aptcache

import "github.com/zadykian/ws/ubuntu/guestsockets"

// Sockets are each guest's socket to acng, whose service is a proxy to acng's port.
const Sockets = guestsockets.Prefix("ws-apt-cache")
