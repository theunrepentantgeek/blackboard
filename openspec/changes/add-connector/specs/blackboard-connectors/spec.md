# Spec Delta

## Purpose

Give a participant one named handle that posts facts of several types and owns the lifecycle of the typed sources behind them, so setup failure and completion are handled in one place.

## ADDED Requirements

### Requirement: Opening a connector claims its name for every fact type

The board SHALL expose `OpenConnector(name string) (*Connector, error)`. A successful open SHALL claim the name for every fact type on that board for the board's lifetime, including after the connector ends. Opening SHALL NOT register sources, append facts, or record boundaries.

#### Scenario: A connector is opened

- **WHEN** an application opens a connector named `scanner` on a board
- **THEN** it receives a usable connector and a nil error
- **AND** no fact type on that board gains a fact, boundary, or registered source

#### Scenario: A claim outlives its connector

- **WHEN** the connector named `scanner` has completed or been canceled
- **THEN** the name `scanner` remains claimed on that board

#### Scenario: Claims are per board

- **WHEN** a connector named `scanner` is opened on one board
- **THEN** a connector or standalone source named `scanner` can still be opened on another board

### Requirement: Connector names are validated when opening

`OpenConnector` SHALL return an error matching `ErrSourceNameEmpty` for an empty name and an error matching `ErrSourceNameInUse` for a name already claimed by a connector on that board, without claiming the name. An existing standalone source using the name for some fact type SHALL NOT cause the open to fail. Concurrent opens of one name on one board SHALL result in exactly one success.

#### Scenario: A name is claimed twice

- **WHEN** a connector named `scanner` exists and another `OpenConnector("scanner")` is attempted on that board
- **THEN** the second call returns an error matching `ErrSourceNameInUse`

#### Scenario: An anonymous connector is requested

- **WHEN** `OpenConnector("")` is called
- **THEN** it returns an error matching `ErrSourceNameEmpty` and no name is claimed

#### Scenario: A standalone source already uses the name

- **WHEN** a standalone source named `scanner` has been opened for fact type `Package` and `OpenConnector("scanner")` is then called
- **THEN** the connector opens successfully

#### Scenario: Opens race for one name

- **WHEN** concurrent `OpenConnector` calls request the same name on one board
- **THEN** exactly one returns a connector and all others return an error matching `ErrSourceNameInUse`

### Requirement: MustOpenConnector panics instead of returning an error

The board SHALL expose `MustOpenConnector(name string) *Connector`. It SHALL behave as `OpenConnector`, except that where `OpenConnector` would return an error, it SHALL panic with that error and claim no name.

#### Scenario: A claimed name is reused with MustOpenConnector

- **WHEN** a connector named `scanner` exists and `MustOpenConnector("scanner")` is called on that board
- **THEN** the call panics with an error matching `ErrSourceNameInUse`

#### Scenario: MustOpenConnector succeeds

- **WHEN** `MustOpenConnector` is called with an unclaimed, non-empty name
- **THEN** it returns a usable connector

### Requirement: Connector posting creates sources on demand

`Connector` SHALL expose `Post[T any](fact T)`. If the connector has no source for the exact type `T`, the first post of `T` SHALL create one named after the connector. Each post SHALL append the fact to the board's `T` history with the same semantics as `Source[T].Post`. Concurrent first posts of `T` SHALL create exactly one source.

#### Scenario: Facts of several types are posted

- **WHEN** connector `scanner` posts a `Git` fact and then a `Module` fact
- **THEN** each fact is appended to the history of its own exact type
- **AND** each of those types has one source named `scanner` owned by the connector

#### Scenario: Repeated posts reuse the source

- **WHEN** connector `scanner` posts three `Git` facts
- **THEN** all three are appended through one source, in the order the posts were made

#### Scenario: First posts race

- **WHEN** several goroutines make the first posts of `Git` through one connector concurrently
- **THEN** exactly one `Git` source is registered for the connector
- **AND** every accepted fact is appended once

### Requirement: Connect creates a source before posting

`Connector` SHALL expose `Connect[T any]() error`. It SHALL create the connector's source for `T` if one does not exist and return nil, with no fact appended. If the source already exists, `Connect` SHALL return nil and have no other effect. A connected type SHALL receive a boundary when the connector ends, even if no fact of that type was posted.

#### Scenario: A type is connected before any post

