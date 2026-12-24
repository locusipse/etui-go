// Package etui holds the look of a set of terminal interfaces and one screen,
// the run screen: it follows one run, shows its progress and asks the person
// when the run needs an answer.
//
// The program that uses the package gives [Run] a [Source]: the events of one
// run and a way to send an answer. The package knows nothing about what the run
// does.
//
// # Events
//
// Each [Event] has a Seq, from 1 upwards, and says only what changed: the
// state, the step, a progress line, a prompt that opened or was settled, the
// result or the error. An event seen before is ignored. When a stream breaks,
// Run opens another after the last Seq it saw, waiting from 250 ms up to 5 s
// between tries, and says that it is reconnecting. A broken stream never ends
// the run: only an event with a final [State] does, so a source must deliver
// one.
//
// # The run screen
//
// When In and Out are terminals and TERM is not "dumb", Run draws the screen
// on the alternate screen: the state, the elapsed time, the current step, the
// steps done and the latest progress lines. When the run ends, the person
// leaves or the context is cancelled, it restores the terminal and prints how
// things stand. The q key and Ctrl-C leave; in a text field only Ctrl-C does.
// SIGINT and SIGTERM leave too. Leaving never stops the run.
//
// Run does not notice a terminal that goes away: it follows until the run ends
// or the context is cancelled. SIGHUP, which a hang-up raises, ends the process
// by default; a program that catches or ignores it must cancel the context.
//
// # Prompts
//
// A [Question] takes free text, or one of its choices: arrows or a digit
// choose, Enter sends. An [Approval] takes three steps: "a" or "r", a reason
// or nothing and Enter, then "y". Any other key in place of the "y" takes the
// decision back. Approving also needs the whole text to have been on the
// screen; pgup and pgdn scroll it, and a change of width before the end is
// reached starts it from the top again.
//
// A prompt takes keys once it has been on the screen for half a second with no
// key pressed, so keys meant for something else answer nothing. A refused
// answer is shown with its reason and can be sent again. Prompts open at once
// are answered one after another. A window too small to show a prompt's text
// with its answer keys says so and takes no answer.
//
// # Outside a terminal
//
// Run prints the run's ID and then plain lines, one for each event, followed
// by indented blocks for a prompt, a result and an error. It reads no input:
// [Options.AnswerHint] says how to answer from the command line.
//
// # Untrusted text
//
// Text that comes from a run is untrusted: Run never writes its control
// characters, escape sequences or text direction overrides to the output.
// [Outcome.Result] and [Outcome.Error] are returned as the source gave them.
package etui
