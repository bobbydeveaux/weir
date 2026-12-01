# A release approval, posted to Slack

A run that asks a release manager to approve a release, and tells two Slack channels how it is going: the team's channel hears every step that matters to it, and an alerts channel hears only when something goes wrong.

It shows `notify:`. Each target names a Slack connection, a channel, and what to post about. Another workflow can post to channels of its own through the same connection.

## Run it

Make a Slack app with the bot scope `chat:write`, install it to your Slack workspace, and invite it to both channels. The main README's "Posting to Slack" says how.

```bash
export WEIR_SECRET__DEFAULT__SLACK_BOT_TOKEN=xoxb-…   # for the server
export WEIR_CONSOLE_URL=http://localhost:5173          # so that messages link to the console
./bin/weir connection slack https://slack.com/api --slack --secret env:SLACK_BOT_TOKEN
./bin/weir publish examples/release-approval/workflow.yaml
./bin/weir run examples/release-approval --input '{"service": "checkout", "version": "v1.4.0"}'
```

`#platform-deploys` hears that the run started, then that it waits for a release manager, with the question and a link to the task. Approve it as someone other than the person who started it:

```bash
./bin/weir tasks
./bin/weir approve <task-id> --outcome approved --as someone-else
```

and the channel hears that the run succeeded.

## What to notice

- Publishing is refused if there is no connection called `slack`, if it is not a Slack connection, or if `on` names something Weir does not post about.
- A message that Slack refuses, for example because the app is not in the channel, does not stop the run. The run's record (`GET /v1/runs/{id}/record`) shows each message's channel, its error and how many times it was tried.
