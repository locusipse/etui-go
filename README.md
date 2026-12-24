# etui-go

A Go module for terminal interfaces: a shared look and one screen, the run
screen. The run screen follows a long-running run, shows its progress and asks
the person when the run needs an answer. The module knows nothing about what a
run does: the program that uses it supplies the events and takes the answers.

## Status

Status (2026-12-23): the run screen and its plain output are built. There is no
tagged release and the API may change. It builds for macOS and Linux on ARM64
and x86-64; the tests that use a pseudo-terminal have been run on macOS only.
Nothing else is built: no other screen and no command.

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

## Documentation

| Document | What it covers |
|---|---|
| `go doc github.com/locusipse/etui-go` | Events, prompts, keys and both output modes |
| [Changelog](CHANGELOG.md) | What changed |
| [Contributing](CONTRIBUTING.md) | How to build, check and contribute |

## License

[MIT](LICENSE). The modules in `vendor/` keep their own licences.
