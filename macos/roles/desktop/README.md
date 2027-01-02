# The Mac's desktop

The `desktop` role sets the Dock, Finder, windows, sounds, screenshots, the menu bar and dark mode
as the user's preferences, by [`mise.macos.toml`](mise.macos.toml), and the wallpaper to Stone.
mise writes each value that is missing or differs, as the user.

## Use

- Change a value in `mise.macos.toml` at the type that the Mac holds. TOML's `1.0` is a real and
  its `0` an integer. A value of another type reads as different, and setup's plan then shows a
  change ([What the Mac reports](../../README.md#what-the-mac-reports)).
- Log out after the first run: the Dock, Finder and the menu bar read their preferences again at
  a log out, as mise restarts none of them.

### The menu bar

Of Apple's items, the bar shows Wi-Fi, Battery, the input menu, the clock, and Focus while a mode
is on. The clock shows the day of the week and the date, and time reads 24-hour in every app.
Spotlight's item is hidden. Sound, Now Playing, Voice Control, AirDrop, Keyboard Brightness,
Display, Screen Mirroring, Bluetooth, Time Machine and Fast User Switching stay out of the bar.

Each of Control Center's items is an int of the current host's `com.apple.controlcenter`, at the
value that Settings writes on macOS 27. Hidden, most read 8, AirDrop 24 and Keyboard Brightness 9.

The bar's order and the apps' switches, "Allow in the Menu Bar", stay by hand
([the runbook](../../runbook.md#what-stays-by-hand)). macOS keeps them in group containers that
the terminal cannot read, and rewrites them.

### The wallpaper

The formula `wallpaper` takes `latest`, outside the SHA-256 rule, as Homebrew keeps the current
bottle alone ([The formulae](../devtools/README.md#the-formulae)).
`ws macos upgrade` upgrades it ([The upgrades](../../runbook.md#the-upgrades)). Its unit sets Stone
on each screen, as the user, in the login session.

## Limits

- Dark mode holds by `AppleInterfaceStyleSwitchesAutomatically` set to false. With Appearance at
  Auto, macOS drops `AppleInterfaceStyle` by day, and mise deletes no key.
- The screen saver's delay and the menu bar's items are preferences of the current host.
- Control Center may rewrite an int, and `ws macos setup --plan` then shows a change. The client
  job's second run catches a rewrite on its runner. A key that drifts on the Mac later leaves ws.
- Focus and Stage Manager keep macOS's default. Focus's switch writes no key, and Stage Manager's
  sits in a data blob of Control Center's. Siri's item never shows, as Siri is off.
- Apple's VPN item keeps its default, as the VPN's profile is set by hand. Tailscale's own item is
  an app's switch.
- 24-hour time holds by `AppleICUForce24HourTime` and `AppleICUForce12HourTime`, which Settings
  writes where its switch goes against the region's format.
- Only a Mac shows that the bar holds what the ints say after a log out. The client job proves the
  writes and their types alone.
- The wallpaper's unit needs the login session. A run outside it, as over ssh before anyone logs in,
  sees no screen, and the unit's check fails.
- The wallpaper covers each screen's current Space alone.
- CI drops the wallpaper's unit and formula, as a runner has no screen.
