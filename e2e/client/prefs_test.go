package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// keyboard reads some of keyboard's preferences back with their types. Caps Lock's mapping reads by
// value: defaults prints its integers with no type.
func (m *mac) keyboard(t *testing.T) {
	ctx := t.Context()
	hotkeys := e2e.Run(ctx, "defaults", "export", "com.apple.symbolichotkeys", "-")
	if err := hotkeys.Exits(0); err != nil {
		e2e.Error(t, err)
	} else {
		for _, c := range []struct{ id, path, want, kind string }{
			{"61", "enabled", "true", "bool"},
			{"61", "value.type", "standard", "string"},
			{"61", "value.parameters.2", "1048576", "integer"},
			{"64", "enabled", "true", "bool"},
			{"64", "value.parameters.2", "524288", "integer"},
			{"160", "enabled", "true", "bool"},
			{"160", "value.parameters.0", "108", "integer"},
			{"7", "enabled", "false", "bool"},
			{"21", "enabled", "false", "bool"},
			{"60", "enabled", "false", "bool"},
			{"65", "enabled", "false", "bool"},
			{"164", "enabled", "false", "bool"},
			{"190", "enabled", "false", "bool"},
			{"215", "enabled", "false", "bool"},
			{"260", "enabled", "false", "bool"},
		} {
			got, kind, err := plistValue(ctx, hotkeys.Text(), "AppleSymbolicHotKeys."+c.id+"."+c.path)
			if err != nil {
				e2e.Error(t, err)
			} else if got != c.want || kind != c.kind {
				e2e.Error(t, fmt.Errorf("hotkey %s %s is %q (%s), want %s (%s)", c.id, c.path, got, kind, c.want, c.kind))
			}
		}
	}

	// Caps Lock is Control, in the current host's domain, by value.
	mapping := e2e.Run(ctx, "defaults", "-currentHost", "read", "NSGlobalDomain", "com.apple.keyboard.modifiermapping.0-0-0")
	e2e.Error(t, mapping.Ended())
	for _, want := range []string{"ModifierMappingSrc = 30064771129;", "ModifierMappingDst = 30064771300;"} {
		if !strings.Contains(mapping.Stdout, want) {
			e2e.Error(t, fmt.Errorf("the Caps Lock mapping lacks %q: %s", want, mapping.Text()))
		}
	}

	// The indicator's value is the string 0: mise compares the type.
	kind, value, err := preference(ctx, "NSGlobalDomain", "TSMLanguageIndicatorEnabled")
	if err != nil {
		e2e.Error(t, err)
	} else if kind != "string" || value != "0" {
		e2e.Error(t, fmt.Errorf("TSMLanguageIndicatorEnabled is %s (%s), want 0 (string)", value, kind))
	}

	// The layout's files are root's at 644 and equal the role's, byte for byte.
	bundle := "/Library/Keyboard Layouts/ws.bundle"
	for _, file := range []string{"Contents/Info.plist", "Contents/version.plist", "Contents/Resources/ENG.keylayout",
		"Contents/Resources/RUS.keylayout", "Contents/Resources/ENG.icns", "Contents/Resources/RUS.icns"} {
		e2e.Error(t, same(bundle+"/"+file, "macos/roles/keyboard/files/ws.bundle/"+file))
		e2e.Error(t, stats(ctx, bundle+"/"+file, "%Su %Lp", "root 644"))
	}

	// The two layouts, each by its ID and name, in both arrays, and no layout of Apple's.
	for i, layout := range []struct{ id, name string }{{"-20611", "ENG"}, {"-21268", "RUS"}} {
		n := strconv.Itoa(i)
		for _, c := range []struct{ domain, path, want, kind string }{
			{"com.apple.inputsources", "AppleEnabledThirdPartyInputSources." + n + ".KeyboardLayout ID", layout.id, "integer"},
			{"com.apple.inputsources", "AppleEnabledThirdPartyInputSources." + n + ".KeyboardLayout Name", layout.name, "string"},
			{"com.apple.inputsources", "AppleEnabledThirdPartyInputSources." + n + ".InputSourceKind", "Keyboard Layout", "string"},
			{"com.apple.HIToolbox", "AppleEnabledInputSources." + n + ".KeyboardLayout ID", layout.id, "integer"},
			{"com.apple.HIToolbox", "AppleEnabledInputSources." + n + ".KeyboardLayout Name", layout.name, "string"},
		} {
			e2e.Error(t, inputSource(ctx, c.domain, c.path, c.want, c.kind))
		}
	}
	e2e.Error(t, inputSource(ctx, "com.apple.HIToolbox", "AppleEnabledInputSources", "4", "array"))
	e2e.Error(t, inputSource(ctx, "com.apple.HIToolbox", "AppleEnabledInputSources.2.Bundle ID",
		"com.apple.CharacterPaletteIM", "string"))
	e2e.Error(t, inputSource(ctx, "com.apple.HIToolbox", "AppleEnabledInputSources.3.Bundle ID",
		"com.apple.PressAndHold", "string"))

	// The bundle holds no file but the role's, and every hotkey of keyboard's holds, not the few
	// above alone.
	e2e.Error(t, layoutAlone(bundle, "macos/roles/keyboard/files/ws.bundle"))
	hotkeysHeld(t)
}

