package rex_test

import (
	"os"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// pinPath is the file of apt's preferences that holds rex to Superlogical's origin.
const pinPath = "/etc/apt/preferences.d/rex"

// pin is ws's header over the records of Rex's installer: Superlogical's rex at 1001, any other
// at -1. The package's postinst rewrites the file where it holds the first record alone.
const pin = `# Written by github.com/zadykian/ws, whose next run replaces any change made here.
Package: rex
Pin: origin pkgs.superlogical.com
Pin-Priority: 1001

Package: rex
Pin: release *
Pin-Priority: -1
`

// guest is the part of the role's mise file that the tests read.
type guest struct {
	Bootstrap struct {
		Files map[string]struct {
			Phase  string `toml:"phase"`
			Source string `toml:"source"`
			Owner  string `toml:"owner"`
			Group  string `toml:"group"`
			Mode   string `toml:"mode"`
		} `toml:"files"`
	} `toml:"bootstrap"`
}

// readGuest reads the role's mise file of the guest.
func readGuest(t *testing.T) guest {
	text, err := os.ReadFile("mise.guest.toml")
	if err != nil {
		t.Fatal(err)
	}
	var g guest
	if err := toml.Unmarshal(text, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// Ubuntu's archive holds another rex of a higher version. The pin is in place before mise's
// packages, so that the first install takes Superlogical's or fails.
func TestThePinHoldsRexToSuperlogicalBeforeTheInstall(t *testing.T) {
	f, ok := readGuest(t).Bootstrap.Files[pinPath]
	if !ok {
		t.Fatalf("no file %s", pinPath)
	}
	if f.Phase != "pre-packages" {
		t.Errorf("phase %q, want pre-packages", f.Phase)
	}
	text, err := os.ReadFile(f.Source)
	if err != nil {
		t.Fatal(err)
	}
	if string(text) != pin {
		t.Errorf("%s holds\n%s\nwant\n%s", f.Source, text, pin)
	}
	if f.Owner != "root" || f.Group != "root" || f.Mode != "0644" {
		t.Errorf("owner %s:%s mode %s, want root:root 0644", f.Owner, f.Group, f.Mode)
	}
}
