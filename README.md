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

Post a clue, subscribe to replay it, then complete that type and wait for the
participant to finish:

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
	if err := board.Post(Clue{Description: "A fingerprint was found"}); err != nil {
		log.Fatal(err)
	}

	done := make(chan struct{})
	participant := board.Subscribe(func(clue Clue) error {
		fmt.Println(clue.Description)
		return nil
	}, blackboard.WhenComplete(func() {
		close(done)
	}))
	defer participant.Cancel()

	board.Complete[Clue]()
	<-done
}
```

Subscriptions run asynchronously. Completing a type seals it against further
posts; each participant drains its history before receiving completion.

## Features

- **Typed knowledge:** each exact Go type has its own history and completion state.
- **Synchronous queries:** `Query` filters a snapshot of retained entries without
  creating a subscription or tracking a cursor.
- **Late participation:** subscribers replay retained entries before following new ones.
- **Independent processing:** each subscription runs serially on its own goroutine;
  a slow participant does not block posting or other participants.
- **Filtering:** `WithFilter` selects entries for one participant without changing
  retained history.
- **Explicit completion:** `WhenComplete` finalizes a participant after its type is
  sealed and its history drained, including when that history is empty.
- **Error isolation:** callback errors pause only the affected subscription.

## Reference

| API | Purpose |
| --- | --- |
| `blackboard.NewBlackBoard()` | Create an independent board. The zero value is invalid; do not copy a board. |
| `board.Post(message)` | Append under the inferred exact type, or supply an explicit type argument with `board.Post[T](message)`. |
| `board.Query(predicate)` | Synchronously return matching retained entries of the predicate's exact type, in append order with duplicates preserved. |
| `board.Subscribe(callback, options...)` | Replay and follow entries for the callback's message type; return a `Subscription` handle. |
| `blackboard.WithFilter(predicate)` | Process only entries accepted by a predicate of the same exact message type. |
| `board.Complete[T]()` | Permanently seal type `T`. Idempotent; does not wait for participants or seal other types. |
| `blackboard.WhenComplete(callback)` | Run once after a sealed type's history is consumed and callback errors are cleared. |
| `participant.Error()` | Inspect the subscription's uncleared callback error. |
| `participant.ClearError()` | Clear the error and resume **after** the failed entry; it is not retried. |
| `participant.Cancel()` | Permanently stop the subscription without waiting for an already admitted callback. |

Posting to a sealed type returns an error matching `blackboard.ErrTypeComplete`
through `errors.Is`. Entries are delivered in append order within each type;
different types have no shared delivery order.

Queries work on open and completed types. Candidates are copied under the type's
history lock, then the predicate runs once per candidate on the calling goroutine,
outside library locks. Posts after the snapshot, including posts made by the
predicate, are excluded. Queries do not consume history or affect subscriptions.
A nil query predicate panics; use an always-true predicate to select all entries.
The result has independent slice storage but shares referenced data with posted
values. Synchronize mutations of that data and predicate state shared by concurrent
queries; a snapshot fixes membership, not the contents of referenced objects.

Options are applied in order; the last option of each kind wins. Nil callbacks,
filters, completion functions, or options panic synchronously, as does registering
a filter for a different exact type. Panics in user code are not recovered.

Callbacks can begin before `Subscribe` returns. If a callback needs its own
subscription handle, synchronize access as shown in [the examples](example_test.go).
Posted values use ordinary Go assignment, not deep copies; synchronize mutation
of shared referenced data.

Cancel participants that stop early. Cancellation suppresses completion unless
its callback was already admitted, so callers own any alternative cleanup.
Admitted callbacks can finish after cancellation; user callbacks must return for
their workers to exit. Release board and handle references when finished so
retained knowledge can be reclaimed.

See [package documentation](doc.go) for the full lifecycle and concurrency contract,
and [examples](example_test.go) for queries, filtering, error recovery, and completion.
