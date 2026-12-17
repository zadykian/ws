package setup

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/setup/setuptest"
)

func TestMiseBinaryNeedsAPinForItsTarget(t *testing.T) {
	t.Parallel()
	b := MiseBinary{M: effecttest.NewMachine(), Release: PinnedMise, Target: "linux-riscv64"}
	if _, err := b.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "linux-riscv64") {
		t.Errorf("err = %v", err)
	}
}

func TestMiseBinaryPlansNothingForTheVersion(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[MisePath+" --version"] = effecttest.Result{Out: []byte(PinnedMise.Version + " linux-x64 (2026-11-16)\n")}
	changes, err := MiseBinary{M: m, Release: PinnedMise, Target: "linux-x64"}.Plan(context.Background())
	if err != nil || len(changes) != 0 {
		t.Errorf("plan = %v, %v", changes, err)
	}
}

// A run cut short between the install and the cleanup leaves the archive and the staging
// directory, which the next run removes though mise stands at its version.
func TestMiseBinaryRemovesWhatARunLeft(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[MisePath+" --version"] = effecttest.Result{Out: []byte(PinnedMise.Version + " linux-x64 (2026-11-16)\n")}
	m.Files[miseArchive] = []byte("left")
	m.Dirs[miseStaging] = 0o755
	changes, err := MiseBinary{M: m, Release: PinnedMise, Target: "linux-x64"}.Plan(context.Background())
	if err != nil || len(changes) != 2 || changes[0].String() != "remove "+miseArchive || changes[1].String() != "remove "+miseStaging {
		t.Fatalf("plan = %v, %v", changes, err)
	}
}

// pinned returns a release whose linux-arm64 archive is served on m, and holds body as mise.
func pinned(m *effecttest.Machine, body string) MiseRelease {
	archive := setuptest.MiseArchive(body)
	rel := MiseRelease{Version: "1.2.3", Sums: map[string]string{"linux-arm64": fmt.Sprintf("%x", sha256.Sum256(archive))}}
	m.Pages["https://github.com/jdx/mise/releases/download/v1.2.3/mise-v1.2.3-linux-arm64.tar.zst"] = archive
	return rel
}

// apply plans b and applies each change, and returns the changes.
func apply(t *testing.T, b MiseBinary) []string {
	changes, err := b.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, c := range changes {
		said = append(said, c.String())
		if err := c.Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	return said
}

func TestMiseBinaryInstallsTheBinaryOfThePinnedArchive(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	rel := pinned(m, "mise")
	said := apply(t, MiseBinary{M: m, Release: rel, Target: "linux-arm64"})
	if len(said) != 2 || !strings.HasPrefix(said[0], "download https://github.com/jdx/mise/releases/download/v1.2.3/mise-v1.2.3-linux-arm64.tar.zst") {
		t.Errorf("changes = %q, want the archive's download and the install", said)
	}
	if string(m.Files[MisePath]) != "mise" || m.Modes[MisePath] != 0o755 || m.Owners[MisePath] != [2]int{0, 0} {
		t.Errorf("mise = %q at mode %o, owner %v", m.Files[MisePath], m.Modes[MisePath], m.Owners[MisePath])
	}
	for p := range m.Files {
		if strings.HasPrefix(p, miseStaging) || p == miseArchive {
			t.Errorf("%s is left", p)
		}
	}
	if _, ok := m.Dirs[miseStaging]; ok {
		t.Errorf("%s is left", miseStaging)
	}
}

// A run cut short after the download installs from the archive it left, which it fetches not again.
func TestMiseBinaryInstallsFromTheArchiveThatARunLeft(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	rel := pinned(m, "mise")
	m.Files[miseArchive] = m.Pages[rel.URL("linux-arm64")]
	said := apply(t, MiseBinary{M: m, Release: rel, Target: "linux-arm64"})
	if len(said) != 1 || !strings.HasPrefix(said[0], "install mise from ") {
		t.Errorf("changes = %q, want the install alone", said)
	}
	if string(m.Files[MisePath]) != "mise" {
		t.Errorf("mise = %q", m.Files[MisePath])
	}
}
