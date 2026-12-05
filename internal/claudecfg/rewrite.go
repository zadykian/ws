package claudecfg

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
)

// errNotSettings is the error of a file that is not a JSON object.
var errNotSettings = errors.New("is not a JSON object")

// rewrite returns what body writes from data, a JSON object that body reads whole. It writes as
// claude does: two spaces, a member a line, non-ASCII unescaped, a newline at the end. Empty data
// holds no settings yet.
func rewrite(data []byte, body func(*jsontext.Decoder, *jsontext.Encoder) error) ([]byte, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		data = []byte("{}")
	}
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out, jsontext.WithIndent("  "))
	if dec.PeekKind() != '{' {
		return nil, errNotSettings
	}
	if err := body(dec, enc); err != nil {
		return nil, err
	}
	switch _, err := dec.ReadToken(); {
	case err == nil:
		return nil, errors.New("text after the JSON object")
	case !errors.Is(err, io.EOF):
		return nil, fmt.Errorf("text after the JSON object: %w", err)
	}
	return append(bytes.TrimRight(out.Bytes(), "\n"), '\n'), nil
}
