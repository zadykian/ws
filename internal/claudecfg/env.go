package claudecfg

import (
	"encoding/json/jsontext"
	"errors"
	"strings"
)

// MergeEnv returns the settings with the env keys of set added or replaced and those of removed
// gone. Every other key keeps its place, and a new one goes at the end, in the order of its name.
// It writes as rewrite does.
func MergeEnv(data []byte, set map[string]string, removed []string) ([]byte, EnvEdit, error) {
	var edit EnvEdit
	out, err := rewrite(data, func(dec *jsontext.Decoder, enc *jsontext.Encoder) error {
		if err := copyToken(dec, enc); err != nil {
			return err
		}
		sawEnv := false
		for dec.PeekKind() != '}' {
			name, err := dec.ReadToken()
			if err != nil {
				return err
			}
			if err := enc.WriteToken(name); err != nil {
				return err
			}
			if name.String() != "env" {
				if err := copyValue(dec, enc); err != nil {
					return err
				}
				continue
			}
			sawEnv = true
			if dec.PeekKind() != '{' {
				return errors.New("env is not a JSON object")
			}
			if edit, err = mergeObject(dec, enc, set, removed); err != nil {
				return err
			}
		}
		if !sawEnv {
			// A file with no env takes it whole, as the merge of an empty one.
			if err := enc.WriteToken(jsontext.String("env")); err != nil {
				return err
			}
			var err error
			if edit, err = mergeObject(jsontext.NewDecoder(strings.NewReader("{}")), enc, set, nil); err != nil {
				return err
			}
		}
		return copyToken(dec, enc)
	})
	if err != nil {
		return nil, EnvEdit{}, err
	}
	return out, edit, nil
}
