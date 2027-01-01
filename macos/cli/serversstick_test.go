package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/iso"
)

// Made-up SHA-256s of a made-up installer's files.
var (
	sumA = strings.Repeat("a", 64)
	sumB = strings.Repeat("b", 64)
)

// isoMtree is bsdtar's list of a made-up ISO: a file whose name holds a blank, and two symlinks,
// one of whose names holds a star.
var isoMtree = "#mtree\n. type=dir\n" +
	"./md5sum.txt type=file size=2 sha256digest=" + sumA + "\n" +
	"./ubuntu type=link\n" +
	"./EFI type=dir\n./EFI/boot type=dir\n" +
	"./EFI/boot/bootx64.efi type=file size=966664 sha256digest=" + sumB + "\n" +
	"./pool\\040a type=file size=0 sha256digest=" + sumA + "\n" +
	"./dists type=dir\n./dists/sta*ble type=link\n./install type=dir\n"

// stickMtree is the same of a stick that took the files, beside a file of macOS's own.
var stickMtree = strings.NewReplacer("./ubuntu type=link\n", "", "./dists/sta*ble type=link\n", "",
	"./install type=dir\n", "./install type=dir\n./install/._x type=file size=4096 sha256digest="+sumB+"\n").Replace(isoMtree)

const stickMtreeArgs = "/usr/bin/bsdtar -c -f - --format=mtree --options=!all,type,size,sha256 --no-mac-metadata "

// cachedISO is the pinned ISO's path in the cache of the user whose home is /h.
func cachedISO() string { return "/h/Library/Caches/ws/" + iso.Pinned().Name }

// volumeInfo is diskutil's answer for the CIDATA volume of disk4s1.
func volumeInfo(mount string, size int64) effecttest.Result {
	return effecttest.Result{Out: fmt.Appendf(nil, `<plist version="1.0"><dict>
	<key>DeviceIdentifier</key><string>disk4s1</string>
	<key>FilesystemType</key><string>msdos</string>
	<key>MountPoint</key><string>%s</string>
	<key>Size</key><integer>%d</integer>
	<key>VolumeName</key><string>CIDATA</string>
</dict></plist>`, mount, size)}
}

// readBack is the command that lists the files of a stick mounted at mount.
func readBack(mount string) string {
	return stickMtreeArgs + "-C " + mount + " EFI dists install md5sum.txt pool a"
}

// stickFixture is a Mac with a CIDATA volume and the ISO in the cache, whose copy reads back whole.
func stickFixture(t *testing.T) (enginecli.Env, *effecttest.Machine) {
	t.Helper()
	m := effecttest.NewMachine()
	m.Files[cachedISO()] = []byte("ISO")
	for line, r := range map[string]effecttest.Result{
		"shasum -a 256 " + cachedISO():         {Out: []byte(iso.Pinned().SHA256 + "  " + cachedISO() + "\n")},
		"mkdir -p /h/Library/Caches/ws":        {},
		stickMtreeArgs + "@" + cachedISO():     {Out: []byte(isoMtree)},
		"diskutil unmount disk4s1":             {},
		"diskutil mount disk4s1":               {},
		"diskutil info -plist /Volumes/CIDATA": volumeInfo("/Volumes/CIDATA", 4e9),
		"diskutil info -plist disk4s1":         volumeInfo("/Volumes/CIDATA", 4e9),
		"/usr/bin/bsdtar -x -f " + cachedISO() + " -C /Volumes/CIDATA --exclude ^ubuntu$ --exclude ^dists/sta\\*ble$": {},
		readBack("/Volumes/CIDATA"): {Out: []byte(stickMtree)},
	} {
		m.Results[line] = r
	}
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h"})
	p.Machine = m
	return p, m
}

// called returns the calls of m that start with one of the starts, in order.
func called(m *effecttest.Machine, starts ...string) []string {
	var calls []string
	for _, c := range m.Calls {
		if slices.ContainsFunc(starts, func(s string) bool { return strings.HasPrefix(c, s) }) {
			calls = append(calls, c)
		}
	}
	return calls
}

func TestStickCopiesTheInstallerAndReadsItBackFromANewMount(t *testing.T) {
	t.Parallel()
	p, m := stickFixture(t)
	// The volume mounts at another path the second time, as another of its name may be there.
	m.Results["diskutil info -plist disk4s1"] = volumeInfo("/Volumes/CIDATA 1", 4e9)
	m.Results[readBack("/Volumes/CIDATA 1")] = effecttest.Result{Out: []byte(stickMtree)}
	delete(m.Results, readBack("/Volumes/CIDATA"))
	status, stdout, stderr := runWs(p, "macos", "servers", "stick", "--volume", "/Volumes/CIDATA")
	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	want := []string{
		"run /usr/bin/bsdtar -x -f " + cachedISO() + " -C /Volumes/CIDATA --exclude ^ubuntu$ --exclude ^dists/sta\\*ble$",
		"run diskutil unmount disk4s1", "run diskutil mount disk4s1",
		"run " + readBack("/Volumes/CIDATA 1"),
	}
	if got := called(m, "run /usr/bin/bsdtar -x", "run diskutil unmount", "run diskutil mount", "run diskutil erase",
		"run "+stickMtreeArgs+"-C", "download"); !slices.Equal(got, want) {
		t.Errorf("calls:\n%q\nwant the copy, a new mount and the read back alone:\n%q", got, want)
	}
	if next := "ws macos servers add NAME --target metal --volume '/Volumes/CIDATA 1' --address"; !strings.Contains(stdout, next) {
		t.Errorf("stdout %q names no next command, %q", stdout, next)
	}
}

