# AGENTS.md

Guidance for agents working in etui-go.

## What this repository is

The Go module the locusipse terminal interfaces share: one look, their common parts, and a run screen that follows a long-running run and asks the person when it needs an answer.

It holds no tool's logic. A tool gives it a source of run events and a place to send answers.

## Context routing

| If the work is about… | Read first |
|---|---|
| The look and the common parts, the run screen | the package documentation, once built |
| Go style, layout and tests | [project-standards, Go](https://github.com/locusipse/project-standards/tree/main/go) |
| Git, commits and pull requests | [project-standards, git](https://github.com/locusipse/project-standards/blob/main/general/git.md) |

Register every new top-level document in this table.

## Verify before reporting done

`go vet ./... && test -z "$(gofmt -l .)" && go test ./...`

## Git

Branch, open a draft pull request, and sign off every commit (`git commit -s`).
The owner merges.
