# mcp-server Specification

## Purpose

Weir answers the Model Context Protocol at `/mcp`, so that a person's chat assistant can write a workflow for them: read how a definition is written and what the workspace has, check what it writes, save it as a draft and, when the caller's role allows, publish it. It is for a person's assistant, with that person's key. An agent in a step gets its tools from the tool proxy, never from here.

## Requirements

### Requirement: Weir answers the Model Context Protocol at /mcp
The server SHALL answer MCP's streamable HTTP transport at `/mcp`, and under the API's prefix when it has one. It SHALL answer `initialize`, `tools/list` and `tools/call`, and SHALL keep no session between requests. `WEIR_MCP` SHALL be `on`, `drafts` or `off`, and `on` unset. A server started with `off` MUST answer `/mcp` with 404, and with any other value MUST NOT start.

#### Scenario: A client connects
- **WHEN** a client sends `initialize` and then `tools/list` to `/mcp` with a workspace's key
- **THEN** it is told the server is Weir, and is given the tools

#### Scenario: Switched off
- **WHEN** a server is started with `WEIR_MCP=off` and a client sends `initialize` to `/mcp`
- **THEN** the reply is 404

### Requirement: /mcp takes the API's keys and stays in the key's workspace
A request to `/mcp` SHALL need what any API request needs: a key, or the sign-in proxy's header. Every tool SHALL read and write only the caller's workspace. A tool call SHALL be recorded as made by the caller, as an API request by the same key would be.

#### Scenario: No key
- **WHEN** `tools/list` is sent to `/mcp` with no key, on a server with an admin key
- **THEN** the reply is 401

#### Scenario: Two workspaces
- **WHEN** a key of `acme` saves a draft through `/mcp`, and a key of `globex` lists drafts through `/mcp`
- **THEN** `globex` is shown none

### Requirement: /mcp does not answer a web page that is not the console
A request to `/mcp` that carries an `Origin` header SHALL be answered 403 unless the origin is that of the console named in `WEIR_CONSOLE_URL`. A request with no `Origin`, which is what an assistant that is not a web page sends, SHALL be answered as usual. With no `WEIR_CONSOLE_URL`, every request that carries an `Origin` SHALL be refused.

#### Scenario: A page on another site
- **WHEN** a request to `/mcp` carries `Origin: https://elsewhere.example.com`
- **THEN** the reply is 403, and no tool runs

#### Scenario: An assistant
- **WHEN** a request to `/mcp` carries no `Origin`
- **THEN** it is answered

### Requirement: A tool says when its arguments cannot be read
Arguments that are not what a tool's schema asks for SHALL be answered as a tool error saying so, and the tool MUST NOT run with them left out.

#### Scenario: A number for an id
- **WHEN** `weir_get_draft` is called with `{"id": 7}`
- **THEN** the result is an error saying the arguments could not be read

### Requirement: The tools write workflows and do nothing else
`/mcp` SHALL offer exactly these tools: `weir_contract`, `weir_catalogue`, `weir_get_workflow`, `weir_get_template`, `weir_check_draft`, `weir_save_draft`, `weir_list_drafts`, `weir_get_draft`, `weir_publish_draft` and `weir_discard_draft`. No tool SHALL start a run, decide a task, or make or change a connection or a key.

#### Scenario: What a client is offered
- **WHEN** a client asks for `tools/list`
- **THEN** it is given those ten tools and no other

#### Scenario: A tool that does not exist
- **WHEN** a client calls a tool named `weir_start_run`
- **THEN** the call is answered with an error that says there is no such tool
- **AND** no run is started

### Requirement: A tool does what the caller's role allows over the API
Each tool SHALL need the role its API request needs: any role to read and check, `proposer` or above to save a draft or discard one's own, and a role that may publish to publish. A caller without the role SHALL be given an error that names the role, as a tool result the assistant can read. No tool SHALL let a caller do what its key could not do over the API.

