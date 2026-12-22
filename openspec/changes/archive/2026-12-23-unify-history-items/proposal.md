# Proposal

## Why

History currently encodes completion implicitly as the boundary between fact segments. That representation cannot naturally accommodate additional kinds of control message; a flat sequence of explicitly tagged items provides a uniform foundation without changing today's behavior.

## What Changes

- Replace segmented exact-type history with an append-only `[]item[T]`.
- Introduce a private string-backed `itemKind` enumeration with explicit `Fact` and `Completion` values. Every retained item has a kind; an empty kind is not shorthand for a fact.
- Record the last source's closure as a completion item at its existing position in the shared append order.
- Replace subscription and index segment/fact cursor pairs with a single next-item cursor.
- Keep fact callbacks, filters, queries, and index key extraction fact-only, preserving all existing lifecycle, snapshot, and error behavior.
- Add no further control kinds, public APIs, or dependencies.

## Capabilities

### New Capabilities

None. This change prepares the internal representation for future controls but does not introduce their behavior.

### Modified Capabilities

None. The existing `blackboard-state`, `blackboard-subscriptions`, and `blackboard-indexes` contracts remain unchanged. This pure refactor declares `skip_specs: true` in the change metadata, so no delta specs are needed.

## Impact

The implementation changes are confined to history storage and query snapshots in `blackboard.go`, completion recording in `source.go`, dispatch in `subscription.go`, and incremental catch-up in `index.go`, with focused regression coverage in the existing test files.

Exported signatures, source accounting, retained-history lifetime, and documentation of observable behavior remain unchanged. The string kind adds per-item storage overhead; this change favors inspectability and does not introduce string interning or a compact numeric encoding.
