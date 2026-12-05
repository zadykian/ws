package wire

import "slices"

// OpReload is the operation that reads the limits again and attaches each guest that has a
// directory. Only the host's root may call it.
const OpReload = "reload"

// ReloadRequest asks reload for a check alone: it changes nothing and names the guests that lack
// a listener.
type ReloadRequest struct {
	Check bool `json:"check,omitempty"`
}

// Limits are the service's bounds, as reload shows them. The spans are in seconds. Bridge is the
// bridge's address with its prefix, and Reserved the listed guests' addresses, which no fork takes.
type Limits struct {
	Running     int      `json:"running"`
	Total       int      `json:"total"`
	Depth       int      `json:"depth"`
	IdleSeconds int      `json:"idle_seconds"`
	KeepSeconds int      `json:"keep_seconds"`
	Bridge      string   `json:"bridge"`
	Reserved    []string `json:"reserved,omitempty"`
}

// Equal reports whether l and o hold the same bounds and addresses.
func (l Limits) Equal(o Limits) bool {
	return l.Running == o.Running && l.Total == o.Total && l.Depth == o.Depth && l.IdleSeconds == o.IdleSeconds &&
		l.KeepSeconds == o.KeepSeconds && l.Bridge == o.Bridge && slices.Equal(l.Reserved, o.Reserved)
}

// ReloadReply is reload's reply: the limits now held, the names that have a listener, and the
// instances that hold an id and a directory but lack one.
type ReloadReply struct {
	Limits    Limits   `json:"limits"`
	Listeners []string `json:"listeners"`
	Missing   []string `json:"missing,omitempty"`
}
