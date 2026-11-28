# The Mac's facts

The Mac's specs, each role's `units.toml.tmpl` under `macos/roles`, are filled with these facts.
`ws unit` on the Mac reads them before it loads a unit:

| Fact | Its meaning |
| --- | --- |
| `.User`, `.Home` | The account that ws runs as and its home, from `USER` and `HOME`. |
| `.VM` | True on a virtual machine, where `sysctl -n kern.hv_vmm_present` prints 1, and false on a real Mac or where sysctl fails. A virtual machine has no Secure Enclave. |
| `.Servers` | Each server of `servers/`, by name: its `.Name` and its values. |
| `.Secrets.FnoxFrom`, `.Secrets.PluginFrom` | fnox and age-plugin-yubikey as mise installed them for the tree, by `mise -C /opt/ws/macos which`, or empty where mise has none. |
| `.SSH.SewardFrom` | seward as mise installed it for the tree, by `mise -C /opt/ws/macos which`, or empty where mise has none. |
| `.Ikeward.From` | ikeward as mise installed it for the tree, by `mise -C /opt/ws/macos which`, or empty where mise has none. |
| `.Ghostty.Config` | The config that Ghostty's menu opens: the first of its four that holds anything, else the first there, else its default. |

Each server's values are `values.Conf`'s fields, the Mac's own keys joined in, as
[the values](../values/README.md) say. The read runs the whole check of the values, so that a bad
value, a bad name or a clash between two servers fails every unit's read. mise's plan then stops
before a change. A Mac with no server yet has no `.Servers`.
