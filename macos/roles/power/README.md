# The Mac's power and updates

The `power` role keeps the display on while the Mac is on power, as a session that a server's work
keeps open needs. It also stops the App Store's automatic updates of apps. The battery keeps its
own sleep.

## Use

To see both settings, run `pmset -g custom` and read `displaysleep` under `AC Power:`, then
`defaults read /Library/Preferences/com.apple.commerce AutoUpdate`.

## Limits

- The tools that mise installs are not the App Store's:
  [the runbook](../../runbook.md#what-stays-by-hand) gives their upgrade.
- Apple's documents mark `AutomaticallyInstallAppUpdates` as removed from macOS 27, which may read
  another key than the role's `AutoUpdate`. A real Mac shows whether that key works.

## See also

- [The Mac's checks](../../checks/README.md): trial 6 reads both settings.
