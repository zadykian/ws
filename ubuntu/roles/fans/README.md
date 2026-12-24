# fans

The `fans` role drives the host's fans on curves of its own, by `ws-fans`, the service of
`ws ubuntu host fans`. It builds the board's fan driver, `nct6687`, with DKMS, as Linux's own
driver reads the board's chip but sets none of its fans. It suits MSI's boards with a Nuvoton
NCT6687D, and leaves any other board alone.

## Use

1. Set the fans in the host's `values.yml`, or keep [the defaults](#the-defaults):
   - `WS_FANS_SENSORS`: each a hwmon channel by its label, an NVIDIA GPU's temperature, the
     average of another sensor over a time, or the highest of several. A sensor names only
     sensors above it.
   - `WS_FANS_CURVES`: each a graph of `[°C, %]` points on a sensor, with a hysteresis and a
     response time, up and down.
   - `WS_FANS_CONTROLS`: each a board's header by its `nct6687` label, on a curve or at a fixed
     speed.
   - `WS_FANS_STEP` and `WS_FANS_INTERVAL`: how far a fan moves in a tick, and the tick.
2. Run `ws ubuntu host values check`, which names the key of a value that the daemon would refuse,
   on any board. `values set` refuses such a value too.
3. Run `ws ubuntu host setup`. A bad value stops it before any write.
4. Read `journalctl -u ws-fans`, which says when a sensor or a fan goes missing or comes back.

`WS_FANS_BOARD_VENDOR` names the board's maker as DMI gives it, MSI's by default. On another
board, or with the value empty, each unit reports itself off. `/sys/class/dmi/id/board_vendor`
holds a host's.

### The defaults

The defaults suit one MSI board, and
[default_fans.go](../../values/default_fans.go) gives them whole:

- `WS_FANS_SENSORS`: `cpu`, coretemp's `Package id 0`, and `gpu`, the NVIDIA GPU 0; the average
  of each over 60 seconds; and `cpu_gpu_max`, the higher of the two averages.
- `WS_FANS_CURVES`: `cpu` and `cpu_gpu_max` from 30% at 50 °C to 60% at 80 °C, and `gpu` 20% up
  to 50 °C, then to 60% at 80 °C. Each takes a hysteresis of 2 °C and a response of 5 seconds,
  up and down.
- `WS_FANS_CONTROLS`: `Pump Fan` on `cpu`, `CPU Fan` on `cpu_gpu_max`, `System Fan #1` on `gpu`,
  and `System Fan #2` at 0%.
- `WS_FANS_STEP` 10% a tick, up and down, and `WS_FANS_INTERVAL` 1 second.

### Secure Boot

With Secure Boot on, the kernel loads `nct6687` only once the firmware trusts Ubuntu's machine
owner key. Until then the run says that the kernel refused the driver, and the board's own curves
drive its fans. To enroll the key, once, at the server's console:

```sh
mokutil --sb-state                                      # SecureBoot enabled
mokutil --import /var/lib/shim-signed/mok/MOK.der       # asks for a one-time password
reboot                                                  # MOK manager: Enroll MOK, the password
```

Then run `ws ubuntu host setup` again, or `modprobe nct6687 && systemctl restart ws-fans`. A new
host's first reboot takes the key along ([The first reboot](../../bare-metal.md#the-first-reboot)).

### The check

The role adds `fans` to `ws ubuntu host doctor`, whose verdict the bot hears
([The checks](../doctor/README.md#the-checks)). It runs `ws ubuntu host fans check`, which passes
where `nct6687` is loaded, and each header and hwmon sensor that `/etc/ws/fans.json` names reads.
ws-fans stays active without them, so no failed unit shows one that is gone. The check `gpu` reads
the GPU ([nvidia](../nvidia/README.md#the-check)), and `units` that ws-fans is active. Another board
passes with a note.

Where the module is not loaded, `dkms status` shows whether DKMS built it for the kernel, and
[Secure Boot](#secure-boot) says how to enroll its key.

## Limits

- A fan whose temperature or header is missing goes back to the board's curve until both return.
  So does every fan when the service stops.
- A header that no control names keeps the board's curve.
- ws-fans reads the GPU's temperature by `nvidia-smi`, which needs NVIDIA's driver
  ([nvidia](../nvidia/README.md)). Without it, the fans on the GPU's temperature keep the board's
  curves.
- The RTX 5080's own fans are off the card, so ws-fans sets no fan through NVIDIA's driver: the
  board's headers cool the GPU.
- The driver's repository tags no releases, so ws pins a commit and its tarball's SHA-256.
- A dry run builds no driver: it says whether a unit would change.

## See also

- `ws ubuntu host fans --help`: the daemon and its check.
- [otelcol](../otelcol/README.md): node_exporter reads the fans' speeds for SigNoz.
- [Fred78290/nct6687d](https://github.com/Fred78290/nct6687d): the driver's source.
