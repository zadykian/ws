package host

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// forkTables holds the cases of Incus's filter of a fork's addresses, on a fork that main runs. The
// ACL drops a ping of the host, so the fork reaches the bridge's resolver alone.
func forkTables(t *testing.T) {
	dropping(t, "t1")
	ctx := t.Context()
	e2e.Must(t, "a labelled fork of main runs true", booting(inMain("/usr/local/bin/fork", "--label", "t1", "--", "true")...))
	name, err := labelled(ctx, "t1")
	halt(t, err)
	uid, err := text(ctx, "incus", "config", "get", name, "user.ws.uid")
	halt(t, err)
	n, err := strconv.Atoi(uid)
	halt(t, err)
	port := fmt.Sprintf("ws-f%d", n-900000)
	addr, err := text(ctx, "incus", "config", "device", "get", name, "eth0", "ipv4.address")
	halt(t, err)
	resolver, err := text(ctx, "incus", "network", "get", "incusbr0", "dns.nameservers")
	halt(t, err)
	resolver, _, _ = strings.Cut(resolver, ",")
	second := addr[:strings.LastIndex(addr, ".")+1] + "5"
	f := filter{fork: name, port: port, addr: addr}

	// The name holds the port that main's last shell run printed, as the proof compares names.
	e2e.Check(t, "the fork's port is ws-f99999", printing(port, "incus", "config", "device", "get", name, "eth0", "host_name"))
	e2e.Check(t, "20 the NIC of "+name+" holds ws-egress", egressACL(name))
	e2e.Check(t, "Incus lets the fork send from its address alone", f.filtered)
	e2e.Check(t, "the fork reaches the bridge's resolver from its own address",
		ran("incus", "exec", name, "--", "nc", "-z", "-w", "5", resolver, "53"))
	e2e.Must(t, "the fork takes a second address", ran("incus", "exec", name, "--", "ip", "address", "add", second+"/24", "dev", "eth0"))
	e2e.Check(t, "a connection from the second address gets no answer", func(ctx context.Context) error {
		if err := refused(e2e.Run(ctx, "incus", "exec", name, "--", "nc", "-z", "-w", "3", "-s", second, resolver, "53")); err != nil {
			return fmt.Errorf("want no answer from %s to %s: %w", second, resolver, err)
		}
		return nil
	})
	e2e.Must(t, "the fork drops the second address", ran("incus", "exec", name, "--", "ip", "address", "del", second+"/24", "dev", "eth0"))
	e2e.Must(t, "the guests' way out reloads", ran("systemctl", "reload", "incus-guest-out.service"))
	e2e.Check(t, "Incus's rules outlive the reload", f.filtered)
	e2e.Check(t, "the fork reaches the resolver after the reload", ran("incus", "exec", name, "--", "nc", "-z", "-w", "5", resolver, "53"))
	e2e.Check(t, "the plan is empty beside the running fork", hostPlan)
	e2e.Must(t, "Incus stops the fork alone", ran("incus", "stop", "--force", name))
	e2e.Check(t, "Incus takes the stopped fork's rules away", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, e2e.Step, f.gone)
	})
	e2e.Check(t, "the plan is empty after the stop", hostPlan)
	kept := printing(addr, "incus", "config", "device", "get", name, "eth0", "ipv4.address")
	e2e.Check(t, "the stopped fork keeps its address", kept)
	e2e.Must(t, "the fork starts again", booting(inMain(ws, "ubuntu", "guest", "fork", "start", name)...))
	e2e.Check(t, "the started fork keeps its address", kept)
	e2e.Check(t, "Incus holds the started fork to it", f.filtered)
	e2e.Check(t, "the fork reaches the resolver from it again",
		ran("incus", "exec", name, "--", "nc", "-z", "-w", "5", "-s", addr, resolver, "53"))
	drop(ctx, "t1")
	e2e.Check(t, "the plan is empty after the removal", hostPlan)
}

// filter is a fork's port on the bridge and its one address.
type filter struct {
	fork, port, addr string
}

// filtered holds where Incus's chain of the fork's frames drops one from another address, in ARP
// too.
func (f filter) filtered(ctx context.Context) error {
	chain, err := text(ctx, "nft", "list", "chain", "bridge", "incus", "in."+f.fork+".eth0")
	if err != nil {
		return err
	}
	for _, rule := range []string{
		fmt.Sprintf("iifname %q ip saddr != %s drop", f.port, f.addr),
		fmt.Sprintf("iifname %q arp saddr ip != %s drop", f.port, f.addr),
	} {
		if !strings.Contains(chain, rule) {
			return fmt.Errorf("the chain in.%s.eth0 lacks the rule %q; it holds:\n%s", f.fork, rule, chain)
		}
	}
	return nil
}

// gone holds where Incus's table lists, and holds no chain of the fork's.
func (f filter) gone(ctx context.Context) error {
	table, err := text(ctx, "nft", "list", "table", "bridge", "incus")
	if err != nil {
		return err
	}
	if strings.Contains(table, "chain in."+f.fork+".eth0 {") {
		return fmt.Errorf("the table of Incus still holds the chain in.%s.eth0", f.fork)
	}
	return nil
}
