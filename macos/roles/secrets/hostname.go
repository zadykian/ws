package secrets

import (
	"context"
	"fmt"

	"github.com/zadykian/ws/internal/sshcfg"
)

// Hostname is the hostname of the server that the Mac names name, which serves as its profile. A
// profile gives it, where that profile alone holds the key of host.NAME in home's known_hosts
// under its own label. fnox.toml holds no host's label, as a host opens it by the fleet key. Else
// ask reads it from the server, as add does by ssh.
func (c *Clone) Hostname(ctx context.Context, home, name string, ask func(context.Context) (string, error)) (string, error) {
	f, err := readFiles(c.M, c.Dir)
	if err != nil {
		return "", err
	}
	if _, ok := f[SharedFile]; !ok {
		return "", errNotSetUp
	}
	key, err := HostKey(ctx, c.M, home, sshcfg.HostOf(name))
	if err != nil {
		return "", err
	}
	var labels []string
	for _, file := range profileFiles(f) {
		r, err := Recipients(f[file], ProfileProvider)
		if err != nil {
			return "", fmt.Errorf("%s: %w", file, err)
		}
		label := profileFileName.FindStringSubmatch(file)[1]
		if key != "" && r[label] == key {
			labels = append(labels, label)
		}
	}
	hostname := ""
	if len(labels) == 1 {
		hostname = labels[0]
	} else if hostname, err = ask(ctx); err != nil {
		return "", err
	}
	if err := CheckHostname(hostname); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return hostname, nil
}
