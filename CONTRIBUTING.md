# Contributing to etui-go

The organization's code of conduct and security policy apply; GitHub links
them from this repository once it is public.

## Prerequisites

The Go toolchain that `go.mod` names, and `make`. The dependencies are in
`vendor/`, so a build needs no network.

## Build and test

```sh
make check
```

It runs `gofmt`, `go vet`, `go test -race` and `go mod verify`. It is the gate:
CI does not run by itself.

The tests need no terminal. Some open a pseudo-terminal of their own, and are
skipped where the system has none.

## Dependencies

Each third-party module is code to review and update, so adding one needs a
reason in the pull request. The direct ones:

| Module | Used for | Imported by |
|---|---|---|
| `charm.land/bubbletea/v2` | the terminal: raw mode, keys, window size, drawing | the root package |
| `charm.land/lipgloss/v2` | colours and styles | `internal/look` |
| `github.com/charmbracelet/x/ansi` | cell widths, wrapping and cutting | `internal/text` |
| `github.com/charmbracelet/x/term` | telling whether a stream is a terminal | the root package |

Bubble Tea and `x/term` are imported by the root package rather than wrapped in
an internal one: the screen is a Bubble Tea model.

After a change to `go.mod`, run `go mod tidy` and `go mod vendor`, and never
edit `vendor/`.

## Pull requests

- One logical change per pull request, on a branch named by intent
  (`feat/`, `fix/`, `ref/`, `docs/`, `test/`, `build/`).
- Add an entry under `## Unreleased` in [CHANGELOG.md](CHANGELOG.md) for any
  change a user can see.
- Give the result of `make check` in the pull request.
- Say when a change breaks compatibility of the exported API.
- Sign off every commit (`git commit -s`).

## Reporting bugs

Open an issue with your Go version, platform, terminal and the smallest source
that shows the problem. Report security issues privately, as the security
policy says, not in an issue.
