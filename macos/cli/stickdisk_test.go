package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const eraseCall = "run diskutil eraseDisk FAT32 CIDATA MBRFormat "

// macDisks are the disks of a test's Mac: the plist of each in diskutil's list, and of its info.
type macDisks struct {
	external []string // the ids of diskutil list external physical
	list     string
	info     map[string]string
}

// sandisk is a stick at the id, whose volume uuid it holds.
func sandisk(id, uuid string) macDisks {
	return macDisks{[]string{id}, `<dict><key>DeviceIdentifier</key><string>` + id + `</string><key>Partitions</key><array>
		<dict><key>Content</key><string>Windows_FAT_32</string><key>DeviceIdentifier</key><string>` + id + `s1</string>
		<key>VolumeName</key><string>PHOTOS</string><key>VolumeUUID</key><string>` + uuid + `</string></dict>
		<dict><key>Content</key><string>Linux</string><key>DeviceIdentifier</key><string>` + id + `s2</string></dict>
	</array></dict>`, map[string]string{id: wholeInfo("SanDisk Ultra", "USB", "false", 30_800_000_000)}}
}

func wholeInfo(model, bus, internal string, size int64) string {
	return fmt.Sprintf(`<key>BusProtocol</key><string>%s</string><key>Internal</key><%s/>
		<key>IORegistryEntryName</key><string>%s Media</string><key>Size</key><integer>%d</integer>
		<key>VirtualOrPhysical</key><string>Physical</string>`, bus, internal, model, size)
}

// backup is a person's drive on USB, whose volumes are an APFS container's, a disk of its own.
func backup(id string) macDisks {
	return macDisks{[]string{id}, `<dict><key>DeviceIdentifier</key><string>` + id + `</string><key>Partitions</key><array>
		<dict><key>Content</key><string>Apple_APFS</string><key>DeviceIdentifier</key><string>` + id + `s1</string></dict>
	</array></dict><dict><key>DeviceIdentifier</key><string>disk9</string><key>APFSPhysicalStores</key><array>
		<dict><key>DeviceIdentifier</key><string>` + id + `s1</string></dict></array><key>APFSVolumes</key><array>
		<dict><key>VolumeName</key><string>Time Machine</string></dict>
		<dict><key>VolumeName</key><string>Work</string></dict></array></dict>`,
		map[string]string{id: wholeInfo("Samsung T7", "USB", "false", 2e12)}}
}

// inside is the Mac's own disk, disk0.
func inside() macDisks {
	return macDisks{nil, `<dict><key>DeviceIdentifier</key><string>disk0</string></dict>`,
		map[string]string{"disk0": wholeInfo("APPLE SSD AP0512Z", "Apple Fabric", "true", 500_277_792_768)}}
}

// thunderbolt is a disk that is external and physical, but not on USB.
func thunderbolt() macDisks {
	return macDisks{[]string{"disk7"}, `<dict><key>DeviceIdentifier</key><string>disk7</string></dict>`,
		map[string]string{"disk7": wholeInfo("Fast SSD", "PCI-Express", "false", 1e12)}}
}

// results are diskutil's answers for a Mac with the disks.
func results(disks ...macDisks) map[string]effecttest.Result {
	plist := func(top string) effecttest.Result {
		return effecttest.Result{Out: []byte(`<plist version="1.0"><dict>` + top + `</dict></plist>`)}
	}
	r := map[string]effecttest.Result{}
	var whole, list strings.Builder
	for _, d := range disks {
		for _, id := range d.external {
			whole.WriteString("<string>" + id + "</string>")
		}
		list.WriteString(d.list)
		for id, info := range d.info {
			r["diskutil info -plist "+id] = plist(info)
		}
	}
	r["diskutil list -plist external physical"] = plist("<key>WholeDisks</key><array>" + whole.String() + "</array>")
	r["diskutil list -plist"] = plist("<key>AllDisksAndPartitions</key><array>" + list.String() + "</array>")
	return r
}

// eraseFixture is stickFixture on a Mac with the disks, at a terminal.
func eraseFixture(t *testing.T, disks ...macDisks) (enginecli.Env, *effecttest.Machine) {
	t.Helper()
	p, m := stickFixture(t)
	for line, r := range results(disks...) {
		m.Results[line] = r
	}
	p.Console = &clitest.Console{Terminal: true}
	return p, m
}

// stickTyped runs servers stick with typed at the terminal.
func stickTyped(p enginecli.Env, typed string, args ...string) (status int, stdout, stderr string) {
	return clitest.Run(p, []*cobra.Command{Command(p)}, typed, append([]string{"macos", "servers", "stick"}, args...)...)
}