func TestStickFailsWhereTheFilesReadBackOtherwise(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ old, new, want string }{
		"another sum":        {"966664 sha256digest=" + sumB, "966664 sha256digest=" + sumA, "among them EFI/boot/bootx64.efi"},
		"a file cut short":   {"size=966664", "size=4096", "among them EFI/boot/bootx64.efi"},
		"a missing file":     {"./md5sum.txt type=file size=2 sha256digest=" + sumA + "\n", "", "1 of the ISO's 7 files and directories"},
		"no empty directory": {"./install type=dir\n", "", "among them install"},
	} {
		p, m := stickFixture(t)
		m.Results[readBack("/Volumes/CIDATA")] = effecttest.Result{Out: []byte(strings.Replace(stickMtree, tc.old, tc.new, 1))}
		status, stdout, stderr := runWs(p, "macos", "servers", "stick", "--volume", "/Volumes/CIDATA")
		if status != 1 || stdout != "" || !strings.Contains(stderr, "the installer on /Volumes/CIDATA is not whole") ||
			!strings.Contains(stderr, tc.want) {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want %q", name, status, stdout, stderr, tc.want)
		}
	}
}

// TestStickFailsWhereItHoldsASymlinkOfTheISO holds what macOS leaves where the copy takes a symlink,
// which is no error of bsdtar's on FAT.
func TestStickFailsWhereItHoldsASymlinkOfTheISO(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(*effecttest.Machine)
		want   string
	}{
		"a symlink": {func(m *effecttest.Machine) { m.Links["/Volumes/CIDATA/dists/sta*ble"] = "resolute" }, "holds dists/sta*ble, a symlink on the ISO"},
		"a file":    {func(m *effecttest.Machine) { m.Files["/Volumes/CIDATA/ubuntu"] = []byte("XSym") }, "holds ubuntu, a symlink on the ISO"},
	} {
		p, m := stickFixture(t)
		tc.change(m)
		status, stdout, stderr := runWs(p, "macos", "servers", "stick", "--volume", "/Volumes/CIDATA")
		if status != 1 || stdout != "" || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want %q", name, status, stdout, stderr, tc.want)
		}
	}
}

// fetching is a machine whose download from a URL gives its error of errs, as the fake's own holds
// no body of the pinned SHA-256.
type fetching struct {
	*effecttest.Machine
	errs map[string]error
}

func (f fetching) Download(_ context.Context, url, path, sum string, a effect.Attrs) error {
	f.Calls = append(f.Calls, "download "+url)
	if err := f.errs[url]; err != nil {
		return err
	}
	if sum != iso.Pinned().SHA256 {
		return fmt.Errorf("download of %s with the sum %s, not the pin's", url, sum)
	}
	return f.WriteAtomic(path, []byte("fetched"), a)
}

func TestStickFetchesAnISOThatTheCacheLacks(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*effecttest.Machine){
		"no file": func(m *effecttest.Machine) { delete(m.Files, cachedISO()) },
		"another sum": func(m *effecttest.Machine) {
			m.Results["shasum -a 256 "+cachedISO()] = effecttest.Result{Out: []byte(sumA + "  " + cachedISO() + "\n")}
		},
	} {
		p, m := stickFixture(t)
		change(m)
		p.Machine = fetching{Machine: m}
		status, _, stderr := runWs(p, "macos", "servers", "stick", "--volume", "/Volumes/CIDATA")
		if got := string(m.Files[cachedISO()]); status != 0 || got != "fetched" {
			t.Errorf("%s: status %d, stderr %q, the cache holds %q; want the ISO fetched", name, status, stderr, got)
		}
	}
}

