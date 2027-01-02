package git_test

import (
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/gitcfg"
	"github.com/zadykian/ws/ubuntu/values"
)

// The settings that one side alone may hold, by git's names for them.
var (
	macAlone   = regexp.MustCompile(`^(credential\..*|gpg\.ssh\.defaultkeycommand)$`)
	guestAlone = regexp.MustCompile(`^(author\..*|user\.signingkey|hook\..*|url\..*|include\.path)$`)
)

// settings reads a git config by git: each key's values, in their order.
func settings(t *testing.T, text []byte) map[string][]string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "config", "--file", "-", "--no-includes", "--null", "--list")
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + cmd.Dir, "GIT_CONFIG_NOSYSTEM=1"}
	cmd.Stdin = strings.NewReader(string(text))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git config --list: %v", err)
	}
	got := map[string][]string{}
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		key, value, _ := strings.Cut(entry, "\n")
		got[key] = append(got[key], value)
	}
	return got
}

// guestSettings reads the git config that the role writes on a guest of these values.
func guestSettings(t *testing.T, text string) map[string][]string {
	t.Helper()
	m, e := machine(t)
	v, err := values.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	e.Data = v
	if err := write(t, e, units(t, e, "file/git-config")); err != nil {
		t.Fatal(err)
	}
	return settings(t, m.Files["/etc/ws/gitconfig"])
}

// Each side holds its git config in a file of its own. A setting that one side changes alone fails
// here, but for those above.
func TestBothSidesShareTheirGitConfig(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../../../macos/roles/git/files/gitconfig")
	if err != nil {
		t.Fatal(err)
	}
	mac := settings(t, text)
	if key, ok := mac["user.signingkey"]; ok {
		t.Errorf("the Mac's user.signingkey = %q, want none, as git would sign by it alone", key)
	}
	for _, tt := range []struct {
		guest, values string
		author        gitcfg.Identity
	}{
		{"a guest", "", gitcfg.Bot()},
		{"the reviewer guest", "WS_REVIEW: {}\n", gitcfg.ReviewBot()},
	} {
		t.Run(tt.guest, func(t *testing.T) {
			t.Parallel()
			guest := guestSettings(t, tt.values)
			for _, key := range slices.Sorted(maps.Keys(mac)) {
				if !macAlone.MatchString(key) && !slices.Equal(mac[key], guest[key]) {
					t.Errorf("%s = %q on the Mac and %q on %s, want one value", key, mac[key], guest[key], tt.guest)
				}
			}
			for _, key := range slices.Sorted(maps.Keys(guest)) {
				if _, onMac := mac[key]; macAlone.MatchString(key) || !onMac && !guestAlone.MatchString(key) {
					t.Errorf("%s = %q on %s, want no setting there that the Mac lacks or that is the Mac's alone", key, guest[key], tt.guest)
				}
			}
			if key := guest["user.signingkey"]; !slices.Equal(key, []string{"/root/.ssh/ws-sign.pub"}) {
				t.Errorf("user.signingkey of %s = %q, want the host's key alone", tt.guest, key)
			}
			for prefix, want := range map[string]gitcfg.Identity{"user": gitcfg.Maintainer(), "author": tt.author} {
				name, email := guest[prefix+".name"], guest[prefix+".email"]
				if !slices.Equal(name, []string{want.Name}) || !slices.Equal(email, []string{want.Email}) {
					t.Errorf("%s of %s = %q, %q, want %v", prefix, tt.guest, name, email, want)
				}
			}
		})
	}
}

// The reviewer's hooks, routes and key are every guest's: its commits' author alone is its own.
func TestTheReviewerGuestKeepsEveryGuestsGitConfig(t *testing.T) {
	t.Parallel()
	guest, reviewer := guestSettings(t, ""), guestSettings(t, "WS_REVIEW: {}\n")
	for _, key := range []string{"author.name", "author.email"} {
		delete(guest, key)
		delete(reviewer, key)
	}
	if !maps.EqualFunc(reviewer, guest, slices.Equal) {
		t.Errorf("the reviewer guest's settings = %q, want every guest's %q", reviewer, guest)
	}
}
