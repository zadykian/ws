# review

The `review` role runs the rounds of the reviewer [R], the GitHub App `ws-review`, on a pull
request of the author's bot `ws-author[bot]` or of `@zadykian`. Each round runs in the pull
request's own fork of the [reviewer guest](../../../GLOSSARY.md), made by the host's fork service.
So a pull request's code never runs in the guest itself. The role's one unit, in that guest
alone, is the timer of [the cleanup](#the-cleanup).

## Use

The guest named `review` takes `WS_REVIEW` with no file. Its knobs are 5, 5 and 2 by default:
`parallel`, the rounds that run at once on the host, `rounds`, a pull request's rounds, and
`exchanges`, the replies a thread takes.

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
  no claude token. A guest with no fork service exits 69 too. The refusals exit 75 where the pull request's
  fork is busy or the forks are at a cap, and 77 in the reviewer guest and its forks.
- The Mac's ws holds no such command: a session there is root on the host, within reach of the
  reviewer App's key.

### A round

The host's fork service runs `ws ubuntu guest review run OWNER/REPO#N` in the pull request's
fork ([Review rounds](../fork/README.md#review-rounds)), with the claude token of
`WS_REVIEW_CLAUDE_TOKEN` as its standard input's first line. The command:

1. Refuses a call outside a fork of the guest that takes `WS_REVIEW`, and a fork that took
   another pull request.
2. Reads the pull request through gh, which the guest's git proxy answers as `ws-review[bot]`.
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

### The cleanup

The timer `ws-review-prune.timer` runs `ws ubuntu guest review prune` in the reviewer guest every
10 minutes, and its service runs nothing in a fork. The first run comes 10 minutes after the timer
starts: a new host starts the fork service after its guests' setup, and a run before that fails.
The command removes the forks of rounds whose pull request is merged or closed:

1. It lists the guest's own forks whose label the operation `review` gave.
2. It reads each one's pull request from the fork's root, `/forks/NAME`. A fork that holds none
   took no round, and the fork role's [idle removal](../fork/README.md#idle-forks) takes it.
3. It asks GitHub for the pull requests' states in one query.
4. It removes each merged or closed one's fork with its own forks, whatever work they hold, as
   `fork remove --force --tree` does. GitHub and the shared claude volume hold a round's state.

A fork that the fork service holds busy stays for the next run. A failed removal goes on to the
next fork, and fails the command.

## Limits

- A try is bounded by an hour, its git and its reads of GitHub as well as claude. The second
  waits 30 s and the third 2 min. Each reads the pull request first, so a try after one that
  posted and then failed answers with that round.
- A usage limit ends the round at once, with no retry and no comment.
- claude takes the token by its env alone, and runs the user's settings alone. A pull request's
  own `.claude/settings.json` and `.mcp.json` load no hook and no server.
- The base's name comes from GitHub, so git takes only a branch's name there.
- A guest that drops `WS_REVIEW` keeps the timer, as a unit whose `when` fails plans nothing. Its
  cleanup goes on removing the forks of rounds that it still holds, then finds none.
- The cleanup reads a fork's pull request from a file that the fork's code can write. So it
  refuses a link there and a file that does not read, and asks GitHub of the pull request by the
  query's variables alone. A fork that names another pull request can only have itself removed.

## See also

- [fork](../fork/README.md#review-rounds): the operation that runs a round, its line and its
  token.
- [gitproxy](../gitproxy/README.md#the-reviewers-token): the reviewer App's tokens.
