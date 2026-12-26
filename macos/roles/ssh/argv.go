package ssh

import (
	"net/netip"
	"strings"
)

// session is what an ssh does with the socket of ws's ControlPath.
type session struct {
	// rides says that it takes a live connection's socket, and shares that its own login makes one.
	rides, shares bool
}

// valued are the flags of ssh(1) that take a value.
const valued = "BbcDEeFIiJLlmOoPpQRSWw"

// sessionOf reads an ssh's arguments, split at spaces as ps prints them. A run that prints or ends a
// connection, or has a socket of its own or none, neither rides nor shares.
func sessionOf(args []string) session {
	s := session{rides: true, shares: true}
	host, master := "", ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			continue
		}
		if len(arg) < 2 || arg[0] != '-' {
			// ssh reads options after the host too, up to the command.
			if host != "" {
				break
			}
			host = arg[strings.LastIndex(arg, "@")+1:]
			continue
		}
		at := strings.IndexAny(arg[1:], valued) + 1
		if at == 0 {
			at = len(arg) - 1
		}
		if strings.ContainsAny(arg[1:at+1], "GMOQSV") {
			return session{}
		}
		if !strings.Contains(valued, arg[at:at+1]) {
			continue
		}
		value := arg[at+1:]
		if value == "" && i+1 < len(args) {
			i++
			value = args[i]
		}
		if arg[at] != 'o' {
			continue
		}
		key, value, _ := strings.Cut(value, "=")
		// ssh takes KEY VALUE and KEY = VALUE too, which ps prints as words of their own.
		for value = strings.TrimPrefix(value, "="); value == "" && i+1 < len(args); {
			i++
			value = strings.TrimPrefix(args[i], "=")
		}
		switch strings.ToLower(key) {
		case "controlpath":
			return session{}
		case "controlmaster":
			if master == "" {
				master = strings.ToLower(value)
			}
		case "hostname":
			if !asRead(value) {
				return session{}
			}
		}
	}
	if host != strings.ToLower(host) {
		return session{}
	}
	switch master {
	case "", "auto", "autoask":
		return s
	case "no", "false":
		return session{rides: true}
	}
	return session{}
}

// asRead reports that ssh takes the address as it stands. It lowers a name's case and writes an
// address anew after it has read its config, so the %C of any other differs there from ControlPath's.
func asRead(address string) bool {
	last := address[strings.LastIndex(address, ".")+1:]
	if strings.Contains(address, ":") || last != "" && last[0] >= '0' && last[0] <= '9' {
		a, err := netip.ParseAddr(address)
		return err == nil && a.String() == address
	}
	return address == strings.ToLower(address)
}
