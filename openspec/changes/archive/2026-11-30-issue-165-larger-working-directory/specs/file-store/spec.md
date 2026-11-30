## MODIFIED Requirements

### Requirement: A file that is too large is refused and nothing of it is kept
A store SHALL accept a file of at most 32 MB. A larger one SHALL be refused as too large, and no part of it SHALL remain in the store. A store SHALL also accept one file with a limit given for that file alone, in place of its own: this is how an agent's working directory is kept. A file over the limit it was given SHALL be refused in the same way.

#### Scenario: A file over the limit
- **WHEN** a file larger than the store's limit is put
- **THEN** the put fails as too large
- **AND** reading the key afterwards finds no file

#### Scenario: A file given more room
- **WHEN** a file larger than the store's limit is put with a limit of its own that it fits
- **THEN** it is kept

#### Scenario: A file over the room it was given
- **WHEN** a file is put with a limit of its own that it does not fit
- **THEN** the put fails as too large
- **AND** reading the key afterwards finds no file
