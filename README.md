# Blackboard

## Intro

Blackboard is a Go library for sharing typed knowledge between independent
participants working on the same task. Participants receive existing knowledge
when they subscribe, then follow new contributions.

Create one board per investigation or unit of work. Unlike a transient event bus,
a board retains its entire history in memory. It has no persistence, eviction,
retention limit, or reset operation.

## Quick start

Requires Go 1.27 or later.

```sh
go get github.com/theunrepentantgeek/blackboard
```

Open a source, post a clue, then close the source and wait for the participant
to reach that completion boundary:

```go
package main

import (
	"fmt"
	"log"

	"github.com/theunrepentantgeek/blackboard"
)

func main() {
	type Clue struct{ Description string }

	board := blackboard.NewBlackBoard()
	source, err := board.Open[Clue]("initial-discovery")
	if err != nil {
		log.Fatal(err)
	}
	defer source.Close()
	if err := source.Post(Clue{Description: "A fingerprint was found"}); err != nil {
		log.Fatal(err)
	}

	done := make(chan struct{}, 1)
	participant := board.Subscribe(func(clue Clue) error {
		fmt.Println(clue.Description)
		return nil
	}, blackboard.WhenComplete(func(string) {
		done <- struct{}{}
	}))
	defer participant.Cancel()

	source.Close()
	<-done
}
```

Subscriptions run asynchronously. Closing each source records a named boundary;
each participant processes earlier facts before receiving that notification.
Subscriptions stay active across boundaries until explicitly canceled.

**Breaking change:** Sources require unique names and return an error when opened.
`WhenComplete` callbacks receive the name of each closed source.

## Features

- **Typed knowledge:** each exact Go type has its own history and source accounting.
- **Synchronous reads:** `All` snapshots all retained facts of one type; `Query`
  filters a snapshot. Neither creates a subscription or tracks a cursor.
- **Indexed lookup:** `CreateIndex` builds an optional keyed view of retained
  facts that catches up incrementally for repeated lookups by identity.
- **Late participation:** subscribers replay retained entries before following new ones.
- **Independent processing:** each subscription runs serially on its own goroutine;
  a slow participant does not block posting or other participants.
- **Filtering:** `WithFilter` selects entries for one participant without changing
  retained history.
- **Source-owned completion:** closing a named source records its boundary,
  including for empty lifetimes. `WhenComplete` observes each boundary without
  terminating the subscription; `WhenAllSourcesComplete` waits for a chosen subset.
- **Error isolation:** callback errors pause only the affected subscription by
  default. `OnError` can handle them and continue.

## Reference

| API | Purpose |
| --- | --- |
| `blackboard.NewBlackBoard()` | Create an independent board. The zero value is invalid; do not copy a board. |
| `board.Post(fact)` | Append before any source for the exact type is registered, without creating a boundary. An explicit type argument is supported. |
| `board.Open[F](name)` | Register an independent named typed source, returning an error for an empty or reused name. Opening adds no history. |
| `source.Post(fact)` | Append through this source while it is open. |
| `source.Close()` | Close this source idempotently and record its named completion boundary. |
| `board.All[F]()` | Return a `[]F` snapshot of all retained facts of exact type `F`, in append order with duplicates preserved. |
| `board.Query(predicate)` | Synchronously return matching retained entries of the predicate's exact type, in append order with duplicates preserved. |
| `board.CreateIndex(keyFn)` | Create an independent `*Index` of the key function's exact fact type, keyed by its comparable result. |
| `index.Lookup(key)` | Return all retained facts with that key, in append order with duplicates preserved. |
| `index.GetByKey(key)` | Return the fact and `true` only when exactly one retained fact has that key. |
| `board.Subscribe(callback, options...)` | Replay and follow entries for the callback's fact type; return a `Subscription` handle. |
| `blackboard.WithFilter(predicate)` | Process only entries accepted by a predicate of the same exact fact type. |
| `blackboard.WhenComplete(callback)` | Receive the source name once per retained boundary after earlier facts and errors are processed. |
| `blackboard.WhenAllSourcesComplete(callback, names...)` | Notify once when all selected names have completed; continue following history. |
| `blackboard.OnError(handler)` | Handle each fact callback error with `PauseSubscription` or `ContinueSubscription`. |
| `blackboard.AfterCancelation(callback)` | Run once after a canceled subscription finishes admitted work and any resulting error handling. |
| `participant.Error()` | Inspect the subscription's stored, uncleared callback error, if any. |
| `participant.ClearError()` | Clear the error and resume **after** the failed entry; it is not retried. |
| `participant.Cancel()` | Permanently stop the subscription without waiting for an already admitted callback. |

Direct posting after any source for the exact type has been registered returns
an error matching `blackboard.ErrSourcesOpen` through `errors.Is`, even after
all sources close. Posting through a closed source returns
`blackboard.ErrSourceClosed`. Rejected posts append nothing. Direct posting
before the first source is registered never creates a boundary.

Source handles can be copied, but copies share one lifetime: closing any copy
closes that source exactly once. Owners should `defer source.Close()`; a leaked
source prevents its own completion boundary. The zero-value source is invalid.
Names must be non-empty and cannot be reused for the same exact type and board,
even after closure. Opening and closing sources do not execute or wait for
participant work.

