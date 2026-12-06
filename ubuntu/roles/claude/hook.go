package claude

import _ "embed" // RecordHook is the role's file.

// RecordHook is the settings key, a JSON object, that adds the SessionStart hook which records the
// conversation that a fork's claude opens.
//
//go:embed files/hook-record.json
var RecordHook []byte
