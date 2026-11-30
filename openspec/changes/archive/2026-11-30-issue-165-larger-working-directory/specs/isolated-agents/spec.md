## MODIFIED Requirements

### Requirement: The agent fetches its job and its directory from the API
The container SHALL fetch its job with `GET /v1/agent/{token}/job`. When the step has a prepared working directory or documents, the worker SHALL prepare them first, with whatever credential that takes, and the container SHALL fetch them as an archive with `GET /v1/agent/{token}/workspace`. The credential used to prepare the directory MUST NOT reach the container.

#### Scenario: What a job holds
- **WHEN** a container fetches its job
- **THEN** it gets the prompt, the model Weir chose, the output schema, the most its call may spend, the tools the step lists and the limits on what it may write

#### Scenario: The job carries what the run has left
- **WHEN** a step with a budget of 1 dollar runs in a container, in a run that has 0.48 dollars left
- **THEN** the agent in the container is told to stop at 0.48 dollars

#### Scenario: A prepared directory reaches the agent
- **WHEN** a step's workspace handler writes `main.go` on the worker
- **THEN** the agent in the container finds `main.go` in its working directory

#### Scenario: A directory too large to send
- **WHEN** a step's directory packs to more than the server's limit
- **THEN** the step fails with an error that names `WEIR_AGENT_MAX_ARCHIVE_MB`
- **AND** no agent is started

## ADDED Requirements

### Requirement: A setting says how large a working directory may be
The most a directory may pack to SHALL be set with `WEIR_AGENT_MAX_ARCHIVE_MB`: 1024 MB unset when files are kept in a bucket, 30 MB unset when they are kept in Postgres. A server SHALL NOT start when it is not a whole number from 1 to 8192, or is over 256 with files in Postgres. The worker MUST NOT hold the packed directory in memory. A directory over the limit SHALL fail the step, and no agent SHALL be started.

#### Scenario: A directory larger than a file a step may write
- **WHEN** a step's directory packs to more than the file store accepts for one file, and to less than the server's limit for a working directory
- **THEN** the agent in the container finds the directory's files

#### Scenario: The setting is left out
- **WHEN** a server starts with no `WEIR_AGENT_MAX_ARCHIVE_MB`
- **THEN** the limit is 1024 MB if `WEIR_BLOB_URL` names a bucket, and 30 MB if it does not

#### Scenario: A large limit with files in Postgres
- **WHEN** a server with no bucket starts with `WEIR_AGENT_MAX_ARCHIVE_MB=257`
- **THEN** it does not start, and the error names `WEIR_BLOB_URL`
