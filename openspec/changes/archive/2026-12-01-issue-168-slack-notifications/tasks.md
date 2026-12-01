## 1. The contract

- [x] 1.1 `notify:` in a definition, with its rules checked when it is published
- [x] 1.2 A connection of kind `slack`, with a bot token, over the API and the command line

## 2. Queueing and posting

- [x] 2.1 A migration for the new kinds of connection and outbox row
- [x] 2.2 Queue a notification per target in the event's transaction, with the task when a person is asked
- [x] 2.3 Share the outbox's retry loop between hooks and notifications
- [x] 2.4 Post with `chat.postMessage`, reading Slack's `ok`, and write the message
- [x] 2.5 List notifications in a run's record

## 3. The console

- [x] 3.1 A workflow's notify targets, and a Slack connection shown as Slack

## 4. Tests

- [x] 4.1 The rules for a target, in the definition and at publish
- [x] 4.2 Two workflows posting to two channels through a stand-in Slack
- [x] 4.3 A refused post retried, a post given up on, the run unchanged, and the token nowhere
- [x] 4.4 The message's wording, links and escaping

## 5. Finish

- [x] 5.1 README, the Weir spec, the database design, an example, and `docs/build/02-epics.md`
- [x] 5.2 Archive the change, `proof.md`, then `make spec` and `make check`
