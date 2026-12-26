# Quickstart

See both screens, then show a run of your own.

## See them

Go 1.27 or later. In a clone of this repository:

```sh
go run ./examples/run          # a made-up run that asks two things
go run ./examples/run | cat    # the same run without a terminal
go run ./examples/browse .     # a folder as a tree
```

`q` leaves either screen. `?` lists the keys of the browser screen. Nobody
answers the made-up run without a terminal, so each prompt settles itself after
30 seconds; `-patience 2s` makes that shorter.

## Show a run

```sh
go get github.com/locusipse/etui-go
```

1. Implement `etui.Source` for one run. `Follow` opens its events after a
   sequence number, and `Answer` sends an answer to it.
   [examples/run](../examples/run/main.go) is a whole one.
2. Call `etui.Run` with the source and the run's ID.
3. Look at the outcome: `Left` says that the person left and the run goes on;
   otherwise `State` is how the run ended.

[The run screen](guides/run-screen.md) says what a source has to keep to.

## Show a tree

1. Implement `etui.BrowseSource`: `Index` gives the views, `Items` the children
   of an item, `Detail` the text of one.
2. Call `etui.Browse`. When it returns `etui.ErrNoTerminal`, print your own
   plain output.

[The browser screen](guides/browser-screen.md) says more, with actions.
