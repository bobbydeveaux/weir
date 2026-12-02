# drafts Specification

## Purpose

A draft is a workflow saved for a person to review before it is published: the YAML, the prompts it adds, and what was asked for in plain words. It is how a chat assistant, or a person whose role does not let them publish, suggests a workflow. A draft is never run, and what was saved never changes.

## Requirements

### Requirement: A draft is a workflow saved for a person to review
A draft SHALL hold a definition's YAML, the prompts it adds, what was asked for in plain words, who saved it and when. `POST /v1/drafts` SHALL save one and answer 201 with its `id`, its `review_url`, and `may_publish`: whether the caller's role may publish it. Saving needs the role `proposer` or above. A draft belongs to the workspace it was saved in, and MUST NOT be run: no run can be started on a draft.

#### Scenario: A draft is saved
- **WHEN** a proposer posts a valid definition and the words "label each message and file the spam" to `/v1/drafts`
- **THEN** the reply is 201 with an `id`, the state `open` and a `review_url`
- **AND** `GET /v1/definitions` does not list the workflow

#### Scenario: A reader tries to save a draft
- **WHEN** a key with the role `reader` posts to `/v1/drafts`
- **THEN** the reply is 403

#### Scenario: Another workspace's draft
- **WHEN** a workspace asks for a draft another workspace saved, by its id
- **THEN** the reply is 404
- **AND** `GET /v1/drafts` in that workspace does not list it

### Requirement: A draft that would not publish is not saved
Saving a draft SHALL check it as publishing would. A draft with a problem MUST be refused with 400 and every problem, and nothing is stored. A draft's `description` MUST be given and MUST be at most 2000 characters.

#### Scenario: A draft names a handler nobody registered
- **WHEN** a draft whose step names the handler `nobody.home` is posted
- **THEN** the reply is 400 and names the step and the handler
- **AND** `GET /v1/drafts` does not list it

#### Scenario: A draft with no description
- **WHEN** a valid definition is posted to `/v1/drafts` with no `description`
- **THEN** the reply is 400 and asks for one

### Requirement: A draft names its new prompts at the versions they will get
A draft MAY hold prompts, each with a key, a `user` text and the optional fields of a template. Its YAML SHALL name each one as `key@N`, where N is that key's next version when the draft is saved. Checking and saving SHALL resolve such a reference against the draft's own prompts. A prompt in a draft that no step names MUST be refused.

#### Scenario: A workflow with a new prompt
- **WHEN** a draft holds a prompt with the key `reply`, which was never published, and a step with `prompt: reply@1`
- **THEN** the draft is saved
- **AND** `GET /v1/templates` still does not list `reply`

#### Scenario: A version that is not the next one
- **WHEN** `reply` is at version 3 and a draft holds a prompt `reply` that its step names as `reply@7`
- **THEN** the draft is refused, and the error says the next version is 4

### Requirement: A saved draft never changes
A draft's YAML, prompts and description MUST NOT change once saved. A draft MAY name one open draft of the same workflow as the one it `replaces`; saving it SHALL move that draft to the state `superseded`. Replacing a draft closes it, so a `proposer` MUST be refused with 403 when the draft it names was saved by someone else. A draft's state SHALL be one of `open`, `published`, `discarded` or `superseded`.

#### Scenario: A second attempt
- **WHEN** a draft is saved that names an open draft as the one it replaces
- **THEN** the new draft is `open` and the earlier one is `superseded`
- **AND** the earlier draft still holds the YAML it was saved with

#### Scenario: Replacing a draft of another workflow
- **WHEN** a draft of `support/triage` names a draft of `billing/refund` as the one it replaces
- **THEN** the reply is 400, and neither draft changes

#### Scenario: A proposer replaces someone else's draft
- **WHEN** a proposer saves a draft that names, as the one it replaces, an open draft another proposer saved
- **THEN** the reply is 403, and the other proposer's draft is still `open`

