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

Open a source, post a clue, then mark the source complete and wait for the
participant to reach that completion boundary:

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
	defer source.Cancel()
	source.Post(Clue{Description: "A fingerprint was found"})

	done := make(chan struct{}, 1)
	participant := board.Subscribe(func(clue Clue) error {
		fmt.Println(clue.Description)
		return nil
	}, blackboard.WhenComplete(func(string) {
		done <- struct{}{}
	}))
	defer participant.Cancel()

	source.Complete()
	<-done
}
```

Subscriptions run asynchronously. Each source records one named terminal
boundary. Participants process earlier facts before receiving that notification
and stay active until explicitly canceled.

**Breaking change:** `Source.Close` has been replaced by `Complete` on success
and `Cancel` for early exits. Use `defer source.Cancel()` as cleanup and call
`source.Complete()` after the work succeeds.

**Breaking change:** `board.Post[F](fact)` and `source.Post(fact)` no longer
return an error. Call them as statements and prevent posting after the
lifecycle transitions described below. Keep handling errors from `Open`.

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
- **Source outcomes:** `WhenComplete` and `WhenCancelled` report successful and
  canceled sources by name, including for empty lifetimes. Neither stops the
  subscription; `WhenAllSourcesComplete` waits for a chosen subset to succeed.
- **Connectors:** one named participant can publish multiple fact types and end
  all its typed sources together.
- **Error isolation:** callback errors pause only the affected subscription by
  default. `OnError` can handle them and continue.

## Reference

| API | Purpose |
| --- | --- |
| `blackboard.NewBlackBoard()` | Create an independent board. The zero value is invalid; do not copy a board. |
| `board.Post(fact)` | Append before any source for the exact type is registered, without creating a boundary. An explicit type argument is supported. |
| `board.Open[F](name)` | Register an independent named typed source. Rejects empty names, names reused for the type, and connector claims. Opening adds no history. |
| `source.Post(fact)` | Append through this source while it is open. |
| `source.Complete()` | End this source successfully and record its named completion boundary. |
| `source.Cancel()` | End this source without declaring success and record its named cancellation boundary. |
| `board.OpenConnector(name)` / `board.MustOpenConnector(name)` | Claim a non-empty, previously unused name across all fact types for the board's lifetime, without registering sources. The `Must` form panics on error. |
| `connector.Post(fact)` | Append a fact, creating the connector's named source for that exact type on first use. |
| `connector.Connect[F]()` / `connector.MustConnect[F]()` | Create the named source for `F` without posting a fact. Reconnecting is harmless while open. The `Must` form panics on error. |
| `connector.Complete()` / `connector.Cancel()` | Record the chosen outcome for each connected type. Only the first call takes effect. |
| `board.All[F]()` | Return a `[]F` snapshot of all retained facts of exact type `F`, in append order with duplicates preserved. |
| `board.Query(predicate)` | Synchronously return matching retained entries of the predicate's exact type, in append order with duplicates preserved. |
| `board.CreateIndex(keyFn)` | Create an independent `*Index` of the key function's exact fact type, keyed by its comparable result. |
| `index.Lookup(key)` | Return all retained facts with that key, in append order with duplicates preserved. |
| `index.GetByKey(key)` | Return the fact and `true` only when exactly one retained fact has that key. |
| `board.Subscribe(callback, options...)` | Replay and follow entries for the callback's fact type; return a `Subscription` handle. |
| `blackboard.WithFilter(predicate)` | Process only facts accepted by a predicate of the same exact fact type. |
| `blackboard.WhenComplete(callback)` | Receive the name of every successfully completed source after earlier facts and errors are processed. |
| `blackboard.WhenCancelled(callback)` | Receive the name of every canceled source without stopping the subscription. |
| `blackboard.WhenAllSourcesComplete(callback, names...)` | Notify once when all selected names have completed successfully; continue following history. |
| `blackboard.OnError(handler)` | Handle each fact callback error with `PauseSubscription` or `ContinueSubscription`. |
| `blackboard.AfterCancelation(callback)` | Run once after a canceled subscription finishes admitted work and any resulting error handling. |
| `participant.Error()` | Inspect the subscription's stored, uncleared callback error, if any. |
| `participant.ClearError()` | Clear the error and resume **after** the failed entry; it is not retried. |
| `participant.Cancel()` | Permanently stop the subscription without waiting for an already admitted callback. |

Choose either direct posting or named sources for your application. A direct
post panics with `blackboard.ErrSourcesOpen` once any source for the same exact
type and board has been registered, even after all sources close. A post
through a completed or canceled source panics with `blackboard.ErrSourceClosed`,
even after another source opens. Neither panic appends a fact. Direct posting
before the first source is registered never creates a boundary.

Source handles can be copied, but copies share one lifetime: the first call to
`Complete` or `Cancel` wins, and later calls to either have no effect. This
closes only that source and does not retract any facts it posted. Other sources
can keep posting and choose their own outcomes. Wait for all producers using a
source to finish posting before calling `Complete` or `Cancel`. If you need to
stop active producers, signal them first, then wait before canceling the source.
The zero-value source is invalid.
Names must be non-empty and cannot be reused for the same exact type and board,
even after closure. Opening or ending a source does not execute or wait for
participant work.

Use a connector when one participant owns several typed sources:

```go
type Module struct{ Path string }
type Diagnostic struct{ Message string }

