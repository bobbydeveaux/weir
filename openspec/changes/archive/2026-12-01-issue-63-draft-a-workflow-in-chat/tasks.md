## 1. Checking and drafts, over the API (first pull request)

- [x] 1.1 Publishing split into "check" and "store", so a check runs every rule and stores nothing
- [x] 1.2 `POST /v1/definitions/check`: problems, warnings and unenforced parts, for any role
- [x] 1.3 A migration for drafts: YAML, prompts, description, who, state, the live version it was written against, the draft it replaces
- [x] 1.4 Save a draft: checked as publishing would, with its own prompts resolved at their next versions
- [x] 1.5 List, read and discard drafts, scoped by workspace
- [x] 1.5a The role `proposer`: saves drafts, discards its own, publishes nothing
- [x] 1.6 Publish a draft: prompts then workflow in one transaction, refused when stale, and the version records its draft
- [x] 1.7 Tests for each requirement of `drafts` and the new one in `definitions`, with a second workspace given a 404 or an empty list on every endpoint

## 2. The MCP endpoint (second pull request)

- [x] 2.1 `/mcp`: `initialize`, `tools/list` and `tools/call` over streamable HTTP, behind the API's key check and prefix, with `WEIR_MCP` as `on`, `drafts` or `off`
- [x] 2.2 The contract written out from the tables publishing checks against, with an example that the tests check
- [x] 2.3 `weir_catalogue`, `weir_get_workflow` and `weir_get_template`, with no secret's name in what they return
- [x] 2.4 `weir_check_draft`, `weir_save_draft`, `weir_list_drafts`, `weir_get_draft` and `weir_discard_draft`, on the engine's own functions
- [x] 2.4a `weir_publish_draft`: an id and nothing else, the publisher's role, and the version marked as published through `/mcp`
- [x] 2.5 Tests for each requirement of `mcp-server`: the ten tools and no other, each role, drafts-only, the two workspaces
- [x] 2.6 Prove it with a real client: connect a chat assistant, ask for a workflow in plain words, save a draft as a proposer, and publish it from chat as a writer

## 3. The console (third pull request)

- [x] 3.1 The list of open drafts
- [x] 3.2 A draft's page: what was asked, the YAML, the prompts, the warnings, what it uses, and the difference from the live version
- [x] 3.3 Publish and discard from the page, and what is shown for a stale draft
- [x] 3.4 `review_url` opens the page, through sign-in when needed

## 4. Finish

- [x] 4.1 README: connecting a chat assistant, the tools, the roles, and `WEIR_MCP`
- [x] 4.2 `docs/build/02-epics.md`, with what is left undone beside the item: OAuth, runs and tasks over MCP, trying a draft
- [x] 4.3 `proof.md` for `drafts`, `mcp-server`, `definitions`, `access` and `console`
- [x] 4.4 Archive the change, then `make check` and `make spec`
