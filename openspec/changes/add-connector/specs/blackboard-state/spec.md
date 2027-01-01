## ADDED Requirements

### Requirement: Standalone sources reject connector-claimed names

Source registration SHALL reject a name claimed by a connector on that board, for every exact type, including types the connector has not used and after the connector has ended. Rejection SHALL return an error matching `ErrSourceNameInUse` without registering a source or changing history. Names not claimed when registration occurs SHALL remain available under the existing uniqueness rules.

#### Scenario: A connector has claimed the name

- **WHEN** a connector named `scanner` has been opened on a board and a standalone source named `scanner` is registered for any exact type on that board
- **THEN** registration returns an error matching `ErrSourceNameInUse` without changing history or source state

#### Scenario: The claiming connector has ended

- **WHEN** connector `scanner` has completed and a standalone source named `scanner` is registered on that board
- **THEN** registration returns an error matching `ErrSourceNameInUse`

#### Scenario: No connector is in use

- **WHEN** no connector has been opened on a board
- **THEN** source registration accepts and rejects names exactly as it did before connectors existed

#### Scenario: Registration races with a claim

- **WHEN** a standalone registration of `scanner` for `F` overlaps `OpenConnector("scanner")` on one board
- **THEN** either the registration is rejected, or it succeeds and the connector's later attempt to create an `F` source fails with an error matching `ErrSourceNameInUse`
