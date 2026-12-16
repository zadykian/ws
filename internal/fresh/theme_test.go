package fresh_test

import (
	_ "embed"
	"encoding/json"
	"testing"
)

// themeFile is the theme that both sides' roles write.
//
//go:embed themes/jetbrains-dark.json
var themeFile []byte

func TestTheThemeIsStrictJSONUnderItsName(t *testing.T) {
	t.Parallel()
	var theme map[string]any
	if err := json.Unmarshal(themeFile, &theme); err != nil {
		t.Fatal(err)
	}
	if theme["name"] != "JetBrains Dark" {
		t.Fatalf("name %v, want JetBrains Dark", theme["name"])
	}
	for section, value := range theme {
		colours, isMap := value.(map[string]any)
		if !isMap {
			continue
		}
		for name, colour := range colours {
			triple, isList := colour.([]any)
			if !isList || len(triple) != 3 {
				t.Errorf("%s.%s: %v isn't [r, g, b]", section, name, colour)
			}
		}
	}
}
