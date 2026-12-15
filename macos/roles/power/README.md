# The Mac's power

The `power` role keeps the display on while the Mac is on power, as a session that a server's work
keeps open needs. The battery keeps its own sleep.

## Use

To see the setting, run `pmset -g custom` and read `displaysleep` under `AC Power:`.

## See also

- [updates](../updates/README.md), which keeps the App Store's updates off.
- [The Mac's checks](../../checks/README.md): trial 6 reads the setting.
