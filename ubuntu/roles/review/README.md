# review

The `review` role runs the rounds of the reviewer [R], the GitHub App `ws-review`, on a pull
request of the author's bot `ws-author[bot]` or of `@zadykian`. Each round runs in the pull
request's own fork of the [reviewer guest](../../../GLOSSARY.md), made by the host's fork service.
So a pull request's code never runs in the guest itself.

## Use

One guest of a host at most takes `WS_REVIEW`: `review`, with no file, by default. Another takes it
by its own `values.yml`, once `WS_REVIEW: null` in `/etc/ws/guests/review/values.yml` turns the
default off. The key's three knobs are 5, 5 and 2 by default. `parallel` is the rounds that run at
once on the host, `rounds` a pull request's rounds, and `exchanges` the replies a thread takes.

### Asking for a round

In any guest or fork but the reviewer's, run `ws ubuntu guest review round PR`. PR is
`OWNER/REPO#N`, or `N` in the repository that gh finds in the current directory. The command asks
the host's fork service for a round, and holds until [R] posted it. It prints what the round
printed ([A round](#a-round), step 7), and exits with the round's code. The author's session runs
it by its skill, `review-ask` ([claude](../claude/README.md)). On a pull request with no live
author, the maintainer runs it in any guest and answers the threads.

- A call for a head whose round runs joins that round, and a call for a reviewed head prints its
  round. So a dropped connection loses no round: it exits 75, and a second call joins the round.
- The service's own refusals exit 64 on a bad call, and 69 on a host with no reviewer guest or
  no claude token. The command exits 69 too on the host itself and in a guest with no fork service.
  The refusals exit 75 where the pull request's fork is busy or the forks are at a cap, and 77 in
  the reviewer guest and its forks.
- The Mac's ws holds no such command: a session there is root on the host, within reach of the
  reviewer App's key.

### A round

The host's fork service runs `ws ubuntu guest review run OWNER/REPO#N` in the pull request's
fork ([Review rounds](../fork/README.md#review-rounds)), with the claude token of
`WS_REVIEW_CLAUDE_TOKEN` as its standard input's first line. The command:

1. Refuses a call outside a fork of the guest that takes `WS_REVIEW`, and a fork that took
   another pull request.
2. Reads the pull request through gh, which the host's git proxy answers as `ws-review[bot]`.
3. Refuses a pull request that GitHub does not show [R], one that is not open, and one by another
   author than `ws-author[bot]` and `@zadykian`.
4. Answers at once where [R] reviewed the head, or where its rounds reached `WS_REVIEW`'s
   `rounds`.
5. Fetches the pull request's head and base into `/root/review/OWNER/REPO/N`, and checks the head
   out.
6. Writes the round's input, `/var/lib/ws/review/round.json`, and runs claude there with the
   skill `/review-round`.
7. Prints the round that [R] posted: its verdict, its text, and each open thread.

### The round's input

The input holds the pull request with its reviews, threads and comments, of three authors alone:
`ws-author[bot]`, `@zadykian` and `ws-review[bot]`. Anyone else's text could steer the session, so
it never reaches it. A thread keeps their comments, and goes where none is left.

### The marks

[R] ends each review with a mark, `<!-- ws-review round=K head=SHA -->`. The marks hold the
state between rounds, so a fork holds nothing that its removal loses:

- The last mark's head equal to the pull request's says the head is reviewed.
- The count of rounds is the last mark's.
- The session is one a pull request, by an id that the pull request gives. Its transcript is on
  the guest's shared claude volume, so a new fork resumes it.

### The exit codes

| Code | Meaning |
|---|---|
| 0 | A round posted, or one at this head answered |
| 1 | Three tries failed, and [R] tagged `@zadykian` with the cause where it read the pull request |
| 64 | A call that no fork of the reviewer guest takes |
| 65 | A pull request that GitHub does not show, is closed, or is by another author |
| 75 | claude's usage limit: the error names its reset |

## Limits

- A try is bounded by an hour, its git and its reads of GitHub as well as claude. The second
  waits 30 s and the third 2 min. Each reads the pull request first, so a try after one that
  posted and then failed answers with that round.
- A usage limit ends the round at once, with no retry and no comment.
- claude takes the token by its env alone, and runs the user's settings alone. A pull request's
  own `.claude/settings.json` and `.mcp.json` load no hook and no server.
- The base's name comes from GitHub, so git takes only a branch's name there.
- A round's fork outlives its pull request: the fork service removes a clean one past its idle
  ([Idle forks](../fork/README.md#idle-forks)). One that holds work, a fork or a failed check waits
  for a person.

## See also

- [fork](../fork/README.md#review-rounds): the operation that runs a round, its line and its
  token.
- [gitproxy](../gitproxy/README.md#the-reviewers-token): the reviewer App's tokens.