func TestStickFetchesTheISOFromTheArchiveOnceItMoved(t *testing.T) {
	t.Parallel()
	first, archive := iso.Pinned().URL(), iso.Pinned().OldURL()
	missing := fmt.Errorf("download it: %w", effect.ErrNotFound)
	reset := errors.New("connection reset")
	for name, tc := range map[string]struct {
		errs  map[string]error
		asked []string
		want  string
	}{
		"the first has it":   {nil, []string{first}, ""},
		"it moved":           {map[string]error{first: missing}, []string{first, archive}, ""},
		"both lack it":       {map[string]error{first: missing, archive: missing}, []string{first, archive}, first + " nor " + archive + " has the installer: run ws update for a newer ISO"},
		"a reset":            {map[string]error{first: reset}, []string{first}, "cannot fetch the installer: connection reset: run it again"},
		"the archive resets": {map[string]error{first: missing, archive: reset}, []string{first, archive}, "cannot fetch the installer: connection reset: run it again"},
	} {
		p, m := stickFixture(t)
		delete(m.Files, cachedISO())
		p.Machine = fetching{m, tc.errs}
		status, _, stderr := runWs(p, "macos", "servers", "stick", "--volume", "/Volumes/CIDATA")
		var asked []string
		for _, url := range tc.asked {
			asked = append(asked, "download "+url)
			if !strings.Contains(stderr, "fetching "+url) {
				t.Errorf("%s: stderr %q names no fetch from %s", name, stderr, url)
			}
		}
		if got := called(m, "download"); !slices.Equal(got, asked) {
			t.Errorf("%s: calls %q; want %q", name, got, asked)
		}
		wantStatus := 0
		if tc.want != "" {
			wantStatus = 1
		}
		if status != wantStatus || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: status %d, stderr %q; want %d and %q", name, status, stderr, wantStatus, tc.want)
		}
		if got := called(m, "run /usr/bin/bsdtar", "run diskutil unmount"); tc.want != "" && got != nil {
			t.Errorf("%s: calls %q after the failed fetch", name, got)
		}
	}
}

func TestStickRefusesAVolumeBeforeAnyCopy(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		args   []string
		euid   int
		change func(*effecttest.Machine)
		want   string
	}{
		"root":     {args: []string{"--volume", "/Volumes/CIDATA"}, want: "run it as yourself"},
		"--server": {args: []string{"--volume", "/Volumes/CIDATA", "--server", "srv"}, euid: 501, want: "takes no --server"},
		"another label": {args: []string{"--volume", "/Volumes/CIDATA"}, euid: 501, change: func(m *effecttest.Machine) {
			m.Results["diskutil info -plist /Volumes/CIDATA"] = effecttest.Result{Out: plist("msdos", "PHOTOS")}
		}, want: "is not a FAT volume labelled CIDATA"},
		"a folder": {args: []string{"--volume", "/Volumes/CIDATA/sub"}, euid: 501, change: func(m *effecttest.Machine) {
			m.Results["diskutil info -plist /Volumes/CIDATA/sub"] = volumeInfo("/Volumes/CIDATA", 4e9)
		}, want: "pass its top, /Volumes/CIDATA"},
		"too small": {args: []string{"--volume", "/Volumes/CIDATA"}, euid: 501, change: func(m *effecttest.Machine) {
			m.Results["diskutil info -plist /Volumes/CIDATA"] = volumeInfo("/Volumes/CIDATA", 30e6)
		}, want: "/Volumes/CIDATA has 0.0 GB, and the installer needs"},
	} {
		p, m := stickFixture(t)
		p.Euid = tc.euid
		if tc.change != nil {
			tc.change(m)
		}
		status, _, stderr := runWs(p, append([]string{"macos", "servers", "stick"}, tc.args...)...)
		if status != 1 || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: status %d, stderr %q; want %q", name, status, stderr, tc.want)
		}
		if got := called(m, "run /usr/bin/bsdtar -x", "run diskutil unmount", "download"); got != nil {
			t.Errorf("%s: calls %q; want no copy", name, got)
		}
	}
}

// TestRemountWaitsForAVolumeInUse gives macOS's own readers time to let the volume go.
func TestRemountWaitsForAVolumeInUse(t *testing.T) {
	t.Parallel()
	const unmount = "diskutil unmount disk4s1"
	busy := effecttest.Result{Err: errors.New("dissented by PID 77")}
	for _, frees := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			_, m := stickFixture(t)
			m.Results[unmount] = busy
			if frees {
				m.After = map[string]map[string]effecttest.Result{unmount: {unmount: {}}}
			}
			start := time.Now()
			v, err := remount(t.Context(), m, volume{id: "disk4s1", mount: "/Volumes/CIDATA"})
			took := time.Since(start)
			switch {
			case frees && (err != nil || v.mount != "/Volumes/CIDATA" || took != 3*time.Second):
				t.Errorf("remount = %v, %v after %s; want the volume after one wait of 3s", v, err, took)
			case !frees && (err == nil || !strings.Contains(err.Error(), "dissented by PID 77") ||
				!strings.Contains(err.Error(), "--volume /Volumes/CIDATA") || took != 12*time.Second):
				t.Errorf("err = %v after %s; want the reader and the way on after 12s", err, took)
			}
		})
	}
}
