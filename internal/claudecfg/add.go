package claudecfg

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
)

// member is a key of a JSON object and its value.
type member struct {
	key   string
	value jsontext.Value
}

// addMissing returns the settings with what they lack of want, a JSON object: each key, each key
// of a nested object, and each entry of an array. A value the settings hold stays, as the user's,
// and so does every other key in its place. It returns the keys it changed by their paths, as
// permissions.allow, each key of an object it adds whole too. It writes as MergeEnv does.
func addMissing(data []byte, want jsontext.Value) ([]byte, []string, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		data = []byte("{}")
	}
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out, jsontext.WithIndent("  "))
	if dec.PeekKind() != '{' {
		return nil, nil, errors.New("is not a JSON object")
	}
	changed, err := addObject(dec, enc, want, "")
	if err != nil {
		return nil, nil, err
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("text after the JSON object")
	}
	return append(bytes.TrimRight(out.Bytes(), "\n"), '\n'), changed, nil
}

// addObject copies the object that dec is at, and adds the members of want it lacks at its end, in
// want's order.
func addObject(dec *jsontext.Decoder, enc *jsontext.Encoder, want jsontext.Value, path string) ([]string, error) {
	wanted, err := members(want)
	if err != nil {
		return nil, err
	}
	if err := copyToken(dec, enc); err != nil {
		return nil, err
	}
	var changed []string
	seen := map[string]bool{}
	for dec.PeekKind() != '}' {
		name, err := dec.ReadToken()
		if err != nil {
			return nil, err
		}
		if err := enc.WriteToken(name); err != nil {
			return nil, err
		}
		key := name.String()
		w, ok := find(wanted, key)
		if !ok {
			if err := copyValue(dec, enc); err != nil {
				return nil, err
			}
			continue
		}
		seen[key] = true
		c, err := addValue(dec, enc, w, keyName(path, key))
		if err != nil {
			return nil, err
		}
		changed = append(changed, c...)
	}
	for _, m := range wanted {
		if seen[m.key] {
			continue
		}
		if err := enc.WriteToken(jsontext.String(m.key)); err != nil {
			return nil, err
		}
		if err := enc.WriteValue(m.value); err != nil {
			return nil, err
		}
		names, err := keyNames(keyName(path, m.key), m.value)
		if err != nil {
			return nil, err
		}
		changed = append(changed, names...)
	}
	return changed, copyToken(dec, enc)
}

// keyNames names a value added whole: an object by each of its keys, nested ones as env.NAME, and
// an empty object or any other value by its own name.
func keyNames(name string, v jsontext.Value) ([]string, error) {
	if v.Kind() != '{' {
		return []string{name}, nil
	}
	ms, err := members(v)
	if err != nil || len(ms) == 0 {
		return []string{name}, err
	}
	var out []string
	for _, m := range ms {
		names, err := keyNames(keyName(name, m.key), m.value)
		if err != nil {
			return nil, err
		}
		out = append(out, names...)
	}
	return out, nil
}

// addValue copies the value that dec is at, with what it lacks of want where both are objects or
// both arrays. Where want is a scalar, the user's value stays. Where want is an object or an array
// and the file holds another kind, it fails.
func addValue(dec *jsontext.Decoder, enc *jsontext.Encoder, want jsontext.Value, name string) ([]string, error) {
	switch want.Kind() {
	case '{':
		if dec.PeekKind() != '{' {
			return nil, errors.New(name + " is not a JSON object")
		}
		return addObject(dec, enc, want, name)
	case '[':
		if dec.PeekKind() != '[' {
			return nil, errors.New(name + " is not a JSON array")
		}
		return addEntries(dec, enc, want, name)
	}
	return nil, copyValue(dec, enc)
}

// addEntries copies the array that dec is at, with the entries of want it lacks at its end. Two
// entries are the same where their canonical JSON is.
func addEntries(dec *jsontext.Decoder, enc *jsontext.Encoder, want jsontext.Value, name string) ([]string, error) {
	have, err := dec.ReadValue()
	if err != nil {
		return nil, err
	}
	entries, err := elements(have.Clone())
	if err != nil {
		return nil, err
	}
	wanted, err := elements(want)
	if err != nil {
		return nil, err
	}
	all := entries
	for _, w := range wanted {
		if !containsValue(all, w) {
			all = append(all, w)
		}
	}
	if len(all) == len(entries) {
		return nil, enc.WriteValue(have)
	}
	if err := enc.WriteToken(jsontext.BeginArray); err != nil {
		return nil, err
	}
	for _, e := range all {
		if err := enc.WriteValue(e); err != nil {
			return nil, err
		}
	}
	return []string{name}, enc.WriteToken(jsontext.EndArray)
}

// members reads a JSON object's members in their order.
func members(v jsontext.Value) ([]member, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(v))
	if _, err := dec.ReadToken(); err != nil {
		return nil, err
	}
	var out []member
	for dec.PeekKind() != '}' {
		name, err := dec.ReadToken()
		if err != nil {
			return nil, err
		}
		key := name.String()
		value, err := dec.ReadValue()
		if err != nil {
			return nil, err
		}
		out = append(out, member{key, value.Clone()})
	}
	return out, nil
}

// elements reads a JSON array's entries in their order.
func elements(v jsontext.Value) ([]jsontext.Value, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(v))
	if _, err := dec.ReadToken(); err != nil {
		return nil, err
	}
	var out []jsontext.Value
	for dec.PeekKind() != ']' {
		value, err := dec.ReadValue()
		if err != nil {
			return nil, err
		}
		out = append(out, value.Clone())
	}
	return out, nil
}

func find(ms []member, key string) (jsontext.Value, bool) {
	for _, m := range ms {
		if m.key == key {
			return m.value, true
		}
	}
	return nil, false
}

func containsValue(vs []jsontext.Value, v jsontext.Value) bool {
	want := v.Clone()
	if want.Canonicalize() != nil {
		return false
	}
	for _, e := range vs {
		got := e.Clone()
		if got.Canonicalize() == nil && bytes.Equal(got, want) {
			return true
		}
	}
	return false
}

// keyName is key as a key of the file: permissions.allow for allow in permissions.
func keyName(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
