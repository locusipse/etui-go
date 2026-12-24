# AGENTS.md

Guidance for agents working in etui-go.

## What this repository is

A Go module for terminal interfaces: one look and a run screen that follows a
long-running run and asks the person when it needs an answer. It knows nothing
about what a run does: the program that uses it gives a source of run events
and a place to send answers. The repository is meant to become public, so it
names no private repository, plan or internal ID.

## Context routing

| If the work is about… | Read first |
|---|---|
| What the module is, its status and keys | [README.md](README.md) |
| The behaviour: events, prompts, both output modes | [doc.go](doc.go) |
| The API: `Source`, `Event`, `Prompt`, `Run` | [source.go](source.go), [run.go](run.go) |
| Following and reconnecting, what is kept of a run | [follow.go](follow.go), [progress.go](progress.go) |
| The plain output | [plain.go](plain.go) |
| The screen: state and keys, drawing, the text field | [screen.go](screen.go), [view.go](view.go), [editor.go](editor.go) |
| Untrusted text, wrapping and cutting | [internal/text](internal/text/) |
| The shared look | [internal/look](internal/look/) |
| The runnable example | [example_test.go](example_test.go) |
| Tests through a pseudo-terminal | [run_pty_test.go](run_pty_test.go) |
| Building, testing, dependencies, pull requests | [CONTRIBUTING.md](CONTRIBUTING.md) |
| What changed | [CHANGELOG.md](CHANGELOG.md) |
| The licence (MIT) | [LICENSE](LICENSE) |
| Go style, layout and tests | [project-standards, Go](https://github.com/locusipse/project-standards/tree/main/go) |
| Git, commits and pull requests | [project-standards, git](https://github.com/locusipse/project-standards/blob/main/general/git.md) |

Register every new top-level document in this table.

## Rules

- Text from a run goes through `internal/text` before it is written.
- No key alone, Enter included, may send an approval.
- Third-party code is in `vendor/` and is never edited.
- No workflow with a push, pull request or tag trigger.

## Verify before reporting done

`make check`

## Git

Branch, open a draft pull request, and sign off every commit (`git commit -s`).
The owner merges.