func TestStickErasesTheOneUSBDiskOnceAsked(t *testing.T) {
	t.Parallel()
	for typed, erases := range map[string]bool{"yes\n": true, "y\n": false, "YES\n": false, "\n": false, "n\n": false, "": false,
		"disk4\n": false} {
		p, m := eraseFixture(t, inside(), thunderbolt(), sandisk("disk4", "U1"))
		m.Results["diskutil eraseDisk FAT32 CIDATA MBRFormat disk4"] = effecttest.Result{}
		status, stdout, stderr := stickTyped(p, typed)
		if want := `disk4, SanDisk Ultra, 30.8 GB, holds "PHOTOS" and a partition of type "Linux". The erase takes all of it.` +
			"\nErase disk4 for the installer? (yes/no) [no]: "; !strings.Contains(stderr, want) {
			t.Errorf("typed %q: stderr %q; want the question %q", typed, stderr, want)
		}
		got := called(m, "run diskutil erase", "run /usr/bin/bsdtar -x")
		if !erases {
			if status != 1 || got != nil || !strings.Contains(stderr, "so nothing is erased") ||
				strings.Contains(stderr, "nothing changed") {
				t.Errorf("typed %q: status %d, calls %q, stderr %q; want nothing erased", typed, status, got, stderr)
			}
			continue
		}
		if status != 0 || len(got) != 2 || got[0] != eraseCall+"disk4" || !strings.Contains(stdout, "--volume /Volumes/CIDATA ") {
			t.Errorf("typed %q: status %d, calls %q, stdout %q, stderr %q; want disk4 erased, then the copy", typed, status,
				got, stdout, stderr)
		}
	}
}

// moving is a machine whose disks change once the ISO is checked, as while a download runs.
type moving struct {
	*effecttest.Machine
	then map[string]effecttest.Result
}

func (m moving) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := m.Machine.Run(ctx, name, args...)
	if name == "shasum" {
		for line, r := range m.then {
			m.Results[line] = r
		}
	}
	return out, err
}

func TestStickFindsTheDiskAgainBeforeTheErase(t *testing.T) {
	t.Parallel()
	bigger := sandisk("disk4", "U1")
	bigger.info = map[string]string{"disk4": wholeInfo("SanDisk Ultra", "USB", "false", 61_500_000_000)}
	for name, tc := range map[string]struct {
		then  []macDisks
		erase string
		want  string
	}{
		"another drive took its number": {[]macDisks{backup("disk4"), sandisk("disk5", "U1")}, "disk5", ""},
		"unplugged":                     {[]macDisks{inside()}, "", "is gone or changed since the question"},
		"another drive in its place":    {[]macDisks{backup("disk4")}, "", "is gone or changed"},
		"another stick of its make":     {[]macDisks{sandisk("disk4", "U2")}, "", "is gone or changed"},
		"another size":                  {[]macDisks{bigger}, "", "is gone or changed"},
		"a twin beside it":              {[]macDisks{sandisk("disk4", "U1"), sandisk("disk5", "U1")}, "", "2 disks look like disk4"},
	} {
		p, m := eraseFixture(t, inside(), sandisk("disk4", "U1"))
		for _, id := range []string{"disk4", "disk5"} {
			m.Results["diskutil eraseDisk FAT32 CIDATA MBRFormat "+id] = effecttest.Result{}
		}
		m.Results["diskutil info -plist disk5s1"] = m.Results["diskutil info -plist disk4s1"]
		p.Machine = moving{m, results(tc.then...)}
		status, _, stderr := stickTyped(p, "yes\n")
		var want []string
		if tc.erase != "" {
			want = []string{eraseCall + tc.erase}
		}
		if got := called(m, "run diskutil erase"); !slices.Equal(got, want) || !strings.Contains(stderr, tc.want) ||
			(status == 0) != (tc.erase != "") {
			t.Errorf("%s: status %d, erases %q, stderr %q; want %q and %q", name, status, got, stderr, want, tc.want)
		}
	}
}

