# Tasks

## 1. Fact terminology

- [x] 1.1 Rename fact type parameters from `T` to `F` and fact-related `message`/`messages` identifiers to `fact`/`facts` in implementation and tests. Update the corresponding diagnostic strings and their expectations; run the affected tests.
- [x] 1.2 Update Go documentation, README, and existing specifications to use fact terminology; describe failed facts and filtered facts in terms of subscription progress, use "pending" for later facts and "clear" for error acknowledgement, and retain "Query does not consume history." Preserve active voice and notification terminology; review the diff for unchanged semantics.
- [x] 1.3 Run the Go test suite and review the diff to confirm that behavior, public API names, and notification terminology remain unchanged, and that `WhenComplete` is not renamed.
