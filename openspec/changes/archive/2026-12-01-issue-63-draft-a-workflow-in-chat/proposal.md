## Why

A workflow is written by hand, in YAML, by someone who knows the contract: the five kinds of step, the fields of each, the handlers and connections the workspace has, and how a prompt is pinned. A person who knows what they want done, and not the contract, cannot write one.

A chat assistant can write the YAML if it is told the contract and what the workspace holds, and if Weir checks what it writes. Nothing lets it do that today: there is no way to check a definition without publishing it, and no place to put one for a person to look at first.

Closes issue 63.

## What Changes

- Weir answers the Model Context Protocol at `/mcp`, with the API's own keys. A chat assistant connected to it is given tools to read the contract, read what the workspace holds, check a draft, save a draft and publish a draft.
- A definition can be checked without being published: `POST /v1/definitions/check` reports every problem, warning and unenforced part, and stores nothing.
- A **draft** is a workflow, and any new prompts it needs, saved for a person to review. It holds what was asked for in plain words and who asked. A draft is never run.
- A draft is published, or discarded, in the console, over the API or from chat. Publishing a draft publishes its prompts and its workflow together, and records the draft the version came from.
- What someone can do from chat is what their role lets them do over the API. A new role, `proposer`, may save drafts and nothing more: it suggests, and someone who may publish decides. A `writer` may ask the assistant to publish.
- Publishing from chat takes a saved draft's id, never YAML, so what goes live can always be read first. A server can be set to take drafts only (`WEIR_MCP=drafts`).
- No tool given over MCP starts a run or decides a task.
- The console lists drafts, and shows one beside the live version it would replace.

Out of scope, each for a later change:

- Signing in to `/mcp` with OAuth. A chat client that takes only OAuth connectors cannot connect until then.
- Starting runs, reading runs and deciding tasks over MCP.
- Trying a draft with a test run before it is published.
- Making or changing a connection from chat. A draft uses the connections the workspace already has.
- Views and buttons drawn inside the chat.

## Capabilities

### New Capabilities

- `drafts`: a workflow saved for review, and how it is published or discarded.
- `mcp-server`: the tools Weir gives a chat assistant, and who may call them.

### Modified Capabilities

- `definitions`: a definition can be checked without being published.
- `access`: a role, `proposer`, that may save drafts and not publish.
- `console`: drafts can be read, published and discarded.

## Impact

- **Code:** `api` (the check, the draft endpoints, `/mcp`), `engine` (drafts, and publishing one in a single transaction), `spec` (the contract written out from the tables publishing checks against), a migration for drafts, `console` (the drafts pages), `cmd/weir` (the setting).
- **Dependencies:** none. The server side of MCP used here is three JSON-RPC methods over HTTP, written by hand as the client side already is.
- **Rules that must not be weakened:**
  - *A workspace cannot see another's anything.* A draft belongs to one workspace, every read is scoped, and each new endpoint and tool has a test that a second workspace gets a 404 or an empty answer.
  - *Published versions are immutable.* A draft is not a version. Publishing a draft goes through the same publish as today and makes ordinary versions.
  - *Weir stores references to secrets, never secrets.* What the tools return about a connection is its name, kind and address, and never the name of its secret.
  - *An agent is locked down.* Not touched. `/mcp` is for a person's chat assistant, with that person's key. It is not offered to an agent in a step, and a step's tool list cannot name its tools.
- **Who is affected:** nobody until they connect a chat assistant. A `writer` key gains nothing it could not already do by posting YAML. A `reader` key can now check a definition, which stores nothing. Existing keys keep their roles.
