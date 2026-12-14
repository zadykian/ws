package ikeward

import (
	"path"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/values"
)

// Values is values.VPNFile from the VPN's inputs, by lookup, in the run of the secrets task, which
// sets each. The file carries the switch to a run without the task, which keeps it. The task writes
// it where host's WS_VPN is true and WS_VPN_P12 is set, and removes it otherwise. host is the host's
// own file, whose networks no floor may overlap. The file shows no diff, as the secrets give it.
func Values(m effect.Machine, host values.Host, lookup func(string) (string, bool)) ([]resource.Resource, error) {
	p12, p12Set := lookup(ikewardinstall.P12Var)
	dns, dnsSet := lookup(ikewardinstall.DNSVar)
	domains, domainsSet := lookup(ikewardinstall.DomainsVar)
	floors, floorsSet := lookup(ikewardinstall.FloorsVar)
	if !p12Set && !dnsSet && !domainsSet && !floorsSet {
		return nil, nil
	}
	if !host.Ikeward.VPN || strings.TrimSpace(p12) == "" {
		return []resource.Resource{file.Absent{M: m, Path: values.VPNFile}}, nil
	}
	v := values.VPN{DNS: strings.TrimSpace(dns), Domains: strings.Fields(domains), Floors: strings.Fields(floors)}
	if err := v.Check(host); err != nil {
		return nil, err
	}
	text, err := yaml.Marshal(v)
	if err != nil {
		return nil, err
	}
	content := append([]byte(file.Header("#")+"\n"), text...)
	return []resource.Resource{
		file.Dir{M: m, Path: path.Dir(values.VPNFile), Mode: 0o755, CreateOnly: true},
		file.File{M: m, Path: values.VPNFile, Mode: 0o600, Content: content, Secret: true},
	}, nil
}
