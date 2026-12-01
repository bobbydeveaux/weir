## Context

The request is "let someone define a workflow by chatting". The roadmap already has it, under *Learning and authoring*, with a condition: a person reviews and publishes.

Weir already has most of what a drafting assistant needs, as HTTP: `GET /v1/registry` (handlers, tools, decide providers), `GET /v1/connections`, `GET /v1/templates`, `GET /v1/definitions`. Publishing already reports every problem at once. What is missing is a way to check without storing, somewhere to keep a draft, and a door a chat assistant can come in by.

## Decisions

### 1. The model is the caller's, not Weir's

Weir runs no model to write a draft. The person's own chat assistant writes the YAML, and Weir tells it the contract and checks the result. So this costs Weir nothing per draft, needs no model credential on the server, and works with any assistant that speaks MCP.

The other way round, a `POST /v1/drafts` that takes plain words and has Weir call a model, was rejected: it puts an agent beside the API with the whole contract and a workspace's catalogue in front of it, and a person refining the draft would have to go through Weir for every turn.

### 2. Chat can do what the caller's role can do, and no more

The first draft of this design gave chat no way to publish. The maintainer's decision is that roles govern: someone whose role may publish may ask the assistant to publish, and someone without it may still suggest. So there is a role for suggesting, `proposer`, and a tool for publishing that needs the same role as publishing over the API.

The risk is unchanged and worth stating. A live workflow spends money and acts through the workspace's connections, and a chat assistant reads text nobody vetted: a tool's description from a third party's MCP server, a pasted email. A line of that text can ask it to publish. Three things limit that:

- `weir_publish_draft` takes an id, not YAML. The assistant cannot publish something that was never saved, and what was saved never changes (decision 3). There is always a draft to read afterwards, with who asked and what for.
- The version records that it was published through `/mcp`, so those can be found.
- `WEIR_MCP=drafts` removes the tool for a server whose operator wants every publish to be a person's click in the console.

The chat client's own "allow this tool?" prompt helps, and is not relied on: clients let people switch it off.

`proposer` is a new role and not a widening of `reader`, because a reader "only reads" today and keys were handed out on that understanding.

### 3. A draft is saved whole and never edited

Changing a draft in chat saves a new draft that names the one it replaces; the earlier one becomes `superseded`. So a reviewer sees exactly what was saved, a draft's id always means the same text, and there is no "who changed it after I read it".

A draft has one of four states: `open`, `published`, `discarded`, `superseded`. Only `open` can be published.

### 4. A draft carries its new prompts

An `ai` or `decide` step must name a pinned prompt, `key@version`. A new workflow usually needs a new prompt, and its version does not exist until it is published.

A draft therefore holds the prompts it adds, each with its key. In the draft's YAML they are named at the version they *will* get: the key's next version when the draft was saved (`reply@1` for a new key, `reply@4` if `reply` is at 3). Checking a draft resolves those references against the draft's own prompts.

Publishing a draft publishes the prompts and then the workflow in one transaction. If someone has published that key in the meantime, the version would no longer be the one the YAML names, so the publish is refused and the draft has to be saved again. The YAML is stored exactly as it was saved, as every published version is.

A placeholder such as `reply@draft`, rewritten at publish, was rejected: the stored YAML would not be what the person reviewed.

### 5. A draft goes stale

A draft of an existing workflow records the live version it was written against. If the live version has moved when the draft is published, the publish is refused with a 409: the reviewer compared it with something that is no longer live.

### 6. The contract is written out from the checker's own tables

The assistant has to be told what a definition may hold. That text is generated from the same lists of kinds, fields and providers that publishing checks against, with a short worked example. A hand-written copy would drift, and the assistant would then write YAML that the check refuses for reasons its instructions do not mention.

### 7. One endpoint, the API's keys, tools only

`/mcp` is the streamable HTTP transport, stateless: `initialize`, `tools/list`, `tools/call`. No resources, prompts or sampling. It sits behind the same key check as the rest of the API, in the same workspace, and under the same prefix when the API has one. A tool needs the role its API request needs.

OAuth is left out. It is a sizeable piece of its own (a consent page, tokens, discovery documents), and keys already work in the command-line and desktop clients and from another agent.

## Risks

- **A workflow is published from chat that nobody read.** A writer can already publish YAML nobody read, over the API. Decision 2 says what limits it here.
- **A plausible, wrong workflow gets published because the review was a glance.** The review page shows what was asked in plain words above the YAML, the difference from the live version, every warning, and each connection and handler the workflow would use. It cannot make someone read.
- **Tool descriptions are untrusted text.** The catalogue returns the descriptions of a workspace's MCP tools, written by whoever runs those servers. Decision 2 says what limits the harm.
- **Drafts pile up.** They are small. There is no clean-up in this change.

## Order of work

Three pull requests, each useful alone. The change is archived with the last.

1. The check, drafts, the `proposer` role, and publishing or discarding a draft over the API.
2. `/mcp` and its tools.
3. The console's drafts pages.
