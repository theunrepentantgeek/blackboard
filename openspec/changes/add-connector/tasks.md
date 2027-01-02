# Tasks

## 1. Board-wide name claims

- [x] 1.1 Add the claims registry, standalone name index, and `claimsMu` to `Blackboard`. Make `Open[F]` reject claimed names with a wrapped `ErrSourceNameInUse` and index successful registrations under the read lock. Cover claimed names on used and unused types, before and after connector closure, and on another board. Verify that exactly one of a racing standalone open and connector claim succeeds.

## 2. Connector lifecycle

- [x] 2.1 Add `connector.go` with `Connector`, `OpenConnector`, and `MustOpenConnector` (validation, a wrapped `ErrSourceNameEmpty`/`ErrSourceNameInUse`, and zero-value/nil panics). Cover success, an empty name, a second claim, racing opens, and rejection of a name used by a live, completed, or canceled standalone source. Verify with `go test -race ./... -run '^TestOpenConnector|^TestMustOpenConnector'`.
- [x] 2.2 Add `Post[T]`, `Connect[T]`, and `MustConnect[T]`, creating sources on demand under `connector.mu` and posting outside it. Cover multiple types, reuse of a source, racing first posts, connecting an already-connected type, and an empty connected type. Verify with `go test -race ./... -run '^TestConnector(Post|Connect)'`.
- [x] 2.3 Add `Complete()`/`Cancel()`. Cover completion boundaries and the `WhenAllSourcesComplete("scanner")` milestone, deferred cancel after success, concurrent terminal calls, unused types getting no boundary, and use after close (`ErrSourceClosed`). Verify with `go test -race ./... -run '^TestConnector'`.

## 3. Documentation

- [x] 3.1 Document `Connector` in `README.md` (API table and a usage example), `doc.go`, and the method doc comments, including the rule that unused types get no boundary and the recommendation to `MustConnect` promised types. Add an executable `ExampleConnector` in `example_test.go`. Verify with `go test ./... -run '^Example'`.

## 4. Integration checks

- [x] 4.1 Run `task verify`, `go test -race ./...`, and `openspec validate add-connector --strict`. Check the diff against both deltas to confirm that standalone sources behave as before when no connector is opened.
