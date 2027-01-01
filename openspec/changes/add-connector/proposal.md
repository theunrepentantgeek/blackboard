# Proposal

## Why

A participant that publishes several fact types must open, retain, and close one typed source per type. It must also clean up earlier sources when a later open fails. Participants currently reimplement this bookkeeping themselves, which hides source ownership and error handling (#34). A blackboard-owned connector gives a participant one name, one handle, and one lifecycle across all the fact types it publishes.

## What Changes

- Add a `Connector` that owns one name across all fact types on a board. It posts facts of any type through `Post[T]`. It creates the underlying source for `T` on the first post of that type, and `Connect[T]` creates it earlier. All of a connector's sources share the connector's name.
- Opening a connector claims its name for every fact type on the board, but creates no sources. Claims are kept in a new name registry on the board for the board's lifetime.
- Add dual entry points. `OpenConnector(name) (*Connector, error)` and `MustOpenConnector(name) *Connector` open a connector, and `Connect[T]() error` and `MustConnect[T]()` create a source early. The `Must` variants panic with the error that the other variant would return.
- `Complete()` and `Cancel()` on the connector end every source it has created, with the usual named boundaries. The first call wins and later calls have no effect.
- If the connector fails to create a source, it first cancels every source it has already created. `Post[T]` and `MustConnect[T]` then panic, because the failure is a programming error, and `Connect[T]` returns the error.
- Standalone `Open[F](name)` rejects names already claimed by a connector. A name that standalone sources already use for some types can still be claimed. A clash on those types is found when the connector creates a source for one of them.

## Capabilities

### New Capabilities

- `blackboard-connectors`: One named participant handle that owns and ends typed sources across fact types.

### Modified Capabilities

- `blackboard-state`: Add a requirement that standalone source registration rejects names claimed by a connector.

## Impact

- New public API in the root package: `Connector`, `OpenConnector`, `MustOpenConnector`, `Connector.Post`, `Connector.Connect`, `Connector.MustConnect`, `Connector.Complete`, and `Connector.Cancel`.
- `Blackboard.Open` gains one new rejection (a connector-claimed name) using the existing `ErrSourceNameInUse`. Existing uses of independent sources remain valid, because no name is claimed unless a connector is opened.
- Subscriptions are unchanged. Connector boundaries are ordinary named source boundaries, so `WhenComplete`, `WhenCancelled`, and `WhenAllSourcesComplete("<connector name>")` work as they do today.
- Adds `github.com/rotisserie/eris` as a dependency, used to wrap errors with context.
