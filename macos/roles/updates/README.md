# The Mac's updates

The `updates` role stops the App Store's automatic updates of apps: an app that updates itself or
mise's tools stand outside the App Store.

## Use

To see the setting, run `defaults read /Library/Preferences/com.apple.commerce AutoUpdate`, which
prints 0 where the updates are off.

## Limits

- The tools that mise installs are not the App Store's:
  [the runbook](../../runbook.md#what-stays-by-hand) gives their upgrade.
- Apple's documents mark `AutomaticallyInstallAppUpdates` as removed from macOS 27, which may read
  another key than the role's `AutoUpdate`. A real Mac shows whether that key works.

## See also

- [The Mac's checks](../../checks/README.md): trial 6 reads the setting.
