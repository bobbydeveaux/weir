# notifications Specification

## Purpose
A notification tells people in a chat channel when a run moves. Each workflow names its own channels, through a Slack connection, and what to post about. Weir posts each message after the event it reports, retries it if it fails, and never lets it change the run.

## Requirements

### Requirement: A workflow names the channels it posts to
A definition MAY have a `notify:` block. Each target SHALL have `connection`, `channel` (a name such as `#platform-deploys` or a channel id) and `on`, a list drawn only from `run.started`, `run.succeeded`, `run.failed`, `run.cancelled`, `run.blocked`, `run.resumed`, `step.failed`, `task.waiting` and `task.escalated`. Publishing SHALL refuse a target that breaks this, or whose connection is missing or not of kind `slack`.

#### Scenario: A target that is well formed
- **WHEN** a target names a Slack connection, the channel `#platform-deploys` or `C0123456789`, and `on: [run.started, task.waiting]`
- **THEN** the definition is published

#### Scenario: A target that is not
- **WHEN** a target has no connection, no channel, a channel such as `platform deploys`, an empty `on`, or `run.exploded`, `step.waiting` or `run.*` under `on`
- **THEN** publishing is refused

#### Scenario: A target through the wrong connection
- **WHEN** a target names a connection that does not exist, or an `http` connection
- **THEN** publishing is refused

### Requirement: A notification is queued with the event it reports
When a run records an event that a target's `on` names, Weir SHALL queue one notification for that target in the transaction that records the event. `task.waiting` SHALL mean a `step.waiting` event where the step waits for a person; a step that waits for a callback or an event SHALL queue none.

#### Scenario: A run waits for a person
- **WHEN** a workflow notifies on `run.started`, `task.waiting` and `run.succeeded`, and its run reaches a human step and is then approved
- **THEN** three notifications are queued for its target, in that order

### Requirement: Each workflow posts only to its own channels
A notification SHALL go only to the channel and connection of the target that asked for it. A workflow's events SHALL NOT be posted to a channel that only another workflow names.

#### Scenario: Two workflows, two channels
- **WHEN** one workflow notifies `#platform-deploys` on `run.started` and another notifies `#security-alerts` on `run.failed`, and a run of each starts and the second fails
- **THEN** `#platform-deploys` hears only the first run's start, and `#security-alerts` hears only the second run's failure

### Requirement: The worker posts a notification with chat.postMessage
The worker SHALL post each queued notification as a `POST` to the connection's `base_url` followed by `/chat.postMessage`, with `Authorization: Bearer` and the token, and a JSON body with the target's `channel` and the message as `text`. It SHALL count as posted only when Slack answers below 300 with `ok: true`.

#### Scenario: A message is posted
- **WHEN** a notification is delivered through a Slack connection
- **THEN** the stand-in Slack receives a post to `/chat.postMessage` with the bot token and the target's channel

### Requirement: The message says what happened and where to look
The message SHALL name the workflow's namespace, name and version, the run, and what happened: a failure's message for `run.failed`, `run.blocked` and `step.failed`; and for `task.waiting` and `task.escalated` the step, the role or person asked, the outcomes, and the step's input, cut to 1,500 characters. With `WEIR_CONSOLE_URL` set, the run and the task SHALL be links. Text from a run SHALL be escaped.

#### Scenario: A task is waiting
- **WHEN** a run waits at the step `approve` for the role `release_manager`, with an input that holds `<!channel>`, and the console's address is set
- **THEN** the message names the step, the role and the outcomes, links to the run and to the tasks, and shows the input with `<!channel>` escaped

#### Scenario: No console address
- **WHEN** no console address is set
- **THEN** the message has no links

### Requirement: A failed post is retried and never changes the run
When a post fails, Slack answers 300 or above, or Slack answers `ok: false`, Weir SHALL keep the notification and try it again later, five seconds after the first failure and doubling after each, and give up after eight attempts. Other notifications SHALL NOT wait behind it. A notification MUST NOT change the run it reports on.

#### Scenario: Slack refuses, then accepts
- **WHEN** Slack answers `ok: false` with `not_in_channel` to one post and 500 to the next, and the run succeeds
- **THEN** the run is `succeeded`, and each notification records one attempt and its error
- **AND** once their waits pass both are posted, with two attempts each

#### Scenario: Slack never accepts
- **WHEN** a notification fails for the eighth time
- **THEN** it is given up on, and the run is unchanged

### Requirement: The bot token is never stored or shown
The bot token SHALL be read for the connection's workspace when a message is posted. It MUST NOT be written to the queued notification, a recorded error, an event, the connection's row, or any reply.

#### Scenario: After posts that failed and succeeded
- **WHEN** notifications have been posted, refused and given up on
- **THEN** the token appears nowhere in the outbox, the connections, the events or `GET /v1/connections`

### Requirement: Notifications are listed in a run's record
`GET /v1/runs/{id}/record` SHALL list the run's notifications in the order they were queued, each with its `type`, `step`, `connection`, `channel`, number of `attempts`, when it was queued, when it was posted or given up on, and its last `error`.

#### Scenario: A run with three notifications
- **WHEN** a run's three notifications have been posted
- **THEN** the record lists them in order, each with its channel, one attempt and a time it was posted