// plistValue gives the value at the key path of the plist, as plutil prints it raw, and its type,
// as plutil -type prints it. Each is empty where plutil fails. Its error is that of a plutil that
// did not run to its end.
func plistValue(ctx context.Context, plist, path string) (value, kind string, err error) {
	input := plist + "\n"
	extract := e2e.Cmd{Args: []string{"plutil", "-extract", path, "raw", "-o", "-", "-"}, Stdin: strings.NewReader(input)}.Run(ctx)
	if extract.Code == 0 {
		value = extract.Text()
	}
	typed := e2e.Cmd{Args: []string{"plutil", "-type", path, "-"}, Stdin: strings.NewReader(input)}.Run(ctx)
	if typed.Code == 0 {
		kind = typed.Text()
	}
	return value, kind, errors.Join(extract.Ended(), typed.Ended())
}

// inputSource holds where the value at the key path of the domain's preferences is want, of the
// type kind.
func inputSource(ctx context.Context, domain, path, want, kind string) error {
	export := e2e.Run(ctx, "defaults", "export", domain, "-")
	if err := export.Ended(); err != nil {
		return err
	}
	got, gotKind, err := plistValue(ctx, export.Text(), path)
	if err != nil {
		return err
	}
	if got != want || gotKind != kind {
		return fmt.Errorf("%s %s is %q (%s), want %q (%s)", domain, path, got, gotKind, want, kind)
	}
	return nil
}

// preference gives the preference's type, as defaults read-type names it, and its value, each
// empty where defaults fails. Its args are the domain and the key, after -currentHost for the
// current host's. Its error is that of a defaults that did not run to its end.
func preference(ctx context.Context, args ...string) (kind, value string, err error) {
	typed := e2e.Run(ctx, defaults("read-type", args...)...)
	if typed.Code == 0 {
		kind = strings.TrimPrefix(typed.Text(), "Type is ")
	}
	printed := e2e.Run(ctx, defaults("read", args...)...)
	if printed.Code == 0 {
		value = printed.Text()
	}
	return kind, value, errors.Join(typed.Ended(), printed.Ended())
}

// defaults gives the command line of defaults' verb on args, the domain and the key after
// -currentHost for the current host's. defaults reads -currentHost before its verb alone: after
// it, the flag reads as a domain that does not exist.
func defaults(verb string, args ...string) []string {
	line := []string{"defaults"}
	if len(args) > 0 && args[0] == "-currentHost" {
		line, args = append(line, args[0]), args[1:]
	}
	return append(append(line, verb), args...)
}

