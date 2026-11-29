package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/zadykian/ws/macos/roles/tunnel/daemon/settings"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/uapi"
)

// Run sets up the utun, then keeps the tunnel up until Stop, or until ctx ends. It logs why it
// ends with an error. The caller made the device and its utun, and closes them, which takes the
// address and the routes with them.
func (d *Daemon) Run(ctx context.Context) error {
	if err := d.start(ctx); err != nil {
		d.say("%v", err)
		return err
	}
	defer d.stop()
	d.say("started on %s, %s", d.Tun, d.set.Conf.Slot.Mac())
	d.choose(ctx)
	d.later(Tick, d.TickEvery)
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-d.Events:
			switch e {
			case Check:
				d.choose(ctx)
			case Tick:
				if d.replaced() {
					d.say("root's copy of ws is new; stops, for launchd to start the new one")
					return nil
				}
				d.tick(ctx)
				d.later(Tick, d.TickEvery)
			case Changed:
				d.later(Settled, d.ChangeWait)
			case Settled:
				d.settleChange(ctx)
			case Reload:
				if d.reload(ctx) {
					return nil
				}
			case Stop:
				return nil
			case Exited:
				d.say("wireguard-go has exited")
				return errors.New("wireguard-go has exited")
			}
		}
	}
}

// start reads the settings and gives the device its key, the utun its address, and ws's address a
// route into the utun.
func (d *Daemon) start(ctx context.Context) error {
	d.program, _ = d.programFile()
	d.trimLog()
	_ = d.run(ctx, "rm", "-f", d.Paths.State, d.Paths.State+".new") // a dead run's state would mislead status
	var err error
	if d.set, err = settings.ReadSettings(ctx, d.M, d.Paths); err != nil {
		return err
	}
	for _, w := range d.set.Warnings {
		d.say("%s", w)
	}
	if d.key, err = settings.ReadKey(d.M, d.Paths.Key); err != nil {
		return err
	}
	s := d.set.Conf.Slot
	address := s.Mac().String()
	text, err := uapi.SetPrivateKey(d.key)
	if err == nil {
		err = d.Dev.IpcSet(text)
	}
	if err == nil {
		err = d.run(ctx, "ifconfig", d.Tun, "inet", address+"/32", address, "alias")
	}
	if err == nil {
		err = d.run(ctx, "ifconfig", d.Tun, "up")
	}
	if err == nil {
		err = d.run(ctx, "route", "-q", "-n", "add", "-inet", s.Server().String()+"/32", "-interface", d.Tun)
	}
	if err != nil {
		return fmt.Errorf("cannot set up %s: %w", d.Tun, err)
	}
	d.since, d.peerConf = d.Now(), d.set.Conf
	return nil
}

// replaced tells whether a new file took the place of the program since start.
// A bootstrap that stops between the unit of /usr/local/bin/ws and launchd's restart leaves it so.
func (d *Daemon) replaced() bool {
	if d.program == nil {
		return false
	}
	now, err := d.programFile()
	return err == nil && !os.SameFile(d.program, now)
}

// stop removes the state file, which says that the daemon runs. It leaves its rejects, which may
// be another daemon's too, or hold a network that it could not route: the Yielder removes them.
func (d *Daemon) stop() {
	_ = d.run(context.Background(), "rm", "-f", d.Paths.State, d.Paths.State+".new")
	d.say("stopped")
}
