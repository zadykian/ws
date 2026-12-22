// Package e2e is the harness of ws's e2e tests, the packages under e2e/. CI's long jobs build
// each with go test -c and run it on the machine they set up, with -e2e. Each top-level test calls
// [Gate] first, so make test builds and skips them.
//
// A top-level test runs its cases in order, never in parallel, each a subtest named by its case:
//
//   - [Must] runs a call that changes state, as a setup or a fork's start. Its failure stops the
//     test.
//   - [Check] runs a probe that only reads. Its failure fails the test, which goes on, unless the
//     probe ran out of its bound: a dead machine then costs one timeout.
//   - [Try] runs a probe of a service outside the runner. Its failure skips the case and warns.
//   - [Script] runs a case whose own cases are its subtests, as a shell case's file was.
//
// A scripted case may check in its body, its checks of no name, as the Mac's shell printed none.
// [Fatal] stops it where a call that changes state fails, as Must does. [Error] reports a probe's
// failure, as Check does. [Warn] prints a warning there. Between the cases too, Fatal stops a test,
// as t.Fatal prints no annotation.
//
// A case is a function of the subtest's context that returns nil where it holds. It runs commands
// by [Run] or [Cmd], each with a bound, and compares their [Result] with what it wants by Exits,
// Refused, Ended, Empty or [Equal]. [Poll] runs a probe until it holds. A long step, as a setup,
// runs by a Cmd with Show. Its output shows as it runs, so that a killed job shows where it stood.
// The Result keeps it for a check that reads it, as [Result.Clean], the warnings check, which fails
// a run that printed a warning. A cleanup that runs commands registers by [Cleanup].
//
// In GitHub Actions, each case of a top-level test prints in a group of its name. A failure prints
// as an error annotation, and a Try's failure as a warning. [Group] prints a text of no case, as a
// failed case's journal, in a group of its own. [Mask] hides a made-up secret in the job's log. The
// harness knows Actions by GITHUB_ACTIONS=true, which sudo drops: a step that runs a test binary
// under sudo passes it on, as sudo GITHUB_ACTIONS=true does.
package e2e
