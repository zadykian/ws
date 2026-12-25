package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/values"
)

// diskID matches macOS's name of a whole disk, which it gives anew at each plug.
var diskID = regexp.MustCompile(`^disk[0-9]+$`)

// disk is a whole disk of the Mac, as diskutil describes it.
type disk struct {
	id, model, bus string
	size           int64
	external       bool
	// holds names each volume on the disk, or a partition's type where macOS reads no volume there.
	holds []string
	// uuids are those of the partitions and volumes, which tell the disk from its twin.
	uuids []string
}

func (d disk) String() string {
	return fmt.Sprintf("%s, %s, %s", d.id, d.model, gigabytes(d.size))
}

// held says what the disk holds, for the person who is about to lose it.
func (d disk) held() string {
	if len(d.holds) == 0 {
		return "no volume"
	}
	return values.List(d.holds)
}

// is holds where d is the disk that e described, whatever its number is now.
func (d disk) is(e disk) bool {
	return d.model == e.model && d.size == e.size && slices.Equal(d.holds, e.holds) && slices.Equal(d.uuids, e.uuids)
}

// stickDisks returns the disks that diskutil reports as external, physical and USB.
func stickDisks(ctx context.Context, m effect.Machine) ([]disk, error) {
	external, err := diskList(ctx, m, "external", "physical")
	if err != nil {
		return nil, err
	}
	// An APFS volume of a stick is a virtual disk's, which the list above leaves out.
	all, err := diskList(ctx, m)
	if err != nil {
		return nil, err
	}
	var disks []disk
	for _, whole := range external.at("WholeDisks").Items {
		d, err := describe(ctx, m, whole.Text)
		if err != nil {
			return nil, err
		}
		if d.external && d.bus == "USB" {
			d.contents(all.at("AllDisksAndPartitions").Items)
			disks = append(disks, d)
		}
	}
	return disks, nil
}

func diskList(ctx context.Context, m effect.Machine, of ...string) (plistNode, error) {
	out, err := m.Run(ctx, "diskutil", append([]string{"list", "-plist"}, of...)...)
	if err != nil {
		return plistNode{}, fmt.Errorf("cannot list the Mac's disks: %w", err)
	}
	list, err := plistTop(out)
	if err != nil {
		return plistNode{}, fmt.Errorf("cannot read diskutil's list of the disks: %w", err)
	}
	return list, nil
}

// describe reads the disk id but its contents.
func describe(ctx context.Context, m effect.Machine, id string) (disk, error) {
	out, err := m.Run(ctx, "diskutil", "info", "-plist", id)
	if err != nil {
		return disk{}, fmt.Errorf("cannot read %s: %w", id, err)
	}
	info, err := plistTop(out)
	if err != nil {
		return disk{}, fmt.Errorf("cannot read diskutil's answer for %s: %w", id, err)
	}
	// The registry's name holds the maker too: "SanDisk Ultra Media", where the media's is "Ultra".
	model := cmp.Or(strings.TrimSuffix(info.at("IORegistryEntryName").Text, " Media"), info.at("MediaName").Text)
	return disk{id: id, model: model, bus: info.at("BusProtocol").Text, size: info.at("Size").number(),
		external: info.at("Internal").XMLName.Local == "false" && info.at("VirtualOrPhysical").Text != "Virtual"}, nil
}

// contents reads the disk's volumes from diskutil's list of every disk, those of an APFS container
// on one of its partitions too.
func (d *disk) contents(all []plistNode) {
	hold := func(part plistNode, name string) {
		d.holds = append(d.holds, name)
		d.uuids = append(d.uuids, part.at("DiskUUID").Text+"/"+part.at("VolumeUUID").Text)
	}
	i := slices.IndexFunc(all, func(n plistNode) bool { return n.at("DeviceIdentifier").Text == d.id })
	if i < 0 {
		return
	}
	// A disk with no partition table is one volume itself.
	for _, part := range append([]plistNode{all[i]}, all[i].at("Partitions").Items...) {
		switch name, volumes := part.at("VolumeName").Text, apfsVolumes(all, part.at("DeviceIdentifier").Text); {
		case name != "":
			hold(part, fmt.Sprintf("%q", name))
		case len(volumes) > 0:
			for _, v := range volumes {
				hold(v, fmt.Sprintf("%q", v.at("VolumeName").Text))
			}
		case part.at("DeviceIdentifier").Text != d.id:
			hold(part, fmt.Sprintf("a partition of type %q", part.at("Content").Text))
		}
	}
}