func TestStickRefusesADiskBeforeAnyErase(t *testing.T) {
	t.Parallel()
	virtual := macDisks{nil, "", map[string]string{"disk8": strings.Replace(wholeInfo("Disk Image", "Disk Image", "false", 4e9),
		">Physical<", ">Virtual<", 1)}}
	small := sandisk("disk4", "U1")
	small.info = map[string]string{"disk4": wholeInfo("Old Stick", "USB", "false", 30_000_000)}
	for name, tc := range map[string]struct {
		disks []macDisks
		args  []string
		typed string
		piped bool
		want  string
	}{
		"none":             {disks: []macDisks{inside(), thunderbolt()}, want: "the Mac has no external USB disk: plug the stick in"},
		"several":          {disks: []macDisks{sandisk("disk4", "U1"), backup("disk6")}, want: "the Mac has 2 external USB disks: pass the stick's by --disk:\nws macos servers stick: disk4, SanDisk Ultra, 30.8 GB, holding \"PHOTOS\" and a partition of type \"Linux\"\nws macos servers stick: disk6, Samsung T7, 2000.0 GB, holding \"Time Machine\" and \"Work\"\n"},
		"the Mac's own":    {disks: []macDisks{inside(), sandisk("disk4", "U1")}, args: []string{"--disk", "disk0"}, want: "disk0, APPLE SSD AP0512Z, 500.3 GB, is internal or virtual on Apple Fabric, not an external, physical USB disk"},
		"not on USB":       {disks: []macDisks{thunderbolt()}, args: []string{"--disk", "disk7"}, want: "is external on PCI-Express, not"},
		"a disk image":     {disks: []macDisks{virtual}, args: []string{"--disk", "disk8"}, want: "is internal or virtual on Disk Image, not"},
		"no such disk":     {disks: []macDisks{inside()}, args: []string{"--disk", "disk5"}, want: "cannot read disk5"},
		"a partition":      {args: []string{"--disk", "disk4s1"}, want: "--disk disk4s1 is not a whole disk's name"},
		"two flags":        {args: []string{"--disk", "disk4", "--volume", "/Volumes/CIDATA"}, want: "pass one of them"},
		"twins":            {disks: []macDisks{sandisk("disk4", "U1"), sandisk("disk5", "U1")}, args: []string{"--disk", "disk5"}, want: "2 disks look like disk5"},
		"no terminal":      {disks: []macDisks{sandisk("disk4", "U1")}, typed: "yes\n", piped: true, want: "no terminal to ask on before the erase of disk4"},
		"too small a disk": {disks: []macDisks{small}, typed: "yes\n", want: "disk4 has 0.0 GB, and the installer needs"},
	} {
		p, m := eraseFixture(t, tc.disks...)
		p.Console = &clitest.Console{Terminal: !tc.piped}
		status, _, stderr := stickTyped(p, tc.typed, tc.args...)
		if status != 1 || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: status %d, stderr %q; want %q", name, status, stderr, tc.want)
		}
		if tc.typed == "" && strings.Contains(stderr, "(yes/no)") || tc.piped && strings.Contains(stderr, "(yes/no)") {
			t.Errorf("%s: stderr %q asks", name, stderr)
		}
		if got := called(m, "run diskutil erase", "run /usr/bin/bsdtar -x"); got != nil {
			t.Errorf("%s: calls %q; want nothing erased and nothing copied", name, got)
		}
	}
}

func TestStickSaysWhatToDoWhereTheEraseOrTheCopyFails(t *testing.T) {
	t.Parallel()
	const erase = "diskutil eraseDisk FAT32 CIDATA MBRFormat disk4"
	for name, tc := range map[string]struct {
		line, fault, want string
	}{
		"the erase": {erase, "exit status 1", "cannot erase disk4: exit status 1: close what uses the disk, then run it again, or take another stick"},
		"the copy":  {"/usr/bin/bsdtar -x -f " + cachedISO() + " -C /Volumes/CIDATA --exclude ^ubuntu$ --exclude ^dists/sta\\*ble$", "No space left on device", "No space left on device: run it again without --volume, which erases the stick, or take another stick"},
	} {
		p, m := eraseFixture(t, sandisk("disk4", "U1"))
		m.Results[erase] = effecttest.Result{}
		m.Results[tc.line] = effecttest.Result{Err: errors.New(tc.fault)}
		status, stdout, stderr := stickTyped(p, "yes\n")
		if status != 1 || stdout != "" || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want %q", name, status, stdout, stderr, tc.want)
		}
	}
}

// TestStickErasesTheDiskThatTheFlagPicks keeps the other stick whole.
func TestStickErasesTheDiskThatTheFlagPicks(t *testing.T) {
	t.Parallel()
	p, m := eraseFixture(t, sandisk("disk4", "U1"), backup("disk6"))
	m.Results["diskutil eraseDisk FAT32 CIDATA MBRFormat disk4"] = effecttest.Result{}
	status, _, stderr := stickTyped(p, "yes\n", "--disk", "disk4")
	if got := called(m, "run diskutil erase"); status != 0 || !slices.Equal(got, []string{eraseCall + "disk4"}) {
		t.Errorf("status %d, erases %q, stderr %q; want disk4's alone", status, got, stderr)
	}
}