#### Scenario: A reader saves a draft
- **WHEN** a reader's key calls `weir_save_draft`
- **THEN** the result is an error that names the role `proposer`
- **AND** no draft is stored

#### Scenario: A proposer publishes
- **WHEN** a proposer's key calls `weir_publish_draft` on its own draft
- **THEN** the result is an error that names the role `writer`
- **AND** the draft is still open

### Requirement: Publishing from chat publishes a saved draft, by its id
`weir_publish_draft` SHALL take a draft's id and nothing else, and SHALL publish it as `POST /v1/drafts/{id}/publish` does, with the same refusals. It MUST NOT take YAML: what is published is always a draft that was saved and can be read. The version SHALL record that it was published through `/mcp`. On a server started with `WEIR_MCP=drafts` the tool SHALL NOT be offered, and a call to it SHALL publish nothing.

#### Scenario: A writer publishes from chat
- **WHEN** a writer's key calls `weir_publish_draft` with the id of an open draft
- **THEN** the result holds the workflow's new version
- **AND** the version records the draft, the key's name, and that it was published through `/mcp`

#### Scenario: A server that takes drafts only
- **WHEN** a writer's key calls `weir_publish_draft` on a server started with `WEIR_MCP=drafts`
- **THEN** the result is an error, and the draft is still open
- **AND** `tools/list` on that server does not hold `weir_publish_draft`

#### Scenario: A stale draft
- **WHEN** `weir_publish_draft` is called on a draft whose workflow has been published since it was saved
- **THEN** the result says the live version has moved, and nothing is published

### Requirement: The contract is written out from what publishing checks
`weir_contract` SHALL return how a definition is written: the contract version, the kinds of step, the fields of each kind, how a `next` rule and an expression are written, how a prompt is pinned, and one whole example. The kinds, fields and providers it names MUST be read from the same tables that publishing checks against.

#### Scenario: Every kind is described
- **WHEN** `weir_contract` is called
- **THEN** the reply names `decide`, `ai`, `deterministic`, `human` and `external`, and the fields of each

#### Scenario: The example is valid
- **WHEN** the example in the reply is checked, with the prompts it names supplied
- **THEN** it has no problems

### Requirement: The catalogue says what the workspace has to build with
`weir_catalogue` SHALL return the workspace's handlers, tools, decide providers, connections, templates with their newest version, and workflows with their live version. For a connection it SHALL give the name, the kind and the address, and MUST NOT give the name or the value of its secret.

#### Scenario: A workspace with one connection
- **WHEN** `weir_catalogue` is called in a workspace with a connection `tracker` whose secret is `env:TRACKER_TOKEN`
- **THEN** the reply holds `tracker`, its kind and its address
- **AND** the reply does not hold `TRACKER_TOKEN`

#### Scenario: Another workspace's tools
- **WHEN** `weir_catalogue` is called in a workspace with no MCP connection, on a server where another workspace has one
- **THEN** the reply holds none of that connection's tools

### Requirement: A draft is checked and saved through the tools
`weir_check_draft` SHALL take a definition's YAML and any new prompts and return what `POST /v1/definitions/check` returns, storing nothing. `weir_save_draft` SHALL take the same, with a description and optionally the draft it replaces, and SHALL save a draft as `POST /v1/drafts` does. Its result SHALL hold the draft's id and its review address, and SHALL say whether the caller's role may publish it.

#### Scenario: A faulty draft is checked
- **WHEN** `weir_check_draft` is called with a definition whose `next` rule names a step that does not exist
- **THEN** the result lists the problem, and is not a protocol error

#### Scenario: A draft is saved from chat
- **WHEN** a proposer's key calls `weir_save_draft` with a valid definition and a description
- **THEN** the result holds an id and a review address, and says a writer must publish it
- **AND** `GET /v1/drafts/{id}` returns the draft, saved by that key's name

#### Scenario: A faulty draft is saved
- **WHEN** `weir_save_draft` is called with a definition that has a problem
- **THEN** the result lists the problem and no draft is stored
