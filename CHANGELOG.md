# Changelog

All notable changes to etui-go are recorded here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Added

- The run screen: `Run`, `Source`, `Stream`, `Event`, `Prompt`, `Answer`,
  `Options` and `Outcome`. In a terminal it shows a run's progress and takes
  answers to questions and approvals; elsewhere it prints plain lines.
- The browser screen: `Browse`, `BrowseSource`, `BrowseOptions`, `Index`,
  `View`, `Item`, `Tone`, `Action` and `ErrNoTerminal`. It shows views of
  trees of items with their detail, filters and refreshes them, and runs the
  actions the source gives.
- A quickstart, a guide to each screen, and two example programs in `examples/`.

### Fixed

- Lines with joined emoji or combining text are no longer cut off by a terminal
  that counts them by code point, on either screen.
- Ctrl-C in a program that an action's `Handover` runs no longer ends the
  browser screen when the interrupt is noticed only after that program ended.