// apfsVolumes returns the volumes of the APFS container that the partition id stores, if it does.
func apfsVolumes(all []plistNode, id string) []plistNode {
	for _, container := range all {
		for _, store := range container.at("APFSPhysicalStores").Items {
			if store.at("DeviceIdentifier").Text == id {
				return container.at("APFSVolumes").Items
			}
		}
	}
	return nil
}

// pickDisk returns the stick's disk: the one called id, or with no id the Mac's one external USB
// disk.
func pickDisk(ctx context.Context, m effect.Machine, id string) (disk, error) {
	disks, err := stickDisks(ctx, m)
	if err != nil {
		return disk{}, err
	}
	if id != "" {
		i := slices.IndexFunc(disks, func(d disk) bool { return d.id == id })
		if i >= 0 {
			return sameDisk(disks, disks[i])
		}
		d, err := describe(ctx, m, id)
		if err != nil {
			return disk{}, err
		}
		where := "internal or virtual"
		if d.external {
			where = "external"
		}
		return disk{}, fmt.Errorf("%s, is %s on %s, not an external, physical USB disk: pass the stick's, as "+
			"diskutil list external physical names it", d, where, cmp.Or(d.bus, "no bus"))
	}
	switch len(disks) {
	case 0:
		return disk{}, errors.New("the Mac has no external USB disk: plug the stick in")
	case 1:
		return disks[0], nil
	}
	var each []string
	for _, d := range disks {
		each = append(each, fmt.Sprintf("%s, holding %s", d, d.held()))
	}
	return disk{}, fmt.Errorf("the Mac has %d external USB disks: pass the stick's by --disk:\n%s", len(disks),
		strings.Join(each, "\n"))
}

// confirmErase asks before the disk's erase, at a terminal alone, and takes y for a yes. It shows
// what tells the stick from a drive of the person's.
func confirmErase(ctx context.Context, c *cobra.Command, p enginecli.Env, d disk) error {
	if !p.Console.IsTerminal() {
		return fmt.Errorf("no terminal to ask on before the erase of %s, so nothing is erased: run it at a terminal, "+
			"or pass --volume", d)
	}
	if err := say(c, "%s, holds %s. The erase takes all of it.", d, d.held()); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.ErrOrStderr(), "Erase %s for the installer? [y/N]: ", d.id); err != nil {
		return err
	}
	answer, err := readLine(ctx, c.InOrStdin())
	if err != nil {
		return fmt.Errorf("no answer on the erase of %s, so nothing is erased: %w", d.id, err)
	}
	if answer = strings.ToLower(answer); answer != "y" && answer != "yes" {
		return fmt.Errorf("%s keeps what it holds: nothing is erased", d.id)
	}
	return nil
}

// eraseDisk erases the disk that the person said y to, as an MBR with one FAT32 volume named
// CIDATA, and returns the volume. It finds the disk again first, as minutes may have passed, and
// another may have taken the number at a plug.
func eraseDisk(ctx context.Context, m effect.Machine, asked disk) (volume, error) {
	disks, err := stickDisks(ctx, m)
	if err != nil {
		return volume{}, err
	}
	d, err := sameDisk(disks, asked)
	if err != nil {
		return volume{}, err
	}
	if err := m.Pass(ctx, false, "diskutil", "eraseDisk", "FAT32", "CIDATA", "MBRFormat", d.id); err != nil {
		return volume{}, fmt.Errorf("cannot erase %s: %w: close what uses the disk, then run it again, or "+
			"take another stick", d.id, err)
	}
	return mounted(ctx, m, d.id+"s1")
}

// sameDisk returns the one of disks that is asked, whatever its number is now.
func sameDisk(disks []disk, asked disk) (disk, error) {
	disks = slices.DeleteFunc(slices.Clone(disks), func(d disk) bool { return !d.is(asked) })
	switch len(disks) {
	case 0:
		return disk{}, fmt.Errorf("%s is gone or changed since the question, so nothing is erased: plug it in and run it "+
			"again", asked)
	case 1:
		return disks[0], nil
	}
	return disk{}, fmt.Errorf("%d disks look like %s, so nothing is erased: leave the stick alone plugged in",
		len(disks), asked)
}
