package wire

// OpReload is the operation that reads the limits again and attaches each guest that has a
// directory. Only the host's root may call it.
const OpReload = "reload"

// ReloadRequest asks reload for a check alone: it changes nothing and names the guests that lack
// a listener.
type ReloadRequest struct {
	Check bool `json:"check,omitempty"`
}

// Limits are the service's bounds, as reload shows them. The spans are in seconds.
type Limits struct {
	Running     int `json:"running"`
	Total       int `json:"total"`
	Depth       int `json:"depth"`
	IdleSeconds int `json:"idle_seconds"`
	KeepSeconds int `json:"keep_seconds"`
}

// ReloadReply is reload's reply: the limits now held, the names that have a listener, and the
// instances that hold an id and a directory but lack one.
type ReloadReply struct {
	Limits    Limits   `json:"limits"`
	Listeners []string `json:"listeners"`
	Missing   []string `json:"missing,omitempty"`
}
