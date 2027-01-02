package kind

import (
	"errors"

	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/locale"
)

// localeState is the locale Name, generated and the system's (locale.Locale).
type localeState struct {
	// Name is the locale, generated where locale -a lacks it, and set as LANG. A name that glibc's
	// SUPPORTED lacks fails the plan. A locale state takes it.
	Name string `toml:"name"`
	// Hint ends the refusal of a name that glibc does not list: how to give another.
	Hint string `toml:"hint"`
}

func (s localeState) resource(e Env) (resource.Resource, error) {
	if s.Name == "" {
		return nil, errors.New("a locale state takes a name")
	}
	return locale.Locale{M: e.M, Name: s.Name, Hint: s.Hint}, nil
}
