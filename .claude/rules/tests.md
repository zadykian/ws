---
paths:
  - "**/*_test.go"
  - "e2e/**"
  - "internal/e2e/**"
  - ".github/workflows/e2e.yml"
  - ".github/workflows/metal.yml"
  - ".github/workflows/stick.yml"
---

# Tests

The design that each test of ws keeps, as [#2502](https://github.com/zadykian/ws/issues/2502)
settled it. The harness's [package comment](../../internal/e2e/e2e.go) says how a case fails, and
[The host job](../../.github/workflows/README.md#the-host-job) how a case joins its job.

- Every test is Go, run by `go test`. No test is a shell script, Bats or goss: one shape names
  each case, and shows what it got beside what it wanted.
- A test imports no test library: no testify and no mock. A unit test fakes ws's effects by
  [effecttest](../../engine/core/effect/effecttest/effecttest.go), a command's process by
  `engine/cli/clitest`, and an HTTP API by `net/http/httptest`.
- An e2e case and CI's setup take no stub, mock or fake: each runs the real tool, service and
  package, as a job proves what a real host does. A cache of downloads or builds may stand, but
  nothing in place of a step that the setup runs. Four stand-ins are allowed, and no other:
  - `install`'s stub releases, `uname`, `ufw` and `curl`, as no release is published to try an
    installer, and the runner is one system. `metal` and `client` run `install.sh` with a real
    build.
  - Telegram's Bot API in `secrets`, as a real bot needs a token and a chat that no runner holds.
    `WS_NOTIFY_API` gives ws its address.
  - The secrets' repository on disk in `secrets`, as the real one needs a key that no runner holds.
  - The script in place of `claude` in the fork cases, as a real one needs a login, and no other
    case tests a session in a fork.
- A unit test takes a stand-in only where the real effect cannot run in a test, as one that needs
  root, Incus or a network. It prefers real pipes, sockets and files.
- A unit test proves ws's own logic, and an e2e case an effect on a real OS: a file, a unit, a
  port or a package. An e2e case stands only where no unit test can prove its claim, as #2503's
  audit dropped each case that one proved.
- A role's test holds what no e2e case sees: an order, a restart, a name that two files share or
  a setting at the OS's default. It holds no other copy of its spec's text.
- A check that no CI runner can reproduce is not written, as of a GPU, a real TPM, the LAN or
  the Mac's display. No test is run by hand. `metal`'s TPM is swtpm's.
- An e2e package is one machine's: `e2e/host` serves the host's five jobs, `e2e/guest` runs inside
  `main`, `e2e/client` serves the Mac's `client` and `stick`, and `e2e/install` and `e2e/metal`
  serve their own. They share probes by `e2e/probe`.
  Each step of a job runs one top-level test, by `-test.run`, and `TestCases`'s `-cases` picks
  its parts.
- An e2e test file restates ws's paths and names as literals, and imports no ws package but the
  harness and `e2e/probe`. A wrong value in ws then fails the case, and is not shared with it. A
  step's program beside the tests, as `e2e/host/gocache`, may import ws.
- A top-level e2e test calls `e2e.Gate` first, so `make test` builds it and skips it. Its cases
  run in order on one machine, so none runs in parallel. Each takes `//nolint:paralleltest` with
  its reason, unless its `t.Setenv` forbids parallel runs already.
- A test of `e2e/host`, `e2e/guest`, `e2e/client`, `e2e/install` or `e2e/metal` stops by
  `e2e.Fatal`, a unit test there too. `t.Fatal` prints no error annotation, so golangci's
  `forbidigo` fails it there.
- A test asserts no version or hash of a tool: it reads the pin or the lock, which holds each
  version once. A path that holds a version renders `{{ tool "NAME" }}` in a template.
- A unit test in `ubuntu/cli` that runs ws by `runWs` gets ws's root, whose `unit` reaches the
  real systemd (`units.OSUnits{}`). As root on a live server, it stops units. Build the command's
  group with effecttest's `Units` instead.
- An agent never runs an e2e test with `-e2e`, as it changes the machine that runs it. A failure
  is reproduced by a run of its job on an `e2e/*` branch ([CLAUDE.md](../CLAUDE.md)).
- A new e2e case pays its minutes from its job's 20, and `metal`'s from its 60. Each job repeats
  a first setup of 6 to 11 minutes ([The host job](../../.github/workflows/README.md#the-host-job)).
  So a slow case of little value goes before a job is split.
- A setup or plan that changes nothing still costs about 20 s, 10 of them silent before mise's
  first stage.
