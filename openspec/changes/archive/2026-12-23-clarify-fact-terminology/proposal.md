# Proposal

## Why

Some consumers mistake the blackboard for a message bus. Terminology should
emphasize that facts remain available without obscuring proactive subscription
notifications.

## What Changes

- Use `F` for fact type parameters and `fact`/`facts` rather than
  `message`/`messages` in implementation and tests.
- Use `fact`/`facts`, including "fact callback" and "fact type," in
  documentation, specifications, errors, and panic text; change
  "no-more-messages guarantee" to "no-more-facts guarantee."
- Describe a failed fact as one the subscription moves on from without retrying
  it. Explain that completion waits for earlier facts to be processed, including
  facts rejected by the filter; processing does not remove retained facts.
- Replace "queued later entries" with "pending later facts," and describe error
  acknowledgement in terms of clearing the error.
- Keep "Query does not consume history," which correctly states the
  non-destructive behavior.
- Preserve notification vocabulary such as subscribe, deliver, dispatch,
  receive, and replay. Do not rename `WhenComplete` or other public API names.
- Preserve runtime behavior; diagnostic strings will change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. This is a terminology change, not a change to specified behavior.

## Impact

Implementation, tests, documentation, diagnostic text, and existing specification
wording are affected. Existing consumers comparing exact diagnostic strings may
need to update those comparisons.
