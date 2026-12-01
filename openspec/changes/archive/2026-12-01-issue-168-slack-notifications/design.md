## Context

Weir already has an outbox with retries for hooks (`engine/hooks.go`), connections that name a secret and never store it, and an event log for every run. Slack's `chat.postMessage` takes a bot token, a channel and some text, and answers 200 with `ok: false` for most refusals.

## Decisions

**A bot token, not an incoming webhook.** An incoming-webhook address is tied to one channel and is itself the secret, so a workspace with ten channels would need ten connections and ten secrets. A bot token with `chat:write` lets one connection post to any channel the app is in, and is named by reference like every other credential. A webhook variant can be added later without changing the workflow's YAML.

**`notify:` beside `hooks:`, not a kind of hook.** A hook is for an application: a path, a JSON body, a signature. A notify target is for people: a channel and a sentence. Putting them under one key would mean half the fields apply to each. They share the outbox and the retry loop, which is where the behaviour that matters lives.

**A closed list of what to post about.** Hooks take any name or a family such as `run.*`. A channel is read by people, so a target names exactly what it wants, and publishing refuses anything else, including a misspelling that would otherwise post nothing. The list is the events a person acts on.

**`task.waiting` instead of `step.waiting`.** `step.waiting` is also recorded when a step waits for a callback or an event, which no person needs to hear about. `task.waiting` is the `step.waiting` event whose `for` is `person`. It is a name for a notification, not a new event: the event log is unchanged.

**The message is written by the worker, from facts queued with the event.** The engine queues what happened (the workflow, the run, the step, the task, the failure) in the event's transaction. The worker turns it into text when it posts, so the console's address is a setting of the server that posts, and changing the wording needs no migration.

**One row per target.** A channel that the app was never invited to fails every time; with a row each, it holds back no other channel.

**Text from a run is escaped.** A task's input is written by a workflow and may hold what a third party sent. `&`, `<` and `>` are escaped, so it cannot make a link, mention a channel or close the code block it is shown in.

## Risks

- A task's input is posted to the channel, cut short at 1,500 characters. A workflow whose human step is given something sensitive should not notify on `task.waiting` to a wide channel. The README says so.
- Slack's rate limit answers 429 with `Retry-After`. Weir uses its usual growing wait, which starts shorter than Slack may ask for. Eight attempts span about twenty minutes, so a busy workspace may give up on a message.
- Tested against a stand-in for Slack's API, not the real one.