// desktop reads each of desktop's preferences back with its type. The Dock and Finder run on:
// mise restarts neither.
func (m *mac) desktop(t *testing.T) {
	preferences(t, []preferred{
		{"com.apple.dock", "tilesize", "integer", "74"},
		{"com.apple.dock", "show-recents", "boolean", "0"},
		{"com.apple.dock", "minimize-to-application", "boolean", "1"},
		{"com.apple.finder", "FXPreferredViewStyle", "string", "clmv"},
		{"com.apple.finder", "NewWindowTarget", "string", "PfHm"},
		{"com.apple.WindowManager", "EnableTilingByEdgeDrag", "boolean", "0"},
		{"com.apple.WindowManager", "StandardHideWidgets", "boolean", "1"},
		{"com.apple.screencapture", "target", "string", "clipboard"},
		{"NSGlobalDomain", "AppleInterfaceStyle", "string", "Dark"},
		{"NSGlobalDomain", "AppleInterfaceStyleSwitchesAutomatically", "boolean", "0"},
		{"NSGlobalDomain", "NSGlassTintAmount", "float", "1"},
		{"NSGlobalDomain", "com.apple.sound.beep.volume", "float", "0"},
		{"NSGlobalDomain", "com.apple.trackpad.scaling", "float", "0.5"},
		{"NSGlobalDomain", "com.apple.sound.uiaudio.enabled", "integer", "0"},
	})
	// The screen saver's delay and the menu bar's items are the current host's.
	preferences(t, []preferred{
		{"com.apple.screensaver", "idleTime", "integer", "7200"},
		{"com.apple.controlcenter", "WiFi", "integer", "18"},
		{"com.apple.controlcenter", "Battery", "integer", "2"},
		{"com.apple.controlcenter", "Sound", "integer", "8"},
		{"com.apple.controlcenter", "NowPlaying", "integer", "8"},
		{"com.apple.controlcenter", "VoiceControl", "integer", "8"},
		{"com.apple.controlcenter", "AirDrop", "integer", "24"},
		{"com.apple.controlcenter", "KeyboardBrightness", "integer", "9"},
		{"com.apple.controlcenter", "Display", "integer", "8"},
		{"com.apple.controlcenter", "ScreenMirroring", "integer", "8"},
		{"com.apple.controlcenter", "Bluetooth", "integer", "8"},
		{"com.apple.controlcenter", "TimeMachine", "integer", "8"},
		{"com.apple.controlcenter", "UserSwitcher", "integer", "8"},
		{"com.apple.Spotlight", "MenuItemHidden", "boolean", "1"},
	}, "-currentHost")
	// The rest of what desktop writes, which no check above reads.
	preferences(t, []preferred{
		{"com.apple.dock", "wvous-br-corner", "integer", "1"},
		{"com.apple.finder", "ShowRecentTags", "boolean", "0"},
		{"com.apple.assistant.support", "Assistant Enabled", "boolean", "0"},
		{"com.apple.screencapture", "target-screenshot", "string", "clipboard"},
		{"com.apple.screencapture", "target-screenrecording", "string", "file"},
		{"com.apple.screencapture", "style", "string", "selection"},
		{"com.apple.menuextra.clock", "ShowDayOfWeek", "boolean", "1"},
		{"com.apple.menuextra.clock", "ShowDate", "integer", "1"},
		{"com.apple.TextInputMenu", "visible", "boolean", "1"},
		{"com.apple.WindowManager", "EnableStandardClickToShowDesktop", "boolean", "0"},
		{"com.apple.WindowManager", "EnableTiledWindowMargins", "boolean", "0"},
		{"com.apple.WindowManager", "EnableTopTilingByEdgeDrag", "boolean", "0"},
		{"com.apple.WindowManager", "EnableTilingOptionAccelerator", "boolean", "0"},
		{"com.apple.WindowManager", "StageManagerHideWidgets", "boolean", "1"},
		{"NSGlobalDomain", "AppleShowAllExtensions", "boolean", "1"},
		{"NSGlobalDomain", "AppleShowScrollBars", "string", "Always"},
		{"NSGlobalDomain", "AppleEnableSwipeNavigateWithScrolls", "boolean", "0"},
		{"NSGlobalDomain", "com.apple.sound.beep.sound", "string", "/System/Library/Sounds/Tink.aiff"},
		{"NSGlobalDomain", "AppleICUForce24HourTime", "boolean", "1"},
		{"NSGlobalDomain", "AppleICUForce12HourTime", "boolean", "0"},
	})
}

// preferred is a preference as a role writes it: its type, as defaults read-type names it, and its
// value. defaults read prints a boolean as 1 or 0.
type preferred struct{ domain, key, kind, want string }

// preferences reads each preference back, and fails t where its type or its value differs. A
// number compares as a number. scope is -currentHost for the current host's preferences.
func preferences(t *testing.T, prefs []preferred, scope ...string) {
	t.Helper()
	for _, c := range prefs {
		args := append(slices.Clip(scope), c.domain, c.key)
		kind, value, err := preference(t.Context(), args...)
		if err != nil {
			e2e.Error(t, err)
			continue
		}
		equal := value == c.want
		if c.kind == "float" || c.kind == "integer" {
			equal = number(value) == number(c.want)
		}
		if kind != c.kind || !equal {
			e2e.Error(t, fmt.Errorf("%s is %s (%s), want %s (%s)", strings.Join(args, " "), value, kind, c.want, c.kind))
		}
	}
}

// number gives the text's number as awk reads it, 0 for a text of none.
func number(text string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0
	}
	return n
}

func TestDefaultsPutsTheCurrentHostBeforeTheVerb(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-currentHost", "com.apple.screensaver", "idleTime"}, "defaults -currentHost read com.apple.screensaver idleTime"},
		{[]string{"com.apple.dock", "tilesize"}, "defaults read com.apple.dock tilesize"},
	} {
		if got := strings.Join(defaults("read", c.args...), " "); got != c.want {
			t.Errorf("defaults(read, %q) is %q, want %q", c.args, got, c.want)
		}
	}
}