scanner := board.MustOpenConnector("scanner")
defer scanner.Cancel()
scanner.MustConnect[Module]()
scanner.MustConnect[Diagnostic]()

scanner.Post(Module{Path: "example.org/app"})
scanner.Complete()
```

Call `MustConnect` up front for every type the participant promises to produce.
Here `Diagnostic` gets a completion boundary named `scanner` even without a
fact. Types neither connected nor posted get no boundary, so a subscriber
waiting for that name on an unused type won't reach its milestone.

`OpenConnector` returns an error matching `ErrSourceNameInUse` if any standalone
source has ever used the name on this board, even if it ended. A successful claim
prevents future standalone opens of that name on the same board and outlives the
connector. After the connector completes or is canceled, `Connect` reports
`ErrSourceClosed`; `Post` and `MustConnect` panic.

Facts and boundaries share one append order within each exact type and board.
With both outcome callbacks configured, a subscription receives **every**
source's outcome for that type and board, on replay and live. The source name
identifies the event; it does not filter delivery. Empty lifetimes each record
a boundary; merely catching up, having no open sources initially, and direct
posts do not. Different types have no shared delivery order.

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
Instead, each `Lookup` or `GetByKey` catches up to a history snapshot, calling
the key function on the caller's goroutine outside library locks and reusing
committed progress. Posts, queries, sources, subscriptions, and other lookups do
not wait for key extraction. Concurrent lookups may invoke the same key
function concurrently and may extract an in-flight fact more than once; callers
must synchronize callback state and tolerate repeated side effects. Nested
lookups are supported when key-function dependencies terminate; the library
does not detect recursive cycles.

Each lookup includes every fact accepted before it began and excludes posts
accepted after its snapshot. An empty result or a `false` from `GetByKey`
describes only that snapshot, not producer completion; use source boundaries to
learn when producers finish.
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

`WhenAllSourcesComplete` waits for a selected subset of names to complete
successfully, including completions replayed from history. If a watched source
is canceled, the milestone cannot fire; pair it with `WhenCancelled` and check
the name to handle that outcome. Unwatched sources do not affect the milestone,
and subscriptions keep receiving facts. Sources can be registered after
subscribing, but a name that never completes leaves the milestone waiting.
`WhenAllSourcesComplete` is an alternative to `WhenComplete`: the last
completion option wins. `WhenCancelled` is configured independently.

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
after a source outcome callback. Neither outcome guarantees no later delivery:
do not permanently close a reused output channel from either callback. Use
repeat-safe notifications, as in [the source example](example_test.go).
Canceling a subscription suppresses outcome callbacks unless already admitted.
Admitted callbacks can finish after cancellation, and an admitted fact
callback's error handler still runs if it fails. `Cancel()` does not wait, and an
unhandled error remains observable even if stored after cancellation.
`ClearError()` does nothing after cancellation.

Use `AfterCancelation` to release resources used only by that subscription or
signal that processing has stopped. Unlike `WhenCancelled`, it reports
subscription shutdown, not a source outcome. It runs once on the worker,
outside library locks, after admitted filters, callbacks, and resulting error
handling finish.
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
