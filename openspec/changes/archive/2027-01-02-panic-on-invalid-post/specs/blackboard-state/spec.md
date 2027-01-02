# Spec Delta

## MODIFIED Requirements

### Requirement: Typed posting

The board SHALL expose `Post[F any](fact F)` with no return value. A call that returns normally SHALL append one fact under the exact Go type argument `F`. Repeated successful posts of an equal value SHALL remain separate entries. Posting SHALL use Go value-assignment semantics, without deep-copying referenced data.

#### Scenario: A posted fact is available after the call returns

- **WHEN** `Post[F]` returns normally and a new subscription for `F` is created
- **THEN** the posted fact is available for that subscription's historical delivery

#### Scenario: Defined types remain distinct

- **WHEN** an application successfully posts a value of a defined type whose underlying type is `string`
- **THEN** a subscription to that defined type can receive it
- **AND** a subscription to `string` does not receive it

#### Scenario: Interface type arguments are respected

- **WHEN** a value with concrete type `*Record` is successfully posted with the explicit type argument `any`
- **THEN** the entry belongs to the `any` history, not the `*Record` history
- **AND** a subscription to `any` receives that original pointer value

#### Scenario: Nil values remain valid knowledge

- **WHEN** a nil interface is successfully posted as `any` or a typed nil pointer is successfully posted under its pointer type
- **THEN** a matching subscription receives that nil value without a type assertion failure

#### Scenario: Repeated knowledge is not deduplicated

- **WHEN** the same value is successfully posted twice under the same type
- **THEN** both entries are retained for independent delivery

### Requirement: Concurrent append ordering

The board SHALL support concurrent direct and source posting, source opening and termination, and subscription creation without data races or lost accepted facts or boundaries. Each exact type SHALL have one append order shared by its subscriptions. Non-overlapping successful posts SHALL preserve call order; overlapping operations SHALL have one consistent order. No cross-type delivery order SHALL be guaranteed.

#### Scenario: Concurrent participants contribute knowledge

- **WHEN** multiple goroutines successfully post facts of the same type concurrently
- **THEN** every successful post contributes one retained fact
- **AND** all unfiltered, non-canceled subscriptions processing those facts successfully observe the same order

#### Scenario: Sequential contributions preserve order

- **WHEN** a successful post returns before a second successful post of the same type begins
- **THEN** every subscription processing both facts observes the first before the second

#### Scenario: A post races with completion

- **WHEN** `source.Post` overlaps `source.Complete` or `source.Cancel` on the same source
- **THEN** a post ordered before termination appends its fact before the terminal boundary and returns normally
- **AND** a post ordered after termination panics with `ErrSourceClosed` on the posting goroutine without appending

#### Scenario: Opening overlaps the final source closure

- **WHEN** a fresh named source opens concurrently with termination of another source
- **THEN** the terminating source records its own boundary regardless of which operation occurs first
- **AND** accepted posts and boundaries appear in their shared append order

#### Scenario: Direct posting overlaps source registration or closure

- **WHEN** a direct post overlaps opening or terminating a source of its exact type
- **THEN** it succeeds only if no source has been registered at its position in the shared operation order
- **AND** a rejected post panics with `ErrSourcesOpen` on the posting goroutine without appending

### Requirement: Typed posting through a source

`Source[F]` SHALL expose `Post(fact F)` with no return value. A call that returns normally SHALL append one fact to its board's exact-type history using ordinary Go assignment, preserving duplicates and referenced data. Posting through a source closed by `Complete` or `Cancel` SHALL panic synchronously with the exported `ErrSourceClosed` value without appending a fact.

#### Scenario: Sources share one fact history

- **WHEN** two open sources for `F` successfully post facts
- **THEN** queries and subscriptions for `F` observe those facts in the board's shared append order

#### Scenario: Nil and zero values are facts

- **WHEN** a source successfully posts a nil interface, typed nil pointer, or zero value under its exact type
- **THEN** the value is retained as a fact rather than interpreted as a boundary

#### Scenario: Closed source posting fails even after reopening

- **WHEN** a closed source posts a fact, including after another source for its type opens
- **THEN** the call panics on the calling goroutine with `ErrSourceClosed`
- **AND** neither queries nor subscriptions receive the rejected fact

### Requirement: Direct posting rejects registered sources

Direct `board.Post[F]` SHALL panic synchronously with the exported `ErrSourcesOpen` value without appending once any source for `F` has been successfully registered on that board, including after all sources terminate. Before the first registration, direct posting SHALL append normally and SHALL NOT record completion or cancellation boundaries.

#### Scenario: A direct post conflicts with an open source

- **WHEN** an application calls `board.Post[F]` after a source for `F` has opened
- **THEN** the call panics on the calling goroutine with `ErrSourcesOpen`
- **AND** no rejected fact is retained

#### Scenario: Direct posting remains blocked after closure

- **WHEN** all registered sources for `F` have terminated and an application directly posts `F`
- **THEN** the call panics on the calling goroutine with `ErrSourcesOpen` without appending

#### Scenario: Other types and boards remain independent

- **WHEN** a source for `F` is registered on one board and a direct post targets a different exact type or a different board
- **THEN** that source does not cause the post to be rejected
