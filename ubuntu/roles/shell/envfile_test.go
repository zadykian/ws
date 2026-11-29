package shell_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/resource/file"
)

// envFile is the file of the shell's secret inputs that mise wrote, which no input fills now.
const envFile = "/etc/ws/env"

// The run removes the file that ws wrote, and a second run plans nothing.
func TestShellRemovesTheEnvFileThatWsWrote(t *testing.T) {
	m, e := machine(t)
	m.Files[envFile] = []byte(file.Header("#") + "\nexport A='dummy-marker'\n")
	us := units(t, e, "file/shell-env")
	if err := write(t, e, us); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files[envFile]; ok {
		t.Errorf("%s stayed", envFile)
	}
	if got := changes(t, units(t, e, "file/shell-env")[0]); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// A file there by hand stops the run, which keeps it and names its path, none of its text.
func TestShellKeepsAnEnvFileByHand(t *testing.T) {
	m, e := machine(t)
	text := "export A='dummy-marker'\n"
	m.Files[envFile] = []byte(text)
	err := write(t, e, units(t, e, "file/shell-env"))
	if err == nil || !strings.Contains(err.Error(), envFile) || strings.Contains(err.Error(), "dummy-marker") {
		t.Errorf("run = %v; want an error that names %s and none of its text", err, envFile)
	}
	if got := string(m.Files[envFile]); got != text {
		t.Errorf("%s = %q, want it kept", envFile, got)
	}
}
