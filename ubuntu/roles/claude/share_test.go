package claude

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
)

const (
	volumeDir   = "/var/lib/ws/claude"
	projectsOf  = "/root/.claude/projects"
	loginOf     = "/root/.claude/.credentials.json"
	sharedLogin = volumeDir + "/.credentials.json"
	mountinfo   = "/proc/self/mountinfo"
	rootMount   = "21 1 0:22 / / rw,relatime - zfs ws/containers/ci rw\n"
)

// sharedMachine holds the mounted volume with its projects directory, and root's ~/.claude.
func sharedMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs[volumeDir], m.Dirs[volumeDir+"/projects"], m.Dirs["/root/.claude"] = 0o755, 0o700, 0o700
	m.Files[mountinfo] = []byte(rootMount + "30 21 0:41 / " + volumeDir + " rw,relatime - zfs ws/custom/default_ci-claude rw\n")
	return m
}

func planShared(m *effecttest.Machine) ([]resource.Change, error) {
	return Shared{M: m, Account: rootAccount}.Plan(context.Background())
}

func TestShareLinksProjectsAndLogin(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	changes, err := planShared(m)
	if err != nil || len(changes) != 2 {
		t.Fatalf("changes = %v, err = %v, want a link each", changes, err)
	}
	for _, c := range changes {
		if err := c.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if m.Links[projectsOf] != volumeDir+"/projects" || m.Links[loginOf] != sharedLogin {
		t.Errorf("links = %v", m.Links)
	}
}

func TestShareMakesTheVolumesProjectsDirectoryOnce(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	delete(m.Dirs, volumeDir+"/projects")
	changes, err := planShared(m)
	if err != nil || len(changes) != 3 || !strings.Contains(changes[0].String(), volumeDir+"/projects, owner 0:0, mode 700") {
		t.Fatalf("changes = %v, err = %v, want the directory first", changes, err)
	}
	m.Dirs[volumeDir+"/projects"] = 0o755
	if changes, err = planShared(m); err != nil || len(changes) != 2 {
		t.Errorf("changes = %v, err = %v: a directory that exists is left alone", changes, err)
	}
}

func TestShareReplacesAnEmptyProjectsDirectory(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	m.Dirs[projectsOf] = 0o700
	m.Results["rmdir -- "+projectsOf] = effecttest.Result{}
	changes, err := planShared(m)
	if err != nil || len(changes) != 2 || !strings.Contains(changes[0].String(), "in place of its empty directory") {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if m.Links[projectsOf] != volumeDir+"/projects" {
		t.Errorf("links = %v", m.Links)
	}
}

func TestShareRefusesProjectsThatHoldFiles(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	m.Dirs[projectsOf] = 0o700
	m.Files[projectsOf+"/-root-x/a.jsonl"], m.Dirs[projectsOf+"/-root-x"] = []byte("{}"), 0o700
	changes, err := planShared(m)
	if err == nil || !strings.Contains(err.Error(), projectsOf+" holds files") || changes != nil {
		t.Fatalf("changes = %v, err = %v, want the path named", changes, err)
	}
	if len(m.Links) != 0 {
		t.Errorf("links = %v, want none made", m.Links)
	}
}

func TestShareRepointsAnotherLink(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	m.Links[projectsOf], m.Links[loginOf] = "/elsewhere", sharedLogin
	changes, err := planShared(m)
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), projectsOf+" to "+volumeDir+"/projects") {
		t.Errorf("changes = %v, err = %v, want the one link pointed again", changes, err)
	}
}

// A fork's root writes the volume, and the guest's links would follow what it left there.
func TestShareRefusesALinkOrAnotherKindOnTheVolume(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		path string
		set  func(m *effecttest.Machine)
	}{
		{volumeDir + "/projects", func(m *effecttest.Machine) { m.Links[volumeDir+"/projects"], m.Dirs["/x"] = "/x", 0o700 }},
		{volumeDir + "/projects", func(m *effecttest.Machine) { m.Links[volumeDir+"/projects"] = "/nowhere" }},
		{volumeDir + "/projects", func(m *effecttest.Machine) {
			delete(m.Dirs, volumeDir+"/projects")
			m.Files[volumeDir+"/projects"] = nil
		}},
		{sharedLogin, func(m *effecttest.Machine) { m.Dirs[sharedLogin] = 0o700 }},
		{sharedLogin, func(m *effecttest.Machine) { m.Links[sharedLogin], m.Files["/x"] = "/x", nil }},
		{sharedLogin, func(m *effecttest.Machine) { m.Files[sharedLogin], m.Modes[sharedLogin] = nil, fs.ModeNamedPipe|0o600 }},
	} {
		m := sharedMachine()
		m.Links[projectsOf], m.Links[loginOf] = volumeDir+"/projects", sharedLogin
		c.set(m)
		if _, err := planShared(m); err == nil || !strings.Contains(err.Error(), c.path+" is a link or no ") {
			t.Errorf("err = %v, want %s named", err, c.path)
		}
	}
}

// A directory with no mount stands on the guest's own disk, which no fork shares.
func TestShareFailsWithoutTheVolume(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	m.Files[mountinfo] = []byte(rootMount)
	if _, err := planShared(m); err == nil || !strings.Contains(err.Error(), "ws ubuntu host setup") {
		t.Errorf("err = %v, want the host's setup named", err)
	}
}

func TestShareLoginFile(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	m.Files[loginOf] = []byte("a made-up login")
	m.Results["mv --no-clobber --no-target-directory -- "+loginOf+" "+sharedLogin] = effecttest.Result{}
	changes, err := planShared(m)
	if err != nil || len(changes) != 2 || !strings.Contains(changes[1].String(), "move "+loginOf+" to "+sharedLogin) {
		t.Fatalf("changes = %v, err = %v, want the move and the link of the volume's login", changes, err)
	}
	delete(m.Files, loginOf)
	if err := changes[1].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if m.Links[loginOf] != sharedLogin {
		t.Errorf("links = %v", m.Links)
	}
}

func TestShareRefusesALoginFileWhereTheVolumeHoldsOne(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	m.Files[loginOf], m.Files[sharedLogin] = []byte("a made-up login"), []byte("another")
	if _, err := planShared(m); err == nil || !strings.Contains(err.Error(), loginOf+" holds a login and so does "+sharedLogin) {
		t.Errorf("err = %v, want both named", err)
	}
}

func TestShareLoginFileStaysWhereMvLeavesIt(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	m.Files[loginOf] = []byte("a made-up login")
	m.Results["mv --no-clobber --no-target-directory -- "+loginOf+" "+sharedLogin] = effecttest.Result{}
	changes, err := planShared(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := changes[1].Apply(t.Context()); err == nil || len(m.Links) != 0 || !strings.Contains(err.Error(), "stays") {
		t.Errorf("err = %v, links = %v: a file that mv left is no link's place", err, m.Links)
	}
}

func TestShareSecondRunPlansNothing(t *testing.T) {
	t.Parallel()
	m := sharedMachine()
	m.Links[projectsOf], m.Links[loginOf] = volumeDir+"/projects", sharedLogin
	if changes, err := planShared(m); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v", changes, err)
	}
}