### Requirement: A person publishes a draft
`POST /v1/drafts/{id}/publish` SHALL publish an open draft's prompts and then its workflow, in one transaction, and move the draft to `published`. It needs a role that may publish a definition. The reply SHALL be that of publishing a definition. The new version SHALL record the draft it came from and who published it. A draft that is not open is answered 409.

#### Scenario: A draft is published
- **WHEN** a writer publishes an open draft of a new workflow with one new prompt
- **THEN** the reply is 201 with version 1
- **AND** the prompt is at version 1, and a run of the workflow can be started

#### Scenario: The person who drafted it publishes it
- **WHEN** a writer saves a draft and then publishes it
- **THEN** it is published, and the version records the same name as drafter and publisher

#### Scenario: Publishing twice
- **WHEN** a draft that was published is published again
- **THEN** the reply is 409, and no second version is made

#### Scenario: The workflow's publish fails
- **WHEN** a draft with a new prompt is published after a handler it names has stopped being registered
- **THEN** the reply is 400, the draft is still `open`, and its prompt was not published

### Requirement: A stale draft is not published
A draft SHALL record the live version of its workflow when it was saved, or that there was none. Publishing MUST be refused with 409 when the live version is no longer that one, or when a prompt the draft adds would no longer get the version its YAML names. The error SHALL say which, and the draft stays `open`. The check and the publish MUST be one step: a publish of the same workflow, or of a prompt the draft adds, that is under way at the same moment SHALL finish first and be seen.

#### Scenario: Someone published in between
- **WHEN** a draft is saved against version 2, version 3 is then published by hand, and the draft is published
- **THEN** the reply is 409 and says the live version is now 3

#### Scenario: A prompt's version was taken
- **WHEN** a draft names a new prompt as `reply@4`, and `reply` version 4 is published by hand before the draft is
- **THEN** the reply is 409 and names `reply`

#### Scenario: Two drafts published at once
- **WHEN** two drafts of one workflow, written against the same version, are published at the same moment
- **THEN** one is published and the other is answered 409
- **AND** the live version is the one that was published

#### Scenario: A prompt published at the same moment
- **WHEN** a draft that adds `reply@1` is published while someone else's publish of `reply` version 1 is under way
- **THEN** the draft is answered 409, and its workflow does not go live naming the other prompt

### Requirement: Drafts are listed, read and discarded
`GET /v1/drafts` SHALL list the workspace's drafts, newest first, and `?state=` SHALL choose a state; a state that is not one of the four is answered 400. `GET /v1/drafts/{id}` SHALL return one draft with its YAML, its prompts, its description, who saved it, its state and the live version it was written against. `POST /v1/drafts/{id}/discard` SHALL move an open draft to `discarded` and record who discarded it. A `proposer` MAY discard only a draft it saved.

#### Scenario: Open drafts
- **WHEN** a workspace has one open and one discarded draft, and `GET /v1/drafts?state=open` is requested
- **THEN** the reply lists the open one alone

#### Scenario: A draft is discarded
- **WHEN** a writer discards an open draft
- **THEN** its state is `discarded`
- **AND** publishing it is answered 409

### Requirement: A draft says what its workflow names
`GET /v1/drafts/{id}` SHALL list, as `uses`, the handlers, connections, prompts and agent tools the workflow names, and the hosts its agents' shells may reach. The handlers SHALL include one that fills an agent's working directory. They MUST be read from the parsed definition and not from its text, so that a name is listed however the YAML spells it.

#### Scenario: A connection written in flow style
- **WHEN** a draft's hook is written `{ "connection": tracker, path: /done, on: [run.succeeded] }` and the draft is read
- **THEN** `uses.connections` lists `tracker`

#### Scenario: An agent with a working directory and a shell
- **WHEN** a draft's `ai` step has `workspace: { handler: github.checkout }` and `shell: { hosts: [proxy.golang.org] }`
- **THEN** `uses.handlers` lists `github.checkout` and `uses.shell_hosts` lists `proxy.golang.org`
