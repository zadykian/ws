package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fans/daemon/internal/missing"
)

// boardModule is the driver of the board's headers, whose hwmon device bears its name.
const boardModule = "nct6687"

// Unreadable returns a line for each header and each hwmon sensor of cfg that m cannot read. The
// doctor's check gpu reads the GPU. Where the board's driver is not loaded, one line says so, and
// none names a channel of its device.
func Unreadable(m effect.Machine, cfg Config) ([]string, error) {
	var problems []string
	_, err := m.Stat("/sys/module/" + boardModule)
	unloaded := errors.Is(err, fs.ErrNotExist)
	if err != nil && !unloaded {
		return nil, err
	}
	if unloaded {
		problems = append(problems, "the module "+boardModule+" is not loaded, so the board's own curves drive its fans")
	}
	hw := Hwmon{FS: machineSysfs{m}}
	for _, s := range cfg.Sensors {
		if s.Hwmon == "" || unloaded && s.Hwmon == boardModule {
			continue
		}
		if _, err := hw.Temperature(s.Hwmon, s.Label); err != nil {
			problems = append(problems, fmt.Sprintf("sensor %s: %v", s.Name, err))
		}
	}
	for _, c := range cfg.Controls {
		if unloaded && c.Hwmon == boardModule {
			continue
		}
		if _, err := hw.Fan(c.Hwmon, c.Label).Speed(); err != nil {
			problems = append(problems, fmt.Sprintf("fan %s: %v", c.Name, err))
		}
	}
	return problems, nil
}

// machineSysfs reads the /sys of a Machine, and writes nothing.
type machineSysfs struct{ m effect.Machine }

func (s machineSysfs) Read(file string) (string, error) {
	b, err := s.m.ReadFile(file)
	if err != nil {
		return "", missing.Errorf("cannot read %s: %s", file, reason(err))
	}
	return strings.TrimSpace(string(b)), nil
}

func (machineSysfs) Write(file, _ string) error {
	return fmt.Errorf("cannot write %s: a check writes nothing", file)
}

// Glob matches the last element of the pattern alone, as Hwmon's patterns hold no other wildcard.
func (s machineSysfs) Glob(pattern string) []string {
	dir, last := path.Split(pattern)
	dir = strings.TrimSuffix(dir, "/")
	names, err := s.m.ReadDir(dir)
	if err != nil {
		return nil // a directory that does not read holds no channel, as filepath.Glob has it
	}
	var paths []string
	for _, name := range names {
		if ok, _ := path.Match(last, name); ok { // the pattern is Hwmon's, so it holds no syntax error
			paths = append(paths, dir+"/"+name)
		}
	}
	return paths
}
