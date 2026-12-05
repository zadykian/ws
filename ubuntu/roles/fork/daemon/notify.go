package daemon

import "net"

// NotifyReady tells systemd that the service is up, as sd_notify(3) does: a datagram READY=1 to the
// socket that NOTIFY_SOCKET names, where a leading @ means an abstract one. systemd's notify type
// holds a start, or a restart, until it comes, so the next unit finds the sockets there. It sends
// nothing where the unit is no notify type, which names no socket.
func NotifyReady(socket string) error {
	if socket == "" {
		return nil
	}
	conn, err := net.Dial("unixgram", socket)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_, err = conn.Write([]byte("READY=1"))
	return err
}
