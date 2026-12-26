// Package values holds the machine's values, ws's values.yml, as one typed struct. The file
// is parsed once, and a key that no role knows is refused.
package values

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect"
)

// Values is every key of the file. A key left out of the file keeps the default that Default gives.
// Each role's keys sit in a struct of its name, inlined, so that a role's steps read v.Role.Key.
type Values struct {
	Base     Base         `yaml:",inline"`
	Claude   Claude       `yaml:",inline"`
	Docker   Docker       `yaml:",inline"`
	Ikeward  IkewardGuest `yaml:",inline"`
	Git      Git          `yaml:",inline"`
	Nvidia   Nvidia       `yaml:",inline"`
	Zed      Zed          `yaml:",inline"`
	Security Security     `yaml:",inline"`
	// Review makes the guest the reviewer's, whose forks run the review rounds. Nil, no round runs here.
	Review *Review `yaml:"WS_REVIEW,omitempty"`
}

// Parse returns the values that data gives over Default, or Default for empty data. It refuses a
// key that no role knows, a key twice, a second YAML document, and a value that its role cannot
// take.
func Parse(data []byte) (Values, error) { return parseOver(Default(), data) }

// parseOver is Parse over base, as a guest's own file over the guest's defaults.
func parseOver(base Values, data []byte) (Values, error) {
	v, err := decodeOver(base, data)
	if err != nil {
		return Values{}, err
	}
	if err := v.Base.check(); err != nil {
		return Values{}, err
	}
	if err := v.Docker.check(); err != nil {
		return Values{}, err
	}
	if err := v.Ikeward.check(); err != nil {
		return Values{}, err
	}
	if err := v.Review.check(); err != nil {
		return Values{}, err
	}
	return v, nil
}

// decode is Parse without the checks, for a part of a file, whose keys may fail them with the
// defaults of the rest.
func decode(data []byte) (Values, error) { return decodeOver(Default(), data) }

// decodeOver is decode over base.
func decodeOver(base Values, data []byte) (Values, error) {
	if err := decodeOne(data, &base); err != nil {
		return Values{}, err
	}
	return base, nil
}

// decodeOne decodes data into out and refuses a key that out lacks. It refuses a second YAML
// document too, whose keys no load would read, the host's keys in a guest's copy among them.
func decodeOne(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	switch err := dec.Decode(&yaml.Node{}); {
	case errors.Is(err, io.EOF):
		return nil
	case err != nil:
		return err
	}
	return errors.New("the file holds a second YAML document: keep the values in one")
}

// Load reads the values at path on m. A file that does not exist gives Default.
func Load(m effect.Machine, path string) (Values, error) {
	data, err := m.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Values{}, err
	}
	v, err := Parse(data)
	if err != nil {
		return Values{}, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}
