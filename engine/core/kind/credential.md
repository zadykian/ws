# The credential kind

A `credential` unit seals an input of the run with `systemd-creds`, as
`/etc/credstore.encrypted/NAME`. A service's `LoadCredentialEncrypted=NAME` finds it there by its
name alone. The kinds' page, [ws's kinds](README.md#the-kinds), holds the rest.

```toml
[credential.NAME]           # NAME is the credential's, and its file's
envvar = "VAR"              # the input it seals: a variable that the side hides
hint = "…"                  # ends the error of a credential that does not open
```

- **The key.** The seal takes `--with-key=host+tpm2` where the fact `tpm` holds, and
  `--with-key=host` where not, never `auto`. `auto` decides by what it finds at each seal, a
  container among them. A TPM missed one boot would seal by the host's key alone, and no plan
  would show it. A decrypt reads the key from the file's own header.
- **The value.** The run's input, as `envvar` takes one: in the run of the side's task alone.
  A variable that the side does not hide fails the load, as no run gives it a value. A side that
  hides none, as a spec's test, reads no input. The value
  reaches `systemd-creds` on stdin, never in an argument, and a change's headline names the
  variable alone.
- **The plan.** Each seal differs, so the bytes of two never match. The plan decrypts the file into
  ws's memory, compares it with the input, and seals anew where they differ, to a pending file that
  replaces the credential whole. A credential that matches plans nothing, so a second run changes
  nothing. A missing one is sealed, root's at `0600`, and the directory, `0700`, made where
  missing.
- **A seal that does not open** fails the plan, ends with `hint`, and stays untouched. A new seal
  over it would hide what changed, such as a TPM gone.
- **An empty input** removes the file. **A run without the task** keeps it and plans nothing, as
  mise keeps a secret file.