Facts and boundaries share one append order within each exact type and board.
Late subscribers replay **every** historical boundary, not just the most recent
one, even if new sources have already opened. Empty lifetimes each record a
boundary; merely catching up, having no open sources initially, and direct posts
do not. Different types have no shared delivery order.

`All` and `Query` return only facts across all lifetimes, never boundaries. Both
copy facts under the type's history lock and exclude posts after the snapshot.
`Query` then runs its predicate once per fact on the calling goroutine, outside
library locks. A nil query predicate panics; use `board.All[F]()` to read all
facts of type `F` without a predicate.

Neither read consumes history or affects subscriptions. Results have independent
slice storage but share referenced data with posted values. Synchronize mutations
of that data and any predicate state shared by concurrent queries; a snapshot
fixes membership, not the contents of referenced objects.

Indexes suit repeated lookups, such as joining facts by identity:

```go
byID := board.CreateIndex(func(clue Clue) string { return clue.ID })
if clue, ok := byID.GetByKey("fingerprint"); ok {
	fmt.Println(clue.Description)
}
```

Each `CreateIndex` call builds its own view and retains its own map of facts, so
create an index once and share the pointer; copies of the pointer share its
progress, but never copy the `Index` value. Creating an index for a single lookup
is an antipattern: use `Query` instead. The board does not track indexes; drop
every pointer to release one. Creating an index does not call the key function.
Instead, each `Lookup` or `GetByKey` catches up: it copies facts retained since
the previous call under the history lock, then calls the key function once per
new fact on the caller's goroutine, outside library locks. Posts, queries,
sources, and subscriptions do not wait for key extraction, but calls through one
index are serialized and the key function must not use the same index.

Each lookup includes every fact accepted before it began and excludes later
posts. An empty result or a `false` from `GetByKey` describes only that snapshot,
not producer completion; use source boundaries to learn when producers finish.
`GetByKey` also returns `false` for multiple matches, including identical
duplicate posts; use `Lookup` to tell the cases apart.

Keys follow Go map equality: interface keys must hold comparable dynamic values,
and keys such as NaN never match. A key must stay stable for each fact, so
synchronize mutation of referenced data it reads. `Lookup` results have
independent slice storage but share referenced data with posted values.
Key function panics propagate; already indexed facts stay indexed and the next
lookup retries the failed fact.

Options are applied in order; the last option of each kind wins. Nil callbacks,
filters, completion functions, error handlers, or options panic synchronously,
as does registering a filter for a different exact type. Panics in user code are
not recovered, and an unrecognized error handler result panics on the worker.

`WhenAllSourcesComplete` waits for a selected subset of names, including completions
replayed from history. It fires once, but subscriptions still receive all facts,
and other sources can open or post afterward. A misspelled name or one no
source will ever use is a programming error that leaves it waiting; sources
can be registered after subscribing. It is an alternative to `WhenComplete`:
the last completion option wins.

An `OnError` handler runs once per failed fact callback, on the same worker
outside library locks. A failure is not visible via `Error()` and cannot be
cleared while the handler runs. `PauseSubscription` (`"Pause"`) stores the error
and pauses dispatch, as without a handler. `ContinueSubscription` (`"Continue"`)
does not store the error and lets the worker proceed through later facts and
boundaries without clearance or another post. Neither result retries the failed
fact.

Callbacks can begin before `Subscribe` returns. If a callback needs its own
subscription handle, synchronize access as shown in [the examples](example_test.go).
Posted values use ordinary Go assignment, not deep copies; synchronize mutation
of shared referenced data.

Always explicitly cancel subscriptions when their owners are finished, including
after a completion callback. `WhenComplete` does not guarantee no later delivery:
do not permanently close a reused output channel from it. Use repeat-safe
notifications, as in [the source example](example_test.go).
Cancellation suppresses completion unless its callback was already admitted.
Admitted callbacks can finish after cancellation, and an admitted fact
callback's error handler still runs if it fails. `Cancel()` does not wait, and an
unhandled error remains observable even if stored after cancellation.
`ClearError()` does nothing after cancellation.

Use `AfterCancelation` to release resources used only by that subscription or
signal that processing has stopped. It runs once on the worker, outside library
locks, after admitted filters, callbacks, and resulting error handling finish.
It can run before an external `Cancel()` returns. A subscription callback must
not wait for its own shutdown notification, and the notification must return
for the worker to exit. Release board and handle references when finished so
retained knowledge can be reclaimed.

See [package documentation](doc.go) for the full lifecycle and concurrency contract,
and [examples](example_test.go) for queries, indexes, filtering, error recovery, and completion.

## Development

Open the repository in a Dev Container to use the preinstalled development
tools, or install Go locally and run:

```sh
./dev.sh -c "task verify"
```

The wrapper installs pinned tools under `tools/` when running locally. Run
`./dev.sh -c "task --list"` to see the available tasks. `task verify` checks
formatting, lint, and vet, runs the Go tests, and writes JUnit results to
`out/junit.xml`.
