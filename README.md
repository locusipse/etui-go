# etui-go

A Go module for terminal interfaces: a shared look and two screens. The run
screen follows a long-running run, shows its progress and asks the person when
the run needs an answer. The browser screen shows trees of items with their
detail and lets the person act on them. The module knows nothing about what
either shows: the program that uses it supplies it and takes what comes back.

## Status

Status (2026-12-24): the run screen, its plain output and the browser screen
are built. There is no tagged release and the API may change. It builds for
macOS and Linux on ARM64 and x86-64; the tests that use a pseudo-terminal have
been run on macOS only. The programs in [examples/](examples/) are to try the
screens; no command is released.

## Getting started

Go 1.27 or later.

```sh
go get github.com/locusipse/etui-go
```

Implement `etui.Source`, then call `etui.Run`:

```go
outcome, err := etui.Run(ctx, src, etui.Options{
	RunID:      id,
	AnswerHint: func(p etui.Prompt) string { return "mytool answer " + id + " " + p.ID },
})
switch {
case err != nil:
	return err // ctx cancelled, or the output or the source failed
case outcome.Left:
	// The person left the screen. The run goes on.
default:
	// outcome.State is Finished, Failed or Cancelled.
}
```

[example_test.go](example_test.go) is a whole program's worth of it.

In a terminal the call draws the run screen. Otherwise, or with `TERM=dumb`, it
prints plain lines and reads no input. `NO_COLOR` turns colour off.

| Key | Effect |
|---|---|
| `q`, Ctrl-C | leave the screen; the run goes on (in a text field, Ctrl-C only) |
| arrows, digits, Enter | choose and send the answer to a question |
| `a` or `r`, Enter, `y` | approve or reject, with an optional reason before Enter |
| Esc | go back from an approval's reason or confirmation |
| pgup, pgdn | scroll a long prompt |

`Result` and `Error` of the outcome are untrusted text: clean them before
printing them.

## The browser screen

Implement `etui.BrowseSource` (`Index`, `Items`, `Detail`), then call
`etui.Browse`:

```go
err := etui.Browse(ctx, src, etui.BrowseOptions{Title: "My things"})
if errors.Is(err, etui.ErrNoTerminal) {
	return printPlain(ctx, src) // your own output
}
```

[browse_example_test.go](browse_example_test.go) is a whole program's worth
of it.

| Key | Effect |
|---|---|
| up, down, pgup, pgdn, home, end | move, or scroll the detail |
| right, left | open a branch; close it or go to the parent |
| Enter, Esc | move to the detail and back |
| Tab, Shift-Tab | next, previous view |
| `/` | filter the loaded items; Enter keeps the filter, Esc gives it up |
| `r` | refresh, or try again after an error |
| `?` | help |
| `q`, Ctrl-C | leave (while typing a filter, Ctrl-C only) |

Actions have the keys your source gives them. One that asks to be confirmed
runs on `y`, once its text has been read to the end.

## Documentation

| Document | What it covers |
|---|---|
| [Quickstart](docs/quickstart.md) | Both screens on made-up data, then your own |
| [Guides](docs/guides/README.md) | What a source of each screen has to keep to |
| `go doc github.com/locusipse/etui-go` | Events, prompts, keys and both output modes |
| [Changelog](CHANGELOG.md) | What changed |
| [Contributing](CONTRIBUTING.md) | How to build, check and contribute |

## License

[MIT](LICENSE). The modules in `vendor/` keep their own licences.
