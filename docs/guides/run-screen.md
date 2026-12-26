# The run screen

`etui.Run` follows one run that goes on somewhere else. It stops following when
the run ends, the person leaves or the context is cancelled. It never stops the
run. A whole program is in [examples/run](../../examples/run/main.go).

## Events

- Number them from 1 upwards, without reusing a number. `Follow(ctx, after)` gives
  those above `after`, oldest first. `Run` calls it again when a stream breaks.
- Fill in only what changed. An empty field says nothing.
- End the run with an event whose state is `Finished`, `Failed` or `Cancelled`. A
  stream that ends without one is taken for a broken connection, and is opened
  again.
- Return soon after the context is cancelled: `Run` waits for the source.

## Prompts

An event opens a prompt with `Prompt` and closes it with `Settled`. Send `Settled`
also when somebody answered elsewhere.

| Kind | The person gives | `Answer` receives |
|---|---|---|
| `Question` | text, or one of `Choices` | `Text` |
| `Approval` | approve or reject, a reason if they want, then `y` | `Decision` and `Reason` |

Put all that is being approved in the approval's `Text`. The person cannot approve
before its end was on the screen.

Return `etui.ErrSettled` from `Answer` when the prompt was already answered. For
any other error, its text is shown and the person can try again.

## Without a terminal

`Run` prints plain lines and reads nothing. Give `AnswerHint` so that each prompt
is printed with the command that answers it. `Run` keeps following until the run
ends; cancel the context if you want to return at a prompt.

## Afterwards

`Outcome.Result` and `Outcome.Error` are as the source gave them. Clean them
before you print them if the run's text is not yours.
