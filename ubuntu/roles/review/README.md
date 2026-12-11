# review

The `review` role runs the rounds of the reviewer [R], the GitHub App `ws-review`, on a pull
request of the author's bot `ws-author[bot]` or of `@zadykian`. Each round runs in the pull
request's own fork of the [reviewer guest](../../../GLOSSARY.md), made by the host's fork service.
So a pull request's code never runs in the guest itself. The role sets up no unit yet.

## Use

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

## Limits

- A try is bounded by an hour, its git and its reads of GitHub as well as claude. The second
  waits 30 s and the third 2 min. Each reads the pull request first, so a try after one that
  posted and then failed answers with that round.
- A usage limit ends the round at once, with no retry and no comment.
- claude takes the token by its env alone, and runs the user's settings alone. A pull request's
  own `.claude/settings.json` and `.mcp.json` load no hook and no server.
- The base's name comes from GitHub, so git takes only a branch's name there.

## See also

- [fork](../fork/README.md#review-rounds): the operation that runs a round, its line and its
  token.
- [gitproxy](../gitproxy/README.md#the-reviewers-token): the reviewer App's tokens.
