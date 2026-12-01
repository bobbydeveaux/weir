## MODIFIED Requirements

### Requirement: A role decides what a key may do
A key's role MUST be `reader`, `proposer`, `writer` or `admin`, and any other role is refused when the key is made. A `reader` SHALL only read. A `writer` SHALL also publish, start, decide, resume and cancel. An `admin` SHALL also list, create and revoke its workspace's keys. The admin key SHALL do anything in any workspace, and only the admin key or a person signed in through a proxy SHALL create a workspace. A request a role does not allow is answered 403.

#### Scenario: A reader tries to start a run
- **WHEN** a key with the role `reader` calls `POST /v1/runs`
- **THEN** the reply is 403

#### Scenario: A writer tries to list keys
- **WHEN** a key with the role `writer` calls `GET /v1/keys`
- **THEN** the reply is 403

#### Scenario: A workspace's key tries to create a workspace
- **WHEN** a key that belongs to `acme` calls `POST /v1/workspaces`
- **THEN** the reply is 403

## ADDED Requirements

### Requirement: A proposer may suggest a workflow and nothing more
A `proposer` SHALL read as a `reader` does, and SHALL also save a draft and discard a draft it saved itself. It MUST NOT publish a draft, a definition or a template, start a run, decide a task, or resume or cancel a run. A `writer` and an `admin` SHALL be able to do everything a `proposer` can, and to discard anyone's draft.

#### Scenario: A proposer saves a draft
- **WHEN** a key with the role `proposer` posts a valid draft to `/v1/drafts`
- **THEN** the reply is 201

#### Scenario: A proposer tries to publish
- **WHEN** that key calls `POST /v1/drafts/{id}/publish` on its own draft, and then `POST /v1/definitions`
- **THEN** each reply is 403, and nothing is published

#### Scenario: A proposer discards someone else's draft
- **WHEN** a proposer's key calls `POST /v1/drafts/{id}/discard` on a draft another key saved
- **THEN** the reply is 403
