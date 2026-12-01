## MODIFIED Requirements

### Requirement: A connection is a named address in one workspace
A workspace SHALL make or replace a connection with `PUT /v1/connections/{name}`, giving its `base_url` and its `kind`, which is `http` (the default), `mcp` or `slack`. The connection SHALL belong to that workspace alone, and `GET /v1/connections` SHALL list only the workspace's own. Weir SHALL refuse a connection with no `base_url`, except a `slack` one, or with any other kind. Making an `mcp` connection SHALL ask the server for its tools at once, and reply 502 if it cannot be asked.

#### Scenario: One workspace connects an MCP server
- **WHEN** the workspace `acme` makes an `mcp` connection called `kb` to a server that offers `search`
- **THEN** the reply lists the tool `kb.search`
- **AND** the workspace `rival` cannot see the tool or publish a workflow that uses it

#### Scenario: A workflow names a connection that does not exist
- **WHEN** a definition with a hook to the connection `app` is published before `app` is made
- **THEN** publishing is refused

## ADDED Requirements

### Requirement: A Slack connection signs in with a bot token
A connection of kind `slack` SHALL sign in with `auth` of kind `bearer` and a reference to a bot token, and Weir SHALL refuse one with any other auth or no reference. Its `base_url` SHALL be `https://slack.com/api` when none is given. The reply SHALL say whether the token can be found and where it is read from, and never the token.

#### Scenario: A Slack connection is made
- **WHEN** a workspace makes a `slack` connection with `auth: {kind: bearer, secret: env:SLACK_BOT_TOKEN}` and the server has that secret
- **THEN** the reply holds `kind: slack` and `secret_found: true`
- **AND** `GET /v1/connections` lists it as `slack`, without the token

#### Scenario: A Slack connection with another kind of auth
- **WHEN** a `slack` connection is made with `auth` of kind `header`
- **THEN** it is refused with 400
