# The browser screen

`etui.Browse` shows trees of items until the person leaves. A whole program is in
[examples/browse](../../examples/browse/main.go).

## Items

- `Index` gives the views, shown as tabs, and the actions on the whole screen.
- `Items` gives the top items of a view, or the children of one. It is called when a
  branch is opened, so a large tree is read only where the person looks.
- `Detail` gives the text beside the selected item.
- Keep an item's ID the same from one reading to the next: the selection and the open
  branches are kept by it.

The methods are called at the same time as each other. An error is shown where the
content would be, and `r` tries again.

## Actions

An action has a key and a label, and one of two functions:

- `Run` works beside the screen and returns one line to show.
- `Handover` gets the terminal, for another program or for `Run` or `Browse`. The
  screen comes back when it returns.

Set `Confirm` for anything that cannot be undone. Its text is shown first, and the
action runs on `y`, never on Enter. Both kinds must return soon after their context is
cancelled.

## Without a terminal

`Browse` returns `etui.ErrNoTerminal` and has written nothing. Print your own output
then.
