# Spec Delta

## ADDED Requirements

### Requirement: Synchronous unfiltered exact-type history snapshots

The board SHALL expose `All[F any]() []F`, which synchronously returns all retained facts of exact type `F` on that board from one consistent snapshot. `All` SHALL preserve append order and duplicates, omit completion boundaries, and use the same snapshot membership, concurrency, result storage, and lifecycle guarantees as `Query`, without a predicate. A nil or zero-value board SHALL panic synchronously.

#### Scenario: Facts span source lifetimes

- **WHEN** one source for `int` posts `3, 2` and closes, another posts `3, 0` and stays open, and a caller invokes `All[int]()`
- **THEN** the call returns `[]int{3, 2, 3, 0}` without waiting for the open source to close

#### Scenario: Only the requested type and board are read

- **WHEN** a board retains a fact under `string` and the facts `"interface", nil` under `any`, another board retains a fact under `any`, and a caller invokes `All[any]()` on the first board
- **THEN** the result is `[]any{"interface", nil}`

#### Scenario: The requested type is empty

- **WHEN** a caller invokes `All[F]()` on a board with no retained facts or registered sources for `F`
- **THEN** the result has length zero
- **AND** a subsequent direct post of `F` can succeed and appear in a later snapshot

#### Scenario: A post overlaps the read

- **WHEN** a successful post of `F` overlaps `All[F]()`
- **THEN** the result includes every `F` fact accepted before the read began
- **AND** the overlapping fact appears exactly once in append order if accepted before the snapshot, and otherwise is excluded

#### Scenario: The caller edits the returned slice

- **WHEN** a caller replaces a retained pointer in one `All` result
- **THEN** other results and later reads still contain the original pointer
- **AND** the pointed-to value is shared, not copied

#### Scenario: The board is invalid

- **WHEN** a caller invokes `All[F]()` on a nil or zero-value board
- **THEN** it panics on the calling goroutine

## MODIFIED Requirements

### Requirement: Query predicates must be provided

A nil query predicate SHALL cause a synchronous panic before any predicate execution, including when the type has no retained entries. Callers using `Query` to request all candidates SHALL supply an accepting predicate.

#### Scenario: A nil predicate is supplied

- **WHEN** a caller queries an empty or populated type using a nil predicate
- **THEN** Query panics on the calling goroutine instead of returning an empty or unfiltered result
