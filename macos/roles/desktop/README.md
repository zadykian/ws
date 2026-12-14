# The Mac's desktop

The `desktop` role sets the Dock, Finder, windows, sounds, screenshots and dark mode as the user's
preferences, by [`mise.macos.toml`](mise.macos.toml), and the wallpaper to Stone. mise writes each
value that is missing or differs, as the user.

## Use

- Change a value in `mise.macos.toml` at the type that the Mac holds. TOML's `1.0` is a real and
  its `0` an integer. A value of another type reads as different, and setup's plan then shows a
  change ([What the Mac reports](../../README.md#what-the-mac-reports)).
- Log out after the first run: the Dock and Finder read their preferences again at a log out, as
  mise restarts neither.

### The wallpaper

The formula `wallpaper` takes `latest`, as Homebrew keeps the current bottle alone
([The formulae](../devtools/README.md#the-formulae)).
`ws macos upgrade` upgrades it ([the runbook](../../runbook.md#what-stays-by-hand)). Its unit sets Stone on
each screen, as the user, in the login session.

## Limits

- Dark mode holds by `AppleInterfaceStyleSwitchesAutomatically` set to false. With Appearance at
  Auto, macOS drops `AppleInterfaceStyle` by day, and mise deletes no key.
- The screen saver's delay is a preference of the current host.
- The wallpaper's unit needs the login session. A run outside it, as over ssh before anyone logs in,
  sees no screen, and the unit's check fails.
- The wallpaper covers each screen's current Space alone.
- CI drops the wallpaper's unit and formula, as a runner has no screen.

## See also

- [The Mac's checks](../../checks/README.md): trials 2 and 7 read the preferences and the wallpaper.
