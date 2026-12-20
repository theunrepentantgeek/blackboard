# Tasks

## 1. Error handler option and dispatch

- [x] 1.1 Add string-backed `ErrorResult`, its named values, and `OnError`; verify nil validation, last-option-wins behavior, and option reuse with focused tests.
- [x] 1.2 Dispatch callback failures through the handler without library locks; verify default pause, explicit pause, continue, repeated failures, and no retry with focused tests.
- [x] 1.3 Document the option, results, `Error()` and `ClearError()` semantics; verify examples and public comments match the specified contract.
- [x] 1.4 Verify invalid results and handler panics follow normal Go panic behavior with isolated tests.

## 2. Ordering and cancellation

- [x] 2.1 Verify a blocked handler delays later filters, messages, and completion, while `Error()` and `ClearError()` remain safe and cannot pre-clear the pending failure.
- [x] 2.2 Verify cancellation before and during the handler, including self-cancellation and both results, remains non-blocking, calls the handler once, preserves unhandled errors, and suppresses later messages and completion.
- [x] 2.3 Verify continued failures advance across retained completion boundaries without clearance or another post; verify paused failures still require clearance.

## 3. Integration

- [x] 3.1 Run the existing Go test suite and race checks to verify subscription behavior and concurrent controls remain compatible.
