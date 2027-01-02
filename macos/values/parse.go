// Package values reads each server's values.yml into one struct, and refuses what it cannot hold.
// Parse takes a file's text; ReadFleet reaches the files through a machine.
package values

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Parse reads the text of a server's file. It refuses each key that is unknown, given twice, missing
// or of a wrong value. The Conf holds the keys that read beside a refused one, as the server keeps
// its slot.
func Parse(text string) (Conf, []Error) {
	c, errs := decode(text)
	c.defaults()
	errs = append(errs, c.forms()...)
	if len(errs) == 0 {
		errs = pairs(c)
	}
	return c, errs
}

// decode reads the text as one YAML document, its refusals in ws's words. No text, or comments
// alone, gives no value. A file that is no YAML, holds a second document or a key that is no text
// gives none either.
func decode(text string) (Conf, []Error) {
	var doc yaml.Node
	docs := yaml.NewDecoder(strings.NewReader(text))
	switch err := docs.Decode(&doc); {
	case errors.Is(err, io.EOF):
		return Conf{}, nil
	case err != nil:
		return Conf{}, notYAML(err)
	}
	switch err := docs.Decode(&yaml.Node{}); {
	case err == nil:
		return Conf{}, []Error{{Msg: "the file holds a second YAML document: keep the keys in one"}}
	case !errors.Is(err, io.EOF):
		return Conf{}, notYAML(err)
	}
	root := doc.Content[0]
	if errs := notKeys(root); len(errs) > 0 {
		return Conf{}, errs
	}

	var c Conf
	dec := yaml.NewDecoder(strings.NewReader(text))
	dec.KnownFields(true)
	err := dec.Decode(&c)
	if refused, ok := errors.AsType[*yaml.TypeError](err); ok {
		errs := refusals(root, refused.Errors)
		if c.Slot == "" {
			// A refused key may be WS_SLOT misspelt, or hold it, so the slot is unknown.
			for i := range errs {
				errs[i].Key = ""
			}
		}
		return c, errs
	}
	if err != nil {
		return Conf{}, notYAML(err)
	}
	return c, nil
}

// keyForm ends the refusal of a text that is no table of keys.
const keyForm = ": write one KEY: value a line"

// noKeys is the refusal of a file that is a list or a text, as KEY=value lines are.
const noKeys = "the file is no table of keys" + keyForm

// yamlPrefix opens yaml's errors. The line it names is one short for some of them, so it goes.
var yamlPrefix = regexp.MustCompile(`^yaml: (?:line \d+: )?`)

// notYAML is the refusal of a file that yaml does not read.
func notYAML(err error) []Error {
	return []Error{{Msg: "not YAML: " + yamlPrefix.ReplaceAllString(err.Error(), "") + keyForm}}
}

// notKeys refuses a file that is no table, and each key of it that is no text. yaml passes a null
// key over, and merges the keys of a << into the file's own.
func notKeys(root *yaml.Node) []Error {
	if root.Kind != yaml.MappingNode {
		if root.ShortTag() == "!!null" {
			return nil
		}
		return []Error{{Msg: noKeys}}
	}
	var errs []Error
	for pair := range slices.Chunk(root.Content, 2) {
		if key := pair[0]; key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
			errs = append(errs, Error{Line: key.Line, Msg: "the key is no text" + keyForm})
		}
	}
	return errs
}

// badKey matches yaml's errors that name a key: an unknown one, and one given twice with the line
// of its first.
var badKey = regexp.MustCompile(`(?s)^line (\d+): (?:field (.*) not found in type .*|mapping key "(.*)" already defined at line (\d+))$`)

// refusals words yaml's errors about the keys of root, which name Go's types, in ws's words. A key
// given twice leaves every key unread, so its refusal has no Key.
func refusals(root *yaml.Node, msgs []string) []Error {
	var errs []Error
	var unknown []string
	kind := false
	for _, msg := range msgs {
		m := badKey.FindStringSubmatch(msg)
		if m == nil {
			kind = true
			continue
		}
		line, _ := strconv.Atoi(m[1])
		if first := m[4]; first != "" {
			errs = append(errs, Error{Line: line, Msg: fmt.Sprintf("%s is set already, on line %s", m[3], first)})
			continue
		}
		unknown = append(unknown, m[2])
		errs = append(errs, Error{Line: line, Key: m[2], Msg: fmt.Sprintf("unknown key %q", m[2])})
	}
	if kind {
		errs = append(errs, notScalars(root, unknown)...)
	}
	return errs
}

// notScalars refuses each list and table that root gives a key but the unknown ones, as yaml's
// error names no key.
func notScalars(root *yaml.Node, unknown []string) []Error {
	var errs []Error
	for pair := range slices.Chunk(root.Content, 2) {
		key, value := pair[0], pair[1]
		if value.Kind == yaml.AliasNode {
			value = value.Alias
		}
		if value.Kind != yaml.ScalarNode && !slices.Contains(unknown, key.Value) {
			errs = append(errs, Error{key.Line, key.Value, key.Value + " takes one value, not a list or a table"})
		}
	}
	return errs
}
