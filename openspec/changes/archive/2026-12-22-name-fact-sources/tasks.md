# Tasks

## 1. Named source history and admission

- [x] 1.1 Change source registration to require a non-empty name and return an error for duplicate or empty names; verify exact-type and board isolation, lifetime uniqueness, and concurrent duplicate registration with focused source tests.
- [x] 1.2 Record one named boundary per source closure under the history lock; verify overlapping sources, empty sources, repeated/concurrent close, post/close ordering, and query exclusion with focused source and completion tests.
- [x] 1.3 Reject direct posts after the first successful source registration, including after closure; verify direct-post races, pre-registration posts, and type/board isolation with focused tests.
- [x] 1.4 Update source and board API documentation and source-related examples; verify examples compile and describe error handling and permanent direct-post exclusion.

## 2. Completion subscriptions

- [x] 2.1 Deliver the source name to `WhenComplete` for every boundary; verify ordered live and historical delivery, filtering, pauses, cancellation, and independently progressing subscriptions with focused completion tests.
- [x] 2.2 Implement `WhenAllSourcesComplete` as a replaceable completion option with per-subscription state; verify subset completion, other sources, historical and mixed replay, duplicate/missing names, invalid inputs, and reused or overridden options with focused tests.
- [x] 2.3 Update subscription documentation and examples for named completions and subset milestones; verify examples compile and make clear that all facts remain eligible and later sources can post.

## 3. Integration

- [x] 3.1 Migrate remaining existing callers and tests to named sources and named callbacks; verify the complete Go test suite and race checks pass.
- [x] 3.2 Run the repository's existing formatting, lint, and build checks; verify no code or example retains the anonymous-source API.
