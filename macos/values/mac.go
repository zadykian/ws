package values

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/etcws"
)

// MacFile is the Mac's own values file, root's: the keys of the Mac itself, beside the servers'.
const MacFile = etcws.Dir + "/values.yml"

// VPNKey is the Mac's switch of the VPN's profile.
const VPNKey = "WS_VPN"

// Mac is the Mac's own values, each by its default where the file gives none.
type Mac struct {
	// VPN is WS_VPN: whether the Mac takes the VPN's profile, true by default.
	VPN bool
}

// ParseMac reads the text of the Mac's own file, a KEY: value a line as a server's file. It reports
// an unknown key, a key given twice and a value of the wrong form.
func ParseMac(text string) (Mac, []Error) {
	mac := Mac{VPN: true}
	pairs, errs := entries(text)
	for _, e := range pairs {
		switch {
		case e.key != VPNKey:
			errs = append(errs, Error{e.line, "unknown key " + e.key})
		case e.err != "":
			errs = append(errs, Error{e.line, e.err})
		case e.value == "" || e.value == "true":
			mac.VPN = true
		case e.value == "false":
			mac.VPN = false
		default:
			errs = append(errs, Error{e.line, fmt.Sprintf("%s=%s is not true or false", e.key, e.value)})
		}
	}
	return mac, errs
}

// LoadMac reads the Mac's own file at file. A Mac with no file takes each key's default.
func LoadMac(m effect.Machine, file string) (Mac, error) {
	text, err := m.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Mac{VPN: true}, nil
	}
	if err != nil {
		return Mac{}, err
	}
	mac, errs := ParseMac(string(text))
	if err := inFile(file, errs); err != nil {
		return Mac{}, err
	}
	return mac, nil
}
