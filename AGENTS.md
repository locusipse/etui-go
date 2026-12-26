# AGENTS.md

Guidance for agents working in etui-go.

## What this repository is

A Go module for terminal interfaces: one look, a run screen that follows a
long-running run and asks the person when it needs an answer, and a browser
screen for trees of items and actions on them. It knows nothing about what
either shows: the program that uses it gives a source. The repository is public, so it names
no private repository, plan or internal ID.

## Context routing

| If the work is about… | Read first |
|---|---|
| What the module is, its status and keys | [README.md](README.md) |
| The behaviour: events, prompts, both output modes | [doc.go](doc.go) |
| The run screen's API: `Source`, `Event`, `Prompt`, `Run` | [source.go](source.go), [run.go](run.go) |
| Following and reconnecting, what is kept of a run | [follow.go](follow.go), [progress.go](progress.go) |
| The plain output | [plain.go](plain.go) |
| The run screen: state and keys, drawing, the text field | [screen.go](screen.go), [view.go](view.go), [editor.go](editor.go) |
| The browser screen's API: `Browse`, `BrowseSource`, `Item`, `Action` | [browse.go](browse.go) |
| The browser screen: state and keys, loading and rows, drawing | [browser.go](browser.go), [tree.go](tree.go), [browseview.go](browseview.go) |
| Signals of a screen that hands its terminal over | [signals.go](signals.go) |
| What both screens use: the wait for keys, scrolled text, goroutines | [shared.go](shared.go) |
| Untrusted text, wrapping and cutting | [internal/text](internal/text/) |
| The shared look | [internal/look](internal/look/) |
| Starting with the module; what a source has to keep to | [docs/quickstart.md](docs/quickstart.md), [docs/guides/](docs/guides/README.md) |
| Whole example programs | [examples/run](examples/run/main.go), [examples/browse](examples/browse/main.go) |
| The runnable examples | [example_test.go](example_test.go), [browse_example_test.go](browse_example_test.go) |
| Tests of the browser's state, keys and widths | [browse_test.go](browse_test.go) |
| Tests through a pseudo-terminal | [run_pty_test.go](run_pty_test.go), [browse_pty_test.go](browse_pty_test.go) |
| Building, testing, dependencies, pull requests | [CONTRIBUTING.md](CONTRIBUTING.md) |
| What changed | [CHANGELOG.md](CHANGELOG.md) |
| The licence (MIT) | [LICENSE](LICENSE) |
| Go style, layout and tests | [project-standards, Go](https://github.com/locusipse/project-standards/tree/main/go) |
| Git, commits and pull requests | [project-standards, git](https://github.com/locusipse/project-standards/blob/main/general/git.md) |

Register every new top-level document in this table.

## Rules

- Text from a source goes through `internal/text` before it is written.
- No key alone, Enter included, may send an approval or confirm an action.
- Third-party code is in `vendor/` and is never edited.
- No workflow with a push, pull request or tag trigger.

## Verify before reporting done

`make check`

## Git

Branch, open a draft pull request, and sign off every commit (`git commit -s`).
The owner merges.
