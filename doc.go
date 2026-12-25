// Package etui holds the look of a set of terminal interfaces and two screens:
// the run screen, which follows one run, shows its progress and asks the person
// when the run needs an answer, and the browser screen, which shows trees of
// items and lets the person act on them.
//
// The program that uses the package gives [Run] a [Source], the events of one
// run and a way to send an answer, or gives [Browse] a [BrowseSource]. The
// package knows nothing about what either one shows.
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
// # The browser screen
//
// Browse needs a terminal at both ends and TERM other than "dumb". Otherwise it
// reads and writes nothing and returns [ErrNoTerminal], and the program prints
// its own plain output.
//
// A source gives views, shown as tabs, and each view is a tree of [Item]; the
// children of a branch are asked for when it is opened, and the detail of an
// item when it is selected. Loads run beside the drawing. A detail that arrives
// after the selection has moved is dropped, and closing a branch cancels its
// load. An error is shown in place of what failed, and "r" tries again.
//
// Up, down, pgup, pgdn, home and end move; right opens a branch and left
// closes it or goes to the parent. Enter moves to the detail, to scroll it,
// and Esc goes back. Tab and Shift-Tab change the view. "/" filters the loaded
// items by title and status; Enter keeps the filter and the selected match,
// and Esc while typing gives the filter up. Right on a found branch with nothing
// found below it ends the filter and opens the branch. "r" refreshes: the selection, the
// open branches and the scroll are kept by item ID. When the row of the
// selected item goes, the nearest is selected, and the item again if its row
// comes back before the person does anything else. "?" shows the keys, and q
// or Ctrl-C leaves; while the filter is typed only Ctrl-C does.
//
// The list and the detail are side by side from 80 columns, and one at a time
// below. A window under 20 columns or 6 lines takes no key but q and Ctrl-C.
//
// # Actions
//
// An [Action] belongs to an item or to the whole screen. It runs a function
// beside the drawing and shows its one line, or takes the terminal for another
// program, or for Run or Browse. The screen is refreshed after either. One
// action runs at a time, and leaving cancels it.
//
// An action with [Action.Confirm] shows that text first and runs on "y". As for
// an approval, the end of the text must have been on the screen, "y" counts
// after half a second with no key, Enter does nothing, and any key other than
// the scroll keys takes the action back. A window too small to show the text
// says so, and those keys take the action back there too.
//
// A known limit of Bubble Tea: a terminal resized during a handover makes its
// resize listener and the restoring of the terminal use the same fields at
// once, which the race detector reports.
//
// # Widths
//
// Terminals count joined emoji and some combining text in two ways. Both screens
// count each character the wider way, so that nothing is cut off; where the
// terminal counts the narrower way such a line ends early.
//
// # Untrusted text
//
// Text that comes from a source is untrusted: neither screen writes its control
// characters, escape sequences or text direction overrides to the output.
// [Outcome.Result] and [Outcome.Error] are returned as the source gave them.
// The error of [Browse] for a panic in the source is cleaned.
package etui