- **WHEN** connector `scanner` connects `Fatal` and later completes without posting a `Fatal` fact
- **THEN** the `Fatal` history contains one completion boundary named `scanner` and no facts

#### Scenario: A type is connected twice

- **WHEN** `Connect[Git]()` is called after `Git` already has a source on that connector
- **THEN** it returns nil and no source is registered or boundary recorded

### Requirement: MustConnect panics instead of returning an error

`Connector` SHALL expose `MustConnect[T any]()`. It SHALL behave as `Connect[T]`, except that where `Connect[T]` would return an error, it SHALL panic with that error.

#### Scenario: MustConnect hits a clash

- **WHEN** a standalone source named `scanner` exists for `Package` and connector `scanner` calls `MustConnect[Package]()`
- **THEN** the call panics with an error matching `ErrSourceNameInUse`

### Requirement: Failing to create a source cancels the connector

If the connector fails to create a source for `T`, it SHALL first cancel every source it has already created, recording their cancellation boundaries. The connector then ends, and no source is registered for `T`. `Connect[T]` SHALL then return the error. `Post[T]` and `MustConnect[T]` SHALL panic with it. The error SHALL match `ErrSourceNameInUse` and identify the name and type.

#### Scenario: A post clashes with a standalone source

- **WHEN** a standalone source named `scanner` exists for `Package`, and connector `scanner` has posted `Git` facts and then posts a `Package` fact
- **THEN** the `Git` source records a cancellation boundary named `scanner`
- **AND** the post panics with an error matching `ErrSourceNameInUse`, and no `Package` fact is appended

#### Scenario: Connect reports a clash

- **WHEN** connector `scanner` has connected `Git` and then `Connect[Package]()` clashes with a standalone source named `scanner`
- **THEN** the `Git` source records a cancellation boundary named `scanner`
- **AND** `Connect[Package]()` returns an error matching `ErrSourceNameInUse`

#### Scenario: The connector is used after a failure

- **WHEN** a connector has been canceled because creating a source failed
- **THEN** later posts panic with an error matching `ErrSourceClosed`

### Requirement: Connector completion and cancellation end all its sources

`Connector` SHALL expose `Complete()` and `Cancel()` with no return value. The first terminal call SHALL complete or cancel every source the connector has created, recording each named boundary. Later calls SHALL have no effect. Types the connector never posted or connected SHALL receive no boundary.

#### Scenario: A connector completes

- **WHEN** connector `scanner` has posted `Git` and `Module` facts and calls `Complete()`
- **THEN** the `Git` and `Module` histories each record one completion boundary named `scanner` after the connector's facts
- **AND** a subscription using `WhenAllSourcesComplete(callback, "scanner")` on either type observes the milestone

#### Scenario: Cleanup follows success

- **WHEN** a participant defers `connector.Cancel()` and calls `connector.Complete()` before returning
- **THEN** only completion boundaries are recorded

#### Scenario: A type the connector never used

- **WHEN** connector `scanner` completes without posting or connecting `Package`
- **THEN** the `Package` history gains no boundary from the connector

#### Scenario: Concurrent terminal calls

- **WHEN** `Complete()` and `Cancel()` are called on one connector concurrently
- **THEN** exactly one outcome is recorded for every source the connector has created

### Requirement: A closed connector rejects further use

After the connector ends, `Post[T]` and `MustConnect[T]` SHALL panic with an error matching `ErrSourceClosed`, and `Connect[T]` SHALL return such an error. None SHALL create a source or append a fact. A post racing a terminal call SHALL either be accepted before the connector's boundaries or panic without appending.

#### Scenario: A post follows completion

- **WHEN** a connector has completed and `Post[Git]` is called
- **THEN** the call panics with an error matching `ErrSourceClosed` without appending

#### Scenario: Connect follows cancellation

- **WHEN** a connector has been canceled and `Connect[Module]()` is called
- **THEN** it returns an error matching `ErrSourceClosed` and no `Module` source is registered

### Requirement: Invalid connector use fails synchronously

Opening a connector on a nil or zero-value board, or calling any method on a nil or zero-value `Connector`, SHALL panic synchronously without changing board state.

#### Scenario: A connector was not opened through a board

- **WHEN** `Post`, `Connect`, `MustConnect`, `Complete`, or `Cancel` is called on a zero-value `Connector`
- **THEN** the operation panics on the calling goroutine without changing board state
