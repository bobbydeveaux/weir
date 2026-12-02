## ADDED Requirements

### Requirement: Drafts can be reviewed, published and discarded
The console SHALL list the workspace's open drafts, with the workflow, what was asked for, who saved it and when. Opening one SHALL show what was asked for above its YAML, its new prompts, every warning, and the connections and handlers its steps use. For a workflow that is already live it SHALL show what the draft adds and removes against the live version. A person SHALL be able to publish or discard an open draft from that page.

#### Scenario: A draft of a new workflow
- **WHEN** a person opens a draft of a workflow that was never published
- **THEN** the page shows the description, the YAML and the draft's prompts
- **AND** it says there is no live version to compare with

#### Scenario: A draft of a live workflow
- **WHEN** a person opens a draft that adds one step to a live workflow
- **THEN** the page marks the added lines against the live version

#### Scenario: Publishing from the page
- **WHEN** a person presses Publish on an open draft
- **THEN** the workflow's new version is shown, and the draft is no longer listed as open

#### Scenario: A stale draft
- **WHEN** a person presses Publish on a draft whose workflow has been published since
- **THEN** the page says the live version has moved, and the draft stays open

### Requirement: A draft's address opens its review page
The `review_url` of a draft SHALL be the address of its page in the console, naming its workspace, built from `WEIR_CONSOLE_URL`. A server that serves the console itself and is not given that setting SHALL use `WEIR_PUBLIC_URL`. A server that knows neither SHALL leave `review_url` empty. A person who follows it signed out SHALL be asked to sign in and then shown the draft.

#### Scenario: A console at another address
- **WHEN** a server is started with `WEIR_CONSOLE_URL=https://weir.example.com` and a draft is saved
- **THEN** its `review_url` is `https://weir.example.com/drafts/`, the draft's id, and `?workspace=` with the workspace's name

#### Scenario: A link from chat
- **WHEN** a person follows a draft's `review_url` in a browser where they are signed in to its workspace
- **THEN** the draft's review page is shown
