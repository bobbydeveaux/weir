## Why

People want to hear about a workflow's runs where they already are: a release waiting for approval, a scan that failed. Today Weir can only tell an application, with a hook, and every application has to turn hooks into chat messages itself. Teams also want their own channel per workflow: the release workflow posts to the team that ships, the scanning workflow to the people on call.

Closes issue 168. It is the outbound half of the Slack Pipe; messages from Slack into Weir, and a tool for an agent to post, stay with issue 53.

## What Changes

- A connection can be of kind `slack`. It signs in with a bot token, named by reference like every other secret, and its `base_url` is Slack's API unless another is given.
- A workflow may have a `notify:` block. Each target names a Slack connection, a channel, and what to post about, chosen from a closed list: `run.started`, `run.succeeded`, `run.failed`, `run.cancelled`, `run.blocked`, `run.resumed`, `step.failed`, `task.waiting` and `task.escalated`.
- Publishing refuses a target with no channel, a channel that is not a name or an id, nothing to post about, anything else under `on`, or a connection that does not exist or is not a Slack connection.
- A notification is queued in the outbox in the transaction that records the event, one row per target, and posted by the worker with `chat.postMessage`. It is retried as a hook is, and given up on after eight attempts. It never changes the run.
- The message names the workflow, its version and the run, and says what happened. For a task it says the step, who is asked, the outcomes and what the step was given. With `WEIR_CONSOLE_URL` set, the run and the task are links.
- A run's record lists its notifications.
- The console shows a workflow's notify targets, and a Slack connection as Slack.

Out of scope: messages from Slack, and a tool to post (issue 53); threads; a message per step; incoming-webhook addresses; waiting as long as Slack's `Retry-After` asks.

## Capabilities

### New Capabilities

- `notifications`: a workflow posts its runs' updates to the chat channels it names.

### Modified Capabilities

- `connections`: a connection's kind may be `slack`.

## Impact

- **Code:** `spec/definition.go` (the `notify` block and its rules), `engine/notifications.go` (queueing and delivery), `engine/hooks.go` (the retry loop, shared with hooks), `engine/engine.go` (Slack connections, checks at publish), `engine/views.go` (the record), `worker/slack.go` (posting and the message), `api/api.go`, `cmd/weir/main.go` (`--slack`, `WEIR_CONSOLE_URL`), the console.
- **Database:** migration `00020_notifications.sql` adds `slack` to the kinds of connection and `notify` to the kinds of outbox row.
- **Dependencies:** none. Slack's API is called with the standard library.
- **Rules that must not be weakened:** one transaction per transition holds, since a notification is queued in the transaction that writes its event. Weir stores the token's reference, never the token: the queued row names the connection, and the token is read when a message is posted. A workspace's notifications go only through its own connections, and a run's record is read only within its workspace.
