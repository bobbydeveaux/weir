# Proof: notifications

Which test proves each requirement. `make spec` checks that every requirement is listed here and that every test named exists.

| Requirement | Proven by |
| --- | --- |
| A workflow names the channels it posts to | `spec/definition_test.go:TestNotifyTargetsAreChecked`, `api/notify_test.go:TestEachWorkflowPostsToItsOwnSlackChannel` (every refusal in the scenarios is asserted, at publish for an unknown connection, an `http` connection, an unknown event, no channel, a malformed channel and an empty `on`; a second workspace naming the first's connection is refused too) |
| A notification is queued with the event it reports | `api/notify_test.go:TestEachWorkflowPostsToItsOwnSlackChannel` (the three notifications and their order are asserted; that a step waiting for a callback queues none, and that nothing is queued when the event is rolled back, are not) |
| Each workflow posts only to its own channels | `api/notify_test.go:TestEachWorkflowPostsToItsOwnSlackChannel` |
| The worker posts a notification with chat.postMessage | `api/notify_test.go:TestEachWorkflowPostsToItsOwnSlackChannel` (against a stand-in for Slack's API, not the real service) |
| The message says what happened and where to look | `api/notify_test.go:TestEachWorkflowPostsToItsOwnSlackChannel`, `worker/slack_test.go:TestASlackMessageSaysWhatHappenedAndCannotBeTurnedIntoMarkup` |
| A failed post is retried and never changes the run | `api/notify_test.go:TestASlackPostThatFailsIsRetriedAndNeverHoldsUpTheRun` (an `ok: false`, a 500, the retry, giving up on the eighth attempt and the run's status are asserted; that the wait doubles is not) |
| The bot token is never stored or shown | `api/notify_test.go:TestASlackPostThatFailsIsRetriedAndNeverHoldsUpTheRun` (the outbox, the connections, the events and the list of connections are searched; replies to other endpoints are not) |
| Notifications are listed in a run's record | `api/notify_test.go:TestEachWorkflowPostsToItsOwnSlackChannel`, `api/notify_test.go:TestASlackPostThatFailsIsRetriedAndNeverHoldsUpTheRun` (type, step, connection, channel, attempts, error and the times posted and given up on are asserted; the time queued is not; a second workspace gets 404 for the record) |
