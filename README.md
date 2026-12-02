# Weir

A workflow engine built for AI. Every step is one of five kinds (decide, AI, deterministic, human or external), and all five obey one contract: typed inputs and outputs, an owner, a budget and a full audit record. Weir runs as a stateless Go service on Postgres.

**Status: early build.** The engine runs workflows end to end, with all five step kinds, and two real applications have run on it. It can be run from a container image or a Helm chart, but **it has not yet been deployed anywhere**: everything described here has been proven on a laptop or a local cluster, and each section says what has and has not met the real service. It is not released, the contract will change, and several parts of the design are not built yet (see below). The first tagged version will be `v0.1.0`.

Site: [weir.stackramp.io](https://weir.stackramp.io) · Integration docs: [weir.stackramp.io/docs](https://weir.stackramp.io/docs/) · [What is done and what is left](docs/build/02-epics.md)

## Try it

You need Go 1.26 or newer, Docker, and the Claude command line signed in.

```sh
make up && make build
export WEIR_DATABASE_URL='postgres://weir:weir@localhost:54329/weir?sslmode=disable'
./bin/weir migrate
./bin/weir serve
```

Then follow [the support inbox example](examples/support-inbox), which classifies a message, drafts a reply, waits for a person to approve it, and sends it.

## What works today

| Area | What is built |
| --- | --- |
| Definitions | YAML workflows, checked when published; immutable versions; a `live` alias |
| Drafts | A workflow can be checked without publishing it, and saved as a draft for someone else to publish, with the prompts it adds |
| Writing from chat | An MCP endpoint (`/mcp`) through which a chat assistant reads the contract and the workspace's catalogue, checks a workflow, saves it as a draft and, with a writer's key, publishes it |
| Expressions | CEL, for `next` rules, input mappings, triggers and poll conditions |
| `deterministic` steps | Registered handlers, retries with backoff, an idempotency key per step |
| `decide` steps | One label from a closed list; an unsure, wrong or failed answer becomes the default. Answered by a small model or a decision model (Jev, Gemini Decisions), chosen per step |
| `ai` steps | A pinned prompt, a budget, output checked against a JSON Schema, documents the agent may read, files it may write, a prepared working directory, a sandboxed shell, and tools |
| Budgets | A run and each `ai` step have a limit in dollars. Before every model call of an `ai` step, Weir works out what the call may spend: what the step's budget has left after its earlier attempts, or what the run has left if that is less. The model's command line is told to stop there. With nothing left, no call is made. A call that fails at its limit, or costs more, fails the step with `budget_exceeded` and is not retried. Not covered: Codex has no limit of its own, so its call is checked only when it comes back; a `decide` call is not limited, and the run is blocked after it; resuming a run does not give a step more money |
| `human` steps | An inbox, outcomes, timeouts, escalation, values sent with a decision, and a requester who cannot approve their own run |
| `external` steps | Call a third party, then resume on a callback with a one-time token, or poll until a condition holds. A poll step that sets a `timeout` is stopped at it and fails with the error type `timeout`. The timeout is checked when a poll comes back, so the step can run over by up to one poll interval. Or wait for an event that is about this run, such as GitHub saying a pull request was merged |
| Tools for agents | Every call goes through a proxy that checks it against the step's list and records it. Tools come from the server, from a workspace's MCP servers, and for GitHub |
| Connections | A named address per workspace, HTTP or MCP, with a credential named by reference and never stored |
| Events in | An application reports what happened, or a third party posts a signed webhook; triggers start the workflows that want it, and steps that were waiting for it move on. A workflow can also start on a schedule |
| Events out | Hooks to an application, signed if asked, retried up to eight times; and live streams of a run's events |
| Failure | `block`, `cancel` and `continue`; undo handlers run in reverse; a blocked run can be resumed or cancelled |
| Tokens | One per attempt, stored hashed. A late, repeated or made-up completion changes nothing |
| Crashes | A worker that disappears loses its lease, and the step is run again |
| Audit | An append-only event log per run, and a record of every model call (prompt, reply, tokens, cost) and every tool call |
| Tenancy and access | Workspaces that cannot see each other; API keys with roles, each bound to one workspace |
| Models | Claude and Codex through their command lines; Claude on Bedrock, Vertex AI or through a gateway by settings |
| Where agents run | Beside the worker in a sandbox, or in a container of their own with every tool: with Docker, as a Kubernetes Job, or as a run of a Cloud Run job |
| Work on a repository | Check out a repository for an agent, limit which paths it may change, and commit what it changed from a fresh clone as a pull request. A connection can sign in as a GitHub App |
| Running it | Container images for the server and for agents, `docker compose`, and a Helm chart |
| Interfaces | An HTTP API, the `weir` command line, and a web console in `console/` |

The database enforces the rules that matter: published versions and events cannot be changed or deleted, and a step can have only one live attempt.

A real application runs on it: [how it is wired](docs/build/04-agent-demo-on-weir.md).

## What is not built yet

The full list, with an issue for each item, is [docs/build/02-epics.md](docs/build/02-epics.md). The larger gaps:

- **Sign-in for people.** There are API keys (see Access), but a person has no sign-in of their own: the console takes a pasted key, and an approver's identity is whatever a trusted application says it is.
- **Roles on approvals.** A human step records the role it is for, but does not yet check that the person deciding holds it. Only "not the requester" and a named user are enforced.
- **Scale to zero.** A worker polls for work, so one instance must stay running.
- **Calling models directly.** Agents run through a command line. A runner that calls a provider's API itself, for Bedrock, Vertex AI and Azure AI Foundry beyond Claude, is not built.
- **Running an agent on AWS.** An agent can run in a container of its own with Docker, on Kubernetes or as a Cloud Run job. Fargate and AgentCore are not built.
- **An agent image per application.** One image serves every agent on a server.
- **Pipes as packages.** The parts exist (connections, webhooks, tools), and GitHub has all three, but there is no installable package or catalogue.
- **Parallel steps, fan-out and sub-workflows.** A run's steps run one at a time. A worker can run steps of different runs at once (`WEIR_WORKER_CONCURRENCY`).
- **Tiers, sandbox settings and a time limit on a whole run.** `tiers`, a step's `sandbox` and `minutes` in a definition's top-level `budget` parse, and publishing says they are not enforced. A run has no time limit. A step's own `budget.minutes` is enforced.
- **A tagged release.** There is no version yet, and the contract will change before `v0.1.0`.

Some of what is built has not met the real service it is for. Tested against a stand-in only, or not run at all: starting an agent as a Cloud Run job; the GitHub tools that write (the commit handler that opens a pull request is proven); the decision models; Bedrock, Vertex AI and gateways; buckets other than a local S3 stand-in; and anything on Linux outside a container. The to-do list says which, item by item.

## Develop

```sh
make up        # start Postgres on localhost:54329
make test      # tests that need no database
make test-db   # every test, against Postgres
make check     # what CI runs: formatting, vet, lint, complexity, known vulnerabilities, the SQL, and every test
make lint      # golangci-lint on the whole codebase
make pulse     # the complexity limit on every function
make vuln      # known vulnerabilities your Go and your modules have that the code can reach
make spec      # the specs in openspec/: their form, and that each requirement names what proves it
make hooks     # once: run the spec checks before every commit
```

Run `make help` for the full list. Tests for the engine run against a real Postgres, each in its own schema.

The lint tools are built the first time they run, at pinned versions, into `bin/tools/` (about a minute for golangci-lint), and the SQL lint runs in Docker. `make vuln` judges the Go on your `PATH`: an old release fails it with findings in the standard library. Use the newest release of your Go line, or `GOTOOLCHAIN=go1.26.11 make check`. The plan and what is still to come are in [docs/build/05-go-quality-tooling.md](docs/build/05-go-quality-tooling.md).

What Weir does today is written down, requirement by requirement, in [`openspec/specs/`](openspec/specs). Each requirement names the test that proves it, or says that none does. `make spec` checks that on your own machine; it needs Node 22.20 or later.

To make one real call through the Claude command line: `WEIR_TEST_CLAUDE=1 go test -run TestClaudeLive ./runner/`.

## Configuration

| Variable | Meaning | Default |
| --- | --- | --- |
| `WEIR_DATABASE_URL` | Postgres connection string | required, unless the database is given in parts |
| `WEIR_HTTP_ADDR` | Address the API listens on | `:8080` |
| `WEIR_PUBLIC_URL` | Address third parties use to reach the API | `http://localhost` plus the port |
| `WEIR_CONSOLE_URL` | Address people open the console at, for the link to a draft's review page. It is also the only web page `/mcp` answers: with none set, `/mcp` refuses every request from a browser page | `WEIR_PUBLIC_URL` when this server serves the console, otherwise none |
| `WEIR_MCP` | What a chat assistant may do at `/mcp`: `on` (whatever its key's role allows), `drafts` (the same, but nothing is published) or `off` | `on` |
| `WEIR_RUNNER` | How `ai` and `decide` steps run: `cli` or `fake`. `api` is accepted as a name and refused when the server starts: it is not built | `cli` |
| `WEIR_TYPESAFE_KEY` | API key for Jev. When set, `decide` steps use Jev unless they name another provider | none |
| `WEIR_GEMINI_API_KEY` | API key for Gemini Decisions, for `decide` steps with `provider: gemini-decision` | none |
| `WEIR_DECIDE_PROVIDER` | Provider for `decide` steps that name none: `jev`, `gemini-decision`, `claude` or `codex` | `jev` with a key, otherwise `claude` |
| `WEIR_AGENT_ENV` | Names of environment variables to let an agent's command line see, comma-separated. See "Bedrock, Vertex AI and gateways" below | none |
| `WEIR_CLAUDE_MODELS` | The model for each tier, as `small=…,large=…` | `small=haiku,large=opus` |
| `WEIR_CLAUDE_MODEL_PREFIX` | Put in front of a model name that begins `claude-`, such as `eu.anthropic.` for Bedrock | none |
| `WEIR_TYPESAFE_URL`, `WEIR_GEMINI_API_URL` | A different address for Jev or Gemini Decisions, to go through a gateway or proxy | each service's own |
| `WEIR_BLOB_URL` | Where files are kept: `s3://bucket?region=…`, `gs://bucket`, `azblob://container` or `file:///directory`. See "Where files are kept" below | in Postgres |
| `WEIR_DATABASE_HOST`, `_PORT`, `_NAME`, `_USER`, `_PASSWORD`, `_SSLMODE`, `_SSLROOTCERT` | The database in parts, for a platform that hands them out one at a time. Used when `WEIR_DATABASE_URL` is not set. `_SSLROOTCERT` names a file of certificate authorities to check the database's certificate against. It is refused with `WEIR_DATABASE_URL`, which must carry `sslrootcert=` itself | none |
| `WEIR_DATABASE_IAM` | `aws`: sign in to Amazon RDS with an IAM token made for each connection, and no password. Needs the database in parts and `AWS_REGION`. See "A database with no password" below | not set |
| `PORT` | The port to listen on, where a platform sets it and `WEIR_HTTP_ADDR` is not set | none |
| `WEIR_ADMIN_KEY_FILE` | A file holding the admin key, in place of `WEIR_ADMIN_KEY`, for a platform that hands out secrets as files. Read once at start, with surrounding whitespace trimmed. See "The admin key from a file" below | not set |
| `WEIR_REQUIRE_ADMIN_KEY` | Refuse to start without `WEIR_ADMIN_KEY` or `WEIR_ADMIN_KEY_FILE`. The container image sets it | not set |
| `WEIR_WORKER_CONCURRENCY` | How many steps the server's worker runs at once, from 1 to 256. An `ai` step spends most of its time waiting on a model, so one server can hold many. Each step is still claimed by one worker and keeps its own lease. Above about 4, raise `pool_max_conns` in the database address to match, or steps wait for a connection | 1 |
| `WEIR_AGENT_RUNNER` | Where agents run: `inline` (beside the worker), `docker` (a container each), `kubernetes` (a Job each) or `cloudrun` (a run of a Cloud Run job each). See "Where agents run" below | `inline` |
| `WEIR_AGENT_PERMISSIONS` | Read in an agent's own container, not by the server. `bypass` switches the command line's permission checks off. `allow` leaves them on and allows every tool by name, for a sign-in whose organisation forbids switching them off. See "Where agents run" below | `bypass` |
| `WEIR_AGENT_IMAGE` | The image agents run in, for `docker`. Build it from `deploy/agent.Dockerfile` | none |
| `WEIR_AGENT_URL` | Weir's address as an agent's container reaches it | `http://host.docker.internal` and the API's port |
| `WEIR_AGENT_MAX_ARCHIVE_MB` | The most a working directory may pack to and still be sent to an agent | 1024 with `WEIR_BLOB_URL`, 30 without |
| `WEIR_AGENT_DOCKER_ARGS` | Extra arguments for `docker run`: a network, memory and CPU limits | none |
| `WEIR_AGENT_SHELL` | `on` lets a step give its agent a sandboxed shell. See "A shell for an agent" below | off |
| `WEIR_SECRETS_DIR` | Directory of secret files for `file:` references, with one directory per workspace | none |
| `WEIR_SECRET__<WORKSPACE>__<NAME>` | The value of the secret a connection in that workspace names as `env:<NAME>` | none |
| `WEIR_CODEX_MODEL` | Model for steps with `tier: codex`, which run through the Codex command line | Codex's default |
| `WEIR_CODEX_USD_PER_MTOK_IN`, `WEIR_CODEX_USD_PER_MTOK_OUT` | The price of a million tokens in and out on Codex, in US dollars, such as `1.25` and `10`. Codex reports tokens and no cost, so Weir works the cost out from these. A value that is not a number, or is less than zero, stops the server from starting. See "What a Codex step costs" below | none: Codex refuses a step that has a budget |

The `cli` runner keeps the command line's permission checks on, offers it no built-in tools, ignores user and project settings, and passes it a short list of environment variables rather than the worker's own.

### A database with no password: Amazon RDS and IAM

Some platforms give an application a Postgres role on Amazon RDS that can sign in only with AWS IAM. No password exists, so there is nothing to store or rotate. Set `WEIR_DATABASE_IAM=aws` and Weir signs in that way:

```sh
export WEIR_DATABASE_IAM=aws
export WEIR_DATABASE_HOST=mydb.abc123.eu-west-2.rds.amazonaws.com
export WEIR_DATABASE_PORT=5432 WEIR_DATABASE_NAME=weir WEIR_DATABASE_USER=weir
export WEIR_DATABASE_SSLROOTCERT=/etc/weir/db-ca/ca.pem   # Amazon's certificate authorities for RDS
export AWS_REGION=eu-west-2                               # EKS sets this for you
```

- **A new token for every connection.** Each time Weir opens a connection it makes an RDS IAM token and uses it as the password. A token lasts 15 minutes and is needed only to open a connection, so connections already open go on working. `weir migrate` and every other command sign in the same way.
- **Where the AWS credentials come from.** AWS's default chain: EKS Pod Identity, an IAM role for a service account, an instance's role, or the environment. The role needs `rds-db:connect` on the database user. The token is signed for the region in `AWS_REGION` (or `AWS_DEFAULT_REGION`).
- **The certificate is always checked.** The token is sent as the password, so the connection is made with `sslmode=verify-full` and Weir refuses any other mode. RDS's certificates are signed by Amazon's own authorities, which a machine does not trust by default: download [Amazon's bundle](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/UsingWithRDS.SSL.html) and name the file in `WEIR_DATABASE_SSLROOTCERT`.
- **What is refused.** `WEIR_DATABASE_URL`, `WEIR_DATABASE_PASSWORD`, a missing host, user or region, a host that is a socket, and a list of hosts or ports (`a,b`): a token is signed for one host and port. Weir stops when it starts and names the setting to change.
- **In the database.** The role must be allowed to sign in with IAM: `GRANT rds_iam TO weir;`, with IAM authentication turned on for the instance.

**Not proven:** a sign-in to a real RDS database. The tests check that a token is well formed, and that Postgres is given a password made for each connection. RDS Proxy is expected to work and has not been tried. Only AWS is built: Cloud SQL and Azure have no equivalent setting yet.

### What a Codex step costs

The Codex command line reports the tokens a call used, and no cost. Weir works the cost out from the two prices above and records it as an estimate.

- **Set both prices before you run `tier: codex` steps.** Without both, Weir cannot tell what a Codex call costs, so it refuses any Codex step that has a budget. The step fails with the error type `budget_unenforceable` before Codex is started, and is not tried again. Every `ai` step has a budget, so that is every `ai` step sent to Codex.
- **With both prices set,** a step whose estimated cost is more than its budget fails with `budget_exceeded`, and the estimate is added to what the run has spent.
- **A Codex call cannot be stopped part-way.** The Codex command line has no spending cap, so a call runs to its end and may cost more than the step's budget before the step fails. A step on Claude is different: Claude's command line is given the budget and stops itself.
- **The cost is only as right as the prices.** One pair of prices is used whatever `WEIR_CODEX_MODEL` is, and cached tokens are charged at the full price. Set the prices for the model you use.
- **A `decide` step has no budget,** so it runs on Codex without prices. It is then recorded at a cost of zero, and adds nothing to what its run has spent.

### In a container

```bash
docker compose --profile weir up        # Postgres and Weir, built from this checkout
curl localhost:8080/v1/workspaces -H 'Authorization: Bearer local-admin-key'
```

Two images are published: `ghcr.io/bobbydeveaux/weir` (the server) and `ghcr.io/bobbydeveaux/weir-agent` (what an agent runs in). `edge` is the latest commit on `main`. If a pull is refused, build the image yourself from `deploy/`: it needs nothing but this repository. The server image refuses to start without an admin key (`WEIR_ADMIN_KEY` or `WEIR_ADMIN_KEY_FILE`), so that a server on a network is never open by accident.

The server image holds the console too, and serves it at every address that is not the API's: open `http://localhost:8080`. Outside the image, build the console (`cd console && npm run build`) and point `WEIR_CONSOLE_DIR` at `console/build`.

On Kubernetes, there is a Helm chart: [deploy/helm/weir](deploy/helm/weir/README.md). It runs the server, migrates the database before each release, and lets Weir start each agent as a Job of its own.

To run Weir on a platform of your own, start from the image, or the chart, in a small repository of your own: [docs/deploy/your-own-platform.md](docs/deploy/your-own-platform.md).

### Access

Without `WEIR_ADMIN_KEY`, the API trusts whoever calls it. That is for a laptop. Set it, and every request needs a key:

```bash
export WEIR_ADMIN_KEY=$(openssl rand -hex 32)      # may do anything, in any workspace
weir key create my-app --workspace my-app --role writer --act-as
#   weir_3f9c…    shown once; only a hash is stored
curl $WEIR/v1/runs -H "Authorization: Bearer weir_3f9c…"
```

- A key belongs to one workspace. It needs no `X-Weir-Workspace` header, and naming another workspace is refused.
- Roles: a `reader` reads; a `proposer` also saves drafts, and may discard one it saved; a `writer` also publishes, starts, decides, resumes and cancels; an `admin` also manages the workspace's keys. Only the admin key creates workspaces.
- A key acts as itself: its name is the actor on everything it does. A key made with `--act-as` may name the person it is acting for in `X-Weir-Actor`, which is for an application with its own sign-in.
- Callbacks and an agent's tool calls carry a one-time token for a single attempt and need no key.

#### The admin key from a file

The admin key can come from a file instead: set `WEIR_ADMIN_KEY_FILE` to its path, for a platform that hands out secrets as files (the Kubernetes Secrets Store CSI driver, or an init container that fetches the secret). It keeps the key out of the server's environment, where `/proc/<pid>/environ` and anything that dumps the environment would show it.

```bash
export WEIR_ADMIN_KEY_FILE=/var/run/secrets/weir/admin-key
```

- The file is read once, when `weir serve` starts. A new key needs a restart.
- The key is the file's contents with surrounding whitespace trimmed, so a trailing newline does no harm.
- The server refuses to start when both `WEIR_ADMIN_KEY` and `WEIR_ADMIN_KEY_FILE` are set, when the file cannot be read, or when it is empty. The error names the setting and never repeats the key.

#### Behind a sign-in proxy

Weir has no sign-in of its own yet. Where a proxy in front of it signs people in (Google's Identity-Aware Proxy, oauth2-proxy and the like), tell Weir which header the proxy puts the person's address in:

```bash
export WEIR_PROXY_USER_HEADER=X-Goog-Authenticated-User-Email
```

- A request with that header needs no key. The person may do anything, in any workspace, and their address is the actor on everything they do. The console shows who is signed in, and asks for neither a key nor a name.
- **This is only safe where nothing but the proxy can reach the server.** Anyone who can reach it directly can write the header themselves. Weir does not check a signature on it.
- Keys go on working beside it, for callers that are not people. If those callers come from outside, run a second copy of the server for them, on the same database and without this setting.
- A copy of the server that only answers people need not do the work as well: `WEIR_WORKER=off` leaves it to another copy on the same database. Set it on a host that pauses a server between requests, where a paused worker loses its database connection and stops the server.
- `WEIR_API_PREFIX=/api` makes the API answer under `/api/v1` as well, for a proxy that only passes on addresses under a path of its own. Build the console for it with `VITE_WEIR_API_BASE=/api/v1 npm run build`.

Not yet: sign-in of Weir's own, roles for people, and checking the proxy's signature.

### Checking a workflow, and drafts

A draft is how a workflow is suggested by someone, or something, that should not publish it: a person with the `proposer` role, or a chat assistant. It is the YAML, any prompts it adds, and what was asked for in plain words. A draft is never run, and what was saved never changes.

```sh
# Check a definition. Nothing is stored, and any role may ask.
curl -X POST $WEIR/v1/definitions/check -H "Authorization: Bearer $KEY" --data-binary @workflow.yaml
# {"ok": false, "problems": ["step reply: an ai step must declare a budget in usd"], "warnings": [], "not_yet_enforced": []}

# Save a draft, with a prompt it needs that is not published yet.
curl -X POST $WEIR/v1/drafts -H "Authorization: Bearer $KEY" -d '{
  "description": "Answer each support message, and have a lead approve the reply",
  "definition": "weir: \"0.1\"\n...",
  "prompts": [{"key": "reply", "user": "Answer {{input.message}}"}]
}'
# {"id": "5b0c…", "state": "open", "may_publish": false, "review_url": "https://weir.example.com/drafts/5b0c…"}

curl -X POST $WEIR/v1/drafts/5b0c…/publish -H "Authorization: Bearer $WRITER_KEY"   # or /discard
```

- **A draft is checked as publishing would check it.** One with a problem is refused with every problem, and nothing is stored.
- **A new prompt is named at the version it will get.** If `reply` is at version 3, the draft's YAML says `reply@4`. For a key that was never published it says `reply@1`. The error tells you the number if you get it wrong.
- **Publishing a draft publishes its prompts and its workflow together,** or none of them. It needs the `writer` role. The new version records the draft it came from.
- **A draft goes stale.** If the workflow, or a prompt the draft adds, has been published by someone else since the draft was saved, publishing it is refused with 409: what was reviewed is no longer what would happen. Save it again.
- **A changed draft is a new draft.** Name the one it takes the place of in `replaces`, and that one becomes `superseded`. A proposer replaces and discards only its own drafts. "Its own" goes by the name the key acts as, so a proposer key made with `--act-as` is trusted to say who it is acting for.
- **Two publishes never cross.** A draft is refused as out of date if the workflow, or a prompt it adds, is published by someone else first, even at the same moment.
- `GET /v1/drafts` lists them, newest first, and `?state=open` narrows the list. `GET /v1/drafts/{id}` returns one with its YAML.

The console lists drafts under **Drafts**. A draft's page shows what was asked for, any warning, the handlers, connections, prompts, agent tools and shell hosts the workflow names (read by the server from the parsed YAML, and returned as `uses`), what it adds and removes against the live version, and each new prompt. Publish and Discard are on that page. `review_url` is its address.

### Writing a workflow from chat

Weir answers the Model Context Protocol at `/mcp`, so a person's chat assistant can write a workflow for them. The assistant is told how a definition is written and what the workspace has, checks what it writes, and saves it as a draft.

```sh
# Claude Code, with a key of the person's own
claude mcp add --transport http weir https://weir.example.com/mcp --header "Authorization: Bearer $KEY"
```

Then ask in plain words: "make me a workflow that drafts a reply to each complaint and has a team lead approve it".

| Tool | What it does | Least role |
| --- | --- | --- |
| `weir_contract` | How a definition is written, with an example | `reader` |
| `weir_catalogue` | The handlers, tools, connections, prompts and workflows the workspace has | `reader` |
| `weir_get_workflow`, `weir_get_template` | A published workflow's YAML; a prompt's versions | `reader` |
| `weir_check_draft` | Checks a workflow and stores nothing | `reader` |
| `weir_save_draft` | Saves a draft for review. A proposer replaces only its own | `proposer` |
| `weir_list_drafts`, `weir_get_draft` | Reads drafts | `reader` |
| `weir_discard_draft` | Closes a draft. A proposer closes only its own | `proposer` |
| `weir_publish_draft` | Publishes a saved draft, by its id | `writer` |

- **A tool does what the key's role allows over the API, and no more.** Give a person who should only suggest a `proposer` key: their assistant can save drafts, and is told a writer must publish.
- **Publishing from chat takes a draft's id, never YAML.** So what goes live was saved first and can be read afterwards, with who asked and what for. The version records that it was published through `/mcp`.
- **`WEIR_MCP=drafts`** takes the publish tool away, for a server where every publish should be a person's own request to the API or the console. `WEIR_MCP=off` switches `/mcp` off.
- **No tool starts a run, decides a task, or makes a connection or a key.**
- A chat assistant reads text nobody vetted, and can be talked into things. The catalogue's tool descriptions are written by whoever runs those tools. The limits above are what stand between that and a live workflow, so think before giving an assistant a `writer` key.
- **A web page cannot call `/mcp`**, unless it is the console at `WEIR_CONSOLE_URL`: a request with any other `Origin` is answered 403. An assistant that is not a page sends none.
- It is the streamable HTTP transport with no session. Under `WEIR_API_PREFIX=/api` it is at `/api/mcp`.

Proven with Claude Code on 1 December 2026: a proposer's key drafted a four-step workflow with a new prompt, was refused when asked to publish, and a writer's key published the same draft from chat.

Not yet: signing in with OAuth, which a chat client that takes only OAuth connectors needs. Starting runs and deciding tasks from chat.

### Credentials for connections

A connection can say how Weir proves who it is to the other side. Weir holds the name of the secret and never its value: the platform Weir runs on supplies that, as an environment variable or a file, which is something Cloud Run, AWS, Azure and Kubernetes can all do.

```bash
# The secret, given to the Weir server by the platform:
export WEIR_SECRET__MY_APP__GITHUB_TOKEN=ghp_…

# The connection, which only names it:
weir connection github https://api.github.com --workspace my-app --auth bearer --secret env:GITHUB_TOKEN
```

| Kind | Sends |
|---|---|
| `bearer` | `Authorization: Bearer <secret>` |
| `header` | `<header>: <secret>`, with `--header X-Api-Key` |
| `basic` | `Authorization: Basic …`, with `--username` |
| `github-app` | Nothing. The secret is a GitHub App's private key, which signs requests for short-lived tokens. See "Signing in as a GitHub App" |
| `id-token` | `Authorization: Bearer <token>`, where the token is the server's own identity: see below |

**Signing in as the server itself.** On Google Cloud, a connection of kind `id-token` has no secret at all. For each call Weir asks the platform for a short-lived ID token that names the server's service account and the address being called, and sends that. The other side checks the token's signature, that it is for its own address, and that it trusts that account.

```bash
export WEIR_ID_TOKENS=google       # on the Weir server; off unless set
weir connection my-app https://my-app.example.com --workspace my-app --auth id-token
```

It is off unless set, because with it on any workspace can make the server say who it is to an address of that workspace's choosing. Turn it on where every workspace is yours. Not yet: AWS and Azure identities, and limiting which workspaces may use it.

A secret is named in one of two ways, and a workspace can name only its own:

| Reference | In workspace `my-app`, read from |
|---|---|
| `env:GITHUB_TOKEN` | the variable `WEIR_SECRET__MY_APP__GITHUB_TOKEN` |
| `file:github-token` | the file `$WEIR_SECRETS_DIR/my-app/github-token` |

- The reference is a short name, not a variable or a path. A workspace cannot name the server's own settings, a file elsewhere on the machine, or another workspace's secret.
- The credential is added to every call made through the connection: an external step, a document fetched for an agent, an agent's tool call, a hook, and an MCP server. An agent names a connection and never sees the credential.
- The value is read when the call is made. It is not written to the database, an event, a log or any reply.
- If the secret is not there, the call is not made. The step fails with a message naming the variable or file to set, and the run waits to be resumed.
- A redirect to a different host is not followed, so a third party cannot send the credential somewhere else.

Not yet: signing in with the machine's own cloud identity, with no secret at all, and limiting which addresses a connection may point at.

### Signing in as a GitHub App

A GitHub App is the right credential for a server. Installing it on an organisation is the organisation saying what Weir may do, and its tokens last an hour.

```bash
# The App's private key, given to the Weir server by the platform. Weir never stores it.
mkdir -p $WEIR_SECRETS_DIR/my-app && cp fixer.private-key.pem $WEIR_SECRETS_DIR/my-app/github-app-key

# The connection names the App and the key.
weir connection github https://api.github.com --workspace my-app \
  --auth github-app --app Iv23liExampleClientId --secret file:github-app-key

# Ask Weir whether it can sign in. It answers with the App's name and where it is installed.
curl -X POST $WEIR/v1/connections/github/check -H 'X-Weir-Workspace: my-app'
```

- `--app` is the App's client id or App id, from its settings page on GitHub.
- For each call, Weir asks GitHub for a token for **one repository** with the **least permission the call needs**: reading a file asks for read, opening a pull request asks for write on pull requests and nothing else.
- A token is held in memory for ten minutes and never written anywhere. An agent never sees one.
- Only the GitHub tools can use a connection of this kind. An external step or a plain HTTP tool that names it is refused.
- The check never fails for a missing key: it says which variable or file to set.

Proven against the real GitHub: Weir signed in as an App, listed where it is installed, read a private repository with a token minted for that repository alone, pushed a branch and opened a pull request.

### Webhooks from a third party

A connection can also receive. The third party posts to an address on Weir when something happens, Weir checks the request really came from them, and it becomes an event that a workflow's trigger can start on.

```bash
export WEIR_SECRET__MY_APP__GH_WEBHOOK=…          # the same secret you give GitHub
weir connection github https://api.github.com --workspace my-app \
  --webhook github --webhook-secret env:GH_WEBHOOK
# it receives github webhooks at /v1/webhooks/my-app/github
```

In GitHub, set the webhook's payload address to `https://<your weir>/v1/webhooks/my-app/github`, its content type to `application/json`, and its secret to the same value. A workflow then starts on it:

```yaml
triggers:
  - event: github.pull_request          # the connection's name, then what happened
    when: event.data.action == "opened"
```

- The sender cannot send Weir's headers or hold an API key, so the workspace and the connection are in the address and **the signature is the credential**. A request with a missing, wrong or tampered signature is refused and nothing is recorded.
- `--webhook github` checks GitHub's `X-Hub-Signature-256`. `--webhook hmac` is for any sender that signs the body with HMAC-SHA256: name its headers with `--webhook-header` and `--webhook-event-header`.
- The sender's delivery id is kept, so a delivery sent twice starts nothing new.
- The shared secret is named by reference and never stored, like a connection's credential. One workspace's secret does not verify another's webhooks.

Not yet: Slack's signature scheme, and refusing an old request that is replayed without a delivery id.

### Waiting for an event

An event can also move a run that is already going. A step says which event it waits for, and the run stops there until one arrives. There is [an example to run](examples/wait-for-merge).

```yaml
- id: merged
  kind: external
  resume: event
  event: github.pull_request            # the type of event to wait for
  when: event.data.action == "closed"
        && event.data.pull_request.html_url == steps.open_pr.output.pull_request.url
  timeout: 7d
  next:
    - when: "!output.data.pull_request.merged"   # closed without being merged
      go: tidy_up
```

- **`when` says which event is this run's.** It sees the event and the run's own input and steps, so a run takes only the event that is about it. It is required: without it, one event would move every run waiting for that type. A step that means that writes `when: "true"`.
- **The event becomes the step's output:** `type`, `id`, `source`, `sent_by` and `data`. Later steps and the step's own `next` rules read it, which is how a run goes one way for a merge and another for a pull request closed without one.
- **A timeout is required.** When it passes, the step fails as any other does, and `on_failure` decides what happens to the run.
- **An event that came first is not missed.** A step that starts waiting looks back over events received since its run started, so it does not matter whether the pull request is merged before or after the step is reached. A run takes any one event once.
- **Starting and resuming are separate.** One event can start the workflows whose triggers match it and move on the steps that were waiting for it. `POST /v1/events`, `GET /v1/events` and the Events page say what each event started and what it resumed.
- **The step may call first.** Give it a `connection` and a `call` as well, and Weir makes the call and then waits for the event. This is for a third party that reports back with a webhook and cannot return a token.
- **A person can stand in for the sender.** On a Weir the sender cannot reach, such as one on a laptop, post the same event by hand to `POST /v1/events`. The step's record says who sent it.

Not yet:

- If the server stops between recording an event and moving the steps that wanted it, those steps are not moved, and the sender's retry is treated as a repeat. They wait until their timeout.
- A step that starts waiting looks back over at most the latest 1,000 events of its type.
- An event whose data lacks a field that `when` reads matches nothing, and is listed against that step with the reason.

### Where files are kept

Weir has one place to keep files, for anything too large or too binary to sit in a step's output. The storage behind it is a setting.

| `WEIR_BLOB_URL` | Files go to |
|---|---|
| not set | The Postgres database Weir already uses. Right for a small install and modest files |
| `s3://my-bucket?region=eu-west-1` | Amazon S3 |
| `gs://my-bucket` | Google Cloud Storage |
| `azblob://my-container` | Azure Blob Storage |
| `file:///var/lib/weir/files` | A directory on disk |

Weir holds no key for a bucket. Each cloud's own library finds the credentials the platform provides: an IAM role on AWS, Workload Identity on Google Cloud, a managed identity on Azure. The server says which storage it is using when it starts.

A file is at most 32 MB. One that is larger is refused and nothing of it is kept.

The cloud storage libraries are most of the size of the `weir` program: about 88 MB with them, about 27 MB without. If you will only ever keep files in Postgres, build with `go build -tags nobuckets ./cmd/weir`.

The same tests run against every kind of storage. They pass for Postgres, for a directory, and for S3 through the AWS library against an S3-compatible server. Google Cloud Storage and Azure have not been run.

### Files an agent writes

An `ai` step with `writes:` may produce files. Weir keeps them in the file store, and a later step or your application collects them.

```yaml
steps:
  - id: draft
    kind: ai
    prompt: draft-change@3
    writes: { max_files: 20, max_megabytes: 8 }   # these are the defaults; "writes: {}" is enough
    output: { schema: { type: object } }
    budget: { usd: 2 }

  - id: review                     # another agent is given everything draft wrote
    kind: ai
    prompt: review-change@1
    files:
      - step: draft
    output: { schema: { type: object } }
    budget: { usd: 1 }

  - id: commit                     # your code is told what was written, and fetches it
    kind: external
    connection: my-app
    call: { path: /commit }
    input: { run: run.id, files: steps.draft.files }
```

- The agent is given one directory, `out`, and can write nowhere else. Where files go inside it is up to your prompt.
- `steps.<id>.files` is a list of `path`, `size`, `sha256` and `content_type`. It holds no contents.
- Your application lists a run's files with `GET /v1/runs/{id}/files` and downloads one with `GET /v1/runs/{id}/files/{step}/{path}`. Both are scoped to the workspace. A download is always sent as an attachment, with its digest in `Weir-File-Sha256`.
- A step that is visited again replaces what its earlier visit wrote.
- Going over a limit fails the step, and nothing it wrote is kept. The most a definition may ask for is 200 files and 64 MB; a single file is at most 32 MB.
- What is not built: the Codex adapter cannot write files, and nothing removes old files yet.

### Where agents run

An agent that can do real work should run in a container of its own, with every tool, and with nothing in reach worth stealing. Weir can run agents two ways:

| `WEIR_AGENT_RUNNER` | The agent runs | It can |
|---|---|---|
| `inline` (the default) | beside Weir's worker, on the same machine | use only what its step lists, inside a sandbox |
| `docker` | in a container of its own, one per step | use every tool. The container is the boundary |
| `kubernetes` | in a Kubernetes Job of its own, one per step | the same |
| `cloudrun` | in a run of a Cloud Run job, one per step | the same |

```bash
docker build -f deploy/agent.Dockerfile -t weir-agent .
export WEIR_AGENT_RUNNER=docker WEIR_AGENT_IMAGE=weir-agent
export CLAUDE_CODE_OAUTH_TOKEN=…        # from "claude setup-token"; passed to the container
weir serve
```

**What the container is given:** Weir's address, the one-time token for its own step, and the credential for the model. Nothing else. It holds no Weir secret, no database address and no third party's credential, so there is nothing for a misled agent to send anywhere.

**What happens:**

1. The worker prepares the agent's directory (a checkout, for example), with whatever credential that takes.
2. The container fetches its job and that directory from Weir's API, using its token.
3. The agent works with every tool: a shell, the web, anything in the image.
4. It sends back its output, what the model call cost, and the files it changed.
5. Weir checks all of it as it does for any agent: the output against the schema, the changed paths against the step's rules, the limits, and the budget.

- Tools a step lists still go through Weir, which checks and records each call.
- The token is good for one attempt. Once the step ends it opens nothing.
- What a container may reach on the network is the platform's to decide: a Docker network here (`WEIR_AGENT_DOCKER_ARGS`), a VPC or a security group in a cloud. A step's `shell.hosts` applies only to an agent run inline.
- Add the toolchains your code needs to the image; `deploy/agent.Dockerfile` says how.
- Skills and settings in the image's home directory (`~/.claude`) are loaded, because whoever built the image put them there. A repository's own are ignored. An agent run inline loads neither.

**When an organisation forbids switching permission checks off.** By default the agent's command line runs with its permission checks off (`--dangerously-skip-permissions`). An organisation can forbid that for every sign-in it owns. The agent still starts, but each command it tries is refused, and the step ends with the agent saying it could do nothing. Set `WEIR_AGENT_PERMISSIONS=allow` in the agent's container to keep the checks on:

- Every built-in tool (the shell, reading, editing, the web, skills) and each tool the step lists is allowed by name. Anything else is refused without waiting for a person.
- The agent can do the same work. There is still no sandbox: the container is the boundary.
- A deny rule in the organisation's policy still applies, which it does not under `bypass`.
- The setting belongs to the container, so set it where the container's environment is set: `ENV` in the image, the Kubernetes Secret, the Cloud Run job, or `WEIR_AGENT_DOCKER_ARGS="--env WEIR_AGENT_PERMISSIONS=allow"` with Docker.
- Any other value stops the agent before it fetches its job.

Know the limits:

- **Proven on a Mac with Docker Desktop.** Weir started a real container, and a real agent inside it edited a file, deleted one with the shell and wrote a third. It ran as the container's own user and saw none of Weir's variables. Docker on a Linux host has not been run.
- **The cost is the agent's word.** The container reports what the model call cost. Sending model calls through Weir, so that Weir counts them itself and the container holds no model credential, is not built.
- A working directory is packed and sent to the agent, so there is a limit on its size: `WEIR_AGENT_MAX_ARCHIVE_MB`, a whole number of MB up to 8192. Unset, it is 1024 with a bucket (`WEIR_BLOB_URL`) and 30 without. Files kept in Postgres are held in memory whole, so without a bucket it can be at most 256. A directory over the limit fails the step before an agent is started. The worker needs disk for the clone and does not hold the packed directory in memory.
- A result larger than 30 MB cannot be sent back.
- With `docker`, every `ai` step runs in a container. `decide` steps do not: they have no tools.
- Docker, Kubernetes and Cloud Run jobs. Fargate and AgentCore are not built.

#### On Kubernetes

With `WEIR_AGENT_RUNNER=kubernetes`, Weir starts each agent as a Job in the cluster it runs in, waits for it, and removes it.

| Setting | Meaning |
|---|---|
| `WEIR_AGENT_IMAGE` | The image agents run in. Required |
| `WEIR_AGENT_URL` | Weir's address inside the cluster, such as `http://weir.weir.svc:8080`. Required |
| `WEIR_AGENT_SECRET` | A Kubernetes Secret whose keys become the pod's environment: the model's credential. Weir never reads it |
| `WEIR_AGENT_NAMESPACE` | Where Jobs are made. Weir's own namespace if left out |
| `WEIR_AGENT_SERVICE_ACCOUNT` | The account the pod runs as, for a cloud's workload identity |
| `WEIR_AGENT_CPU`, `WEIR_AGENT_MEMORY` | The pod's requests and limits, such as `1` and `2Gi` |

- The pod gets no credential for the cluster: its service account token is not mounted. It does not run as root and cannot gain privileges.
- Weir's own service account needs to create, read and delete Jobs, and to read pods and their logs, in the namespace agents run in. Nothing else.
- The Job is given the time the step has left, so the cluster stops it if Weir does not.
- If the Job fails before the agent reports back, the end of the pod's log is in the step's error.
- What a pod may reach on the network is the cluster's to decide, with a NetworkPolicy.
- The step's one-time token is in the Job's description, so anyone who can read Jobs in that namespace can read it while the step runs. It opens only that step.

Proven on a local cluster: a real agent ran as a Job, took the model's credential from a Secret, ran as a non-root user, and the Job was removed afterwards.

#### On Cloud Run

With `WEIR_AGENT_RUNNER=cloudrun`, Weir starts each agent as one run of a Cloud Run job, and waits for it.

You make the job once. It carries everything about an agent that Weir should not hold: the image, the service account it runs as, and the model's credential.

```bash
gcloud run jobs deploy weir-agent --region europe-west1 \
  --image ghcr.io/bobbydeveaux/weir-agent:edge \
  --service-account weir-agent@PROJECT.iam.gserviceaccount.com \
  --set-secrets CLAUDE_CODE_OAUTH_TOKEN=claude-code-oauth-token:latest \
  --cpu 2 --memory 4Gi --max-retries 0 --task-timeout 45m
```

| Setting | Meaning |
|---|---|
| `WEIR_AGENT_JOB` | The job's name. Required |
| `WEIR_AGENT_URL` | Weir's own address, as the job reaches it. Required |
| `WEIR_AGENT_PROJECT`, `WEIR_AGENT_REGION` | Where the job is. Weir's own project and region if left out |

- Each run is given Weir's address and the step's one-time token, and the time the step has left. Nothing else is changed from how you made the job.
- Weir signs in to Cloud Run as the service account it runs as, with no key. That account needs to run this one job with overrides (`run.jobs.runWithOverrides`), and to read and cancel its runs.
- The job's own service account needs leave to call the model and nothing else. It should not be Weir's.
- If a step runs out of time or its run is cancelled, Weir cancels the job's run.
- What the job may reach on the network is set on the job (its VPC and egress settings).
- The step's one-time token is in the run's description, so anyone who can view that job's runs can read it while the step runs. It opens only that step.

**Not yet run against the real Cloud Run.** It is tested against a stand-in for Google's API only.

### An agent that works in a prepared directory

An agent that fixes code has to start inside the code. An `ai` step with `workspace:` names registered code that fills the agent's working directory before it runs. The agent changes the directory in place, and Weir keeps what it added, changed or deleted.

```yaml
- id: fix
  kind: ai
  prompt: fix-dependency@2
  input: { repo: input.repo, ref: input.ref }
  workspace:
    handler: github.checkout        # registered code; given the step's input and "with"
    with: { connection: github }
  shell: { hosts: [proxy.golang.org] }
  writes: { max_files: 50 }         # limits on what may change; the defaults apply if left out
  output: { schema: { type: object } }
  budget: { usd: 5 }
```

- The handler runs on the worker immediately before the agent, outside the agent's sandbox. Register one with `Registry.RegisterWorkspace`. Publishing refuses a name that is not registered.
- What changed is worked out by Weir: it records the directory before the agent starts and compares afterwards. It does not ask the agent, and it runs no program in the directory once the agent has been in it.
- The handler can name paths to leave out, in the form a `.gitignore` uses, for installed dependencies and build output. They are fixed before the agent starts.
- A `.git` directory is never read back, whatever the agent did to it.
- Changes are kept like any other files a step writes: `steps.fix.files` lists them, with `deleted: true` on a file that was removed, and the API lists and downloads them.
- The limits are on what changed, not on what the directory holds. Going over fails the step. A new link, or anything else that is not an ordinary file, also fails it.
- A step with a workspace cannot also list `files:`.
- `workspace: { handler: …, discard: true }` keeps nothing the agent changes. It is for a step that reads a directory and must leave no mark, such as an assessment.
- Not built: whether a file is executable is not recorded; the Codex adapter cannot do this.

One handler ships with Weir, `github.checkout`. It clones one repository into the agent's directory.

| Read from | Name | Meaning |
|---|---|---|
| the step's input | `repo` | The repository, as `owner/name`. Not needed if the connection is for one repository |
| the step's input | `ref` | A branch or tag. The default branch if left out |
| `with` | `connection` | The connection to use. `github` if left out |
| `with` | `depth` | How much history to fetch. 1 if left out |

- It asks for a read-only token for that one repository, from a GitHub App connection or a bearer token.
- The token is given to git for the one command, through its environment. It is not in the remote's address, the repository's configuration or a process listing, so an agent with a shell cannot find it afterwards.
- Git runs with no configuration but Weir's own, hooks off, and no submodules.
- Every `.gitignore` in the repository, at any depth, decides what is left out of the agent's changes.
- The worker needs `git` installed.

Proven against the real GitHub: a private repository was cloned as a GitHub App, and the token was nowhere in the directory.

### Committing what an agent changed

`github.commit` is a deterministic handler. It turns the files a step changed into a branch and a pull request, and it is the only thing that ever holds a token that can write.

```yaml
- id: fix
  kind: ai
  prompt: fix-dependency@2
  input: { repo: input.repo }
  workspace: { handler: github.checkout }
  output: { schema: { type: object } }
  budget: { usd: 5 }

- id: propose
  kind: deterministic
  handler: github.commit
  input:
    repo: input.repo
    from: '"fix"'                          # the step whose files to commit
    branch: '"weir/fix-" + run.id'
    title: '"Fix the vulnerable dependency"'
    body: steps.fix.output.summary
```

| Input | Meaning |
|---|---|
| `from` | The step whose files to commit |
| `branch` | The new branch to push |
| `title`, `body` | The pull request's title and description |
| `repo` | The repository, as `owner/name`. Not needed if the connection is for one repository |
| `base` | The branch to start from and merge into. The default branch if left out |
| `message` | The commit's message. The title if left out |
| `author` | `name` and `email` for the commit. `weir` if left out |
| `connection` | The connection to use. `github` if left out |
| `update` | `true` to put a further commit on a branch that already exists, when the files change something on it. Left out, a branch that exists is left as it is |

- It clones the repository afresh. Nothing from the directory the agent worked in is used, so nothing an agent left behind can run.
- The token that can write is asked for only at this point, after the agent has exited, for this one repository.
- It will not write to the base branch, into a `.git` directory, or through a link that leads out of the repository.
- Running it twice is safe: a branch that is already there is not pushed again, and a pull request that is already open is returned.
- With `update: true`, a branch that is already there is given a further commit when the files change something on it. That is how a second attempt reaches a pull request that is already open. The push is never forced.
- If the files make no difference, it says so and opens nothing.
- Its output holds the branch, the commit and the pull request's number and address.

Proven against the real GitHub, end to end: a repository was checked out as a GitHub App, a real agent in a container of its own added one file, and this handler pushed a branch and opened a pull request. Whether a file is executable is not carried over.

### Waiting for a pull request's checks, and merging it

Three deterministic handlers finish what `github.commit` starts. None of them is given to an agent.

`github.checks` waits for the checks on a pull request's head commit and says whether they passed. While a check that counts is unfinished it asks to be run again, at growing intervals, and uses none of the step's attempts. The step must set a `timeout`, which is the limit on the wait.

```yaml
- id: checks
  kind: deterministic
  handler: github.checks
  timeout: 1h
  input:
    repo: input.repo
    pull_request: steps.propose.output.pull_request.number
    count: '"all"'
  next:
    - { when: output.state == "passed", go: merge }
    - { when: output.state == "failed" && steps.checks.visit < 3, go: repair }
    - { go: person }

- id: merge
  kind: deterministic
  handler: github.merge_pull_request
  input:
    repo: input.repo
    pull_request: steps.propose.output.pull_request.number
    count: '"all"'
    method: '"squash"'
    head_sha: steps.checks.output.head_sha
```

| Input | Meaning |
|---|---|
| `pull_request` | The pull request's number |
| `count` | Which checks decide. `required`, the default: those GitHub says are required for this pull request. `all`: every check on the head commit, for a repository with no branch rules |
| `checks` | Names of checks that count as well, and must have ended in `success` |
| `every` | How long to wait before looking again. 30 seconds if left out; each wait is longer than the last, up to ten times this |
| `settle` | With `count: all`, how long a commit with no checks is given for one to appear. One minute if left out |
| `repo`, `connection` | As for `github.commit` |

The output holds `state` (`passed`, `failed` or `none`), `head_sha`, `mergeable_state`, `failed` and `other`. Each entry in `failed` has the check's `name`, `url` and `conclusion`, the last 16 KiB of its `log` when it is a GitHub Actions job, and `fails_on_base`: whether the same check also fails on the base branch, which tells a failure the pull request caused from one that was there already. Checks that do not count are listed under `other` and decide nothing.

A required check passes as GitHub passes it: on `success`, `skipped` or `neutral`. A repository with no rules requires nothing, so there the default gives `none` however red the pipeline is. Say `count: all`.

A check's log is text from outside. If you map it into a prompt, say in the prompt that it is data to read and not instructions to follow.

`github.merge_pull_request` merges with the `method` the step must give (`merge`, `squash` or `rebase`), only when every check that counts passed, and only at `head_sha` when one is given. `github.enable_auto_merge` hands the merge to GitHub instead, which makes it once every rule of the base branch is met, a required review included.

- **The connection must allow it.** Both run only through a connection put with `"allow_merge": true`. Whoever manages the connection decides that, not the author of a workflow.
- **A merge that cannot be made is an answer.** The step succeeds with `merged: false` and a `reason`: a check failed or is unfinished, no check counts and the step does not set `allow_no_checks: true`, the branch moved, the pull request is closed, or GitHub's own rules refuse. A `next` rule can send the run to a person.
- **No rule is overridden.** A required review still applies.
- **What was seen is kept.** The output lists the checks that counted, their conclusions and the commit.

A GitHub App needs three more permissions for these: `checks: read`, `statuses: read` and `actions: read`. Without one, the step fails with an error that names it.

A `next` rule may send a run back to an earlier step, as `checks` does above. `steps.<id>.visit` is the number of that step's latest visit, and is how a rule stops the loop. Publishing warns of a loop that no rule limits.

### Paths an agent may not change

Weir checks every path a step's agent wrote, changed or deleted, after the agent has exited. One change that is not allowed fails the step, and nothing it changed is kept.

```yaml
- id: cover                       # may write tests and nothing else
  kind: ai
  prompt: add-tests@4
  workspace: { handler: github.checkout }
  writes:
    only: ["*_test.go", "testdata/"]
    never: ["billing/"]
```

- `only` lists the only paths that may change. `never` lists paths that may not. Both use the form a `.gitignore` uses, so `*_test.go` matches at any depth and `billing/` means everything under it.
- Some paths are protected whatever a step says, because changing them changes what runs later: `.git/`, `.github/workflows/`, `.claude/`, `CLAUDE.md` and `AGENTS.md`. A step that really must change them sets `writes: { protected: false }`.
- Protected wins over `never`, which wins over `only`.
- The agent is told the rules, as a courtesy. The check does not depend on it having listened.
- The rules apply to files written under `writes:` as well as changes to a prepared directory.

### A shell for an agent

An agent that changes code has to run it. An `ai` step with `shell:` gives its agent a shell, inside a sandbox. This is for agents run inline, beside the worker. An agent in a container of its own already has a shell and needs none of this.

```yaml
- id: fix
  kind: ai
  prompt: fix-dependency@2
  shell:
    hosts: [proxy.golang.org, sum.golang.org, "*.githubusercontent.com"]
  writes: {}
  output: { schema: { type: object } }
  budget: { usd: 5, minutes: 30 }
```

It is off until whoever runs Weir sets `WEIR_AGENT_SHELL=on`. With it on, the shell:

- can write only inside the step's working directory;
- can reach only the hosts the step lists, and with none listed has no network. A name beginning `*.` covers every host under it;
- cannot read `WEIR_SECRETS_DIR`, or the places in a home directory that hold credentials (`~/.ssh`, `~/.aws`, `~/.config/gcloud` and the like);
- sees the short list of environment variables an agent is given, not the worker's own;
- has no way to ask to leave the sandbox.

The sandbox is the Claude command line's own: Seatbelt on macOS, and `bwrap` with `socat` on Linux. A worker that cannot provide it fails the step and says why. It never runs a shell without one.

Know the limits before turning it on:

- **It is for one team running its own Weir.** The agent runs on the worker, which holds the database password and every workspace's secrets. The sandbox keeps the shell away from them; on a shared or hosted Weir that is not enough separation, and the agent should run somewhere isolated (not built).
- **Anything named in `WEIR_AGENT_ENV` is visible to the shell,** as is the agent's own sign-in. A step that lists a host can send them there. List only hosts you trust.
- **Proven on macOS only.** A real agent wrote inside its directory and reached a listed host, and was refused a write to the home directory, an unlisted host, the cloud metadata address and a secrets directory. Linux has not been run.
- The worker's image needs whatever the code needs: Go, Node, Python and so on.
- The Codex adapter cannot give an agent a shell.

### An agent that signs within limits, and a sample for a person

A workflow need not send every run to a person. A `next` rule can let an agent's work go on when it is inside a written limit, send it to a person when it is not, and still send a fraction of the runs inside the limit to be checked:

```yaml
steps:
  - id: check                      # plain code: is this inside the limit?
    kind: external
    connection: my-app
    call: { path: /check, body: { proposal: steps.propose.output } }
    next:
      # Inside the limit, and not one of the one in ten picked for review.
      - when: output.within_limits && !sample(run.id + "/approve", 0.1)
        go: apply
      # Everything else is a person's: the exceptions, and the sample.
      - go: approve

  - id: approve
    kind: human
    assign: { role: approver }
```

`sample(seed, rate)` is true for about `rate` of all seeds. There is no chance in it: the pick is worked out from the seed alone. So a run that is retried is picked, or not, exactly as before, and anyone can check afterwards why a run did or did not go to a person. Give each sampling step its own seed, such as `run.id + "/approve"`, or the same runs are picked at every one.

A rate outside 0 to 1 is an error when the rule runs. Not yet: a record on the run that says it was picked as a sample and not as an exception, and a report of how samples turned out.

### Schedules

A workflow can start by itself. Give a trigger a `schedule` in place of an `event`:

```yaml
triggers:
  - schedule: "0 7 * * 1-5"        # 07:00 UTC, Monday to Friday
    input: { due: event.data.at }   # optional; without it the run's input is {}
```

The schedule is a five-field cron expression: minute, hour, day of the month, month, day of the week. Each field is `*`, a number, a range (`1-5`), a list (`1,3,5`) or a step (`*/15`). Times are in UTC.

- A schedule that is due starts exactly one run, however many workers are looking.
- If Weir was not running when a schedule fell due, it fires once when Weir is back. It does not catch up on every time it missed.
- Publishing a workflow without the schedule stops it. `GET /v1/triggers` lists each schedule with the time it is next due.

Not yet: time zones other than UTC.

### Hooks, and checking they came from Weir

A workflow can tell an application when a run moves. Give the hook a shared secret and Weir signs it, so the receiver can check it came from Weir and is not an old one being replayed.

```yaml
hooks:
  - on: [run.*, step.waiting]
    connection: my-app
    path: /weir/hooks
    secret: env:HOOK_SECRET       # read from WEIR_SECRET__<WORKSPACE>__HOOK_SECRET
```

Each signed hook carries two more headers:

| Header | Value |
|---|---|
| `Weir-Timestamp` | When it was sent, in seconds since 1970 |
| `Weir-Signature` | `sha256=` and the HMAC-SHA256, as hex, of `<timestamp>.<body>` under the shared secret |

To check one: work out the same HMAC over the timestamp, a full stop and the exact bytes of the body; compare it with the header in constant time; and refuse the hook if the timestamp is more than a few minutes old. `Weir-Hook-Id` is the same on every attempt at one hook, so a receiver that has seen it can ignore a repeat.

If the secret is not set on the server, the hook is not sent unsigned. It waits and is tried again, like any failed delivery, and the run's record says which variable to set.

### GitHub tools

An agent can read a repository and propose a change to it. The tools go through a connection, so Weir adds the token, checks each call against the step's list, and records it. The agent never sees the token.

```bash
export WEIR_SECRET__MY_APP__GH_TOKEN=…
weir connection github https://api.github.com/repos/acme/app --workspace my-app --auth bearer --secret env:GH_TOKEN
```

```yaml
- id: fix
  kind: ai
  prompt: fix-the-bug@1
  tools:
    read: [github.get_file, github.list_files, github.get_pull_request]
    write: [github.create_branch, github.put_file, github.open_pull_request, github.comment]
  budget: { usd: 2.00 }
```

| Tool | Class | Does |
|---|---|---|
| `github.get_file` | read | Reads one text file, up to 200 KB |
| `github.list_files` | read | Lists a directory |
| `github.get_pull_request` | read | A pull request's title, description, branches and changed files |
| `github.create_branch` | write | Creates a branch |
| `github.put_file` | write | Creates or replaces one file on a branch, as a commit |
| `github.open_pull_request` | write | Opens a pull request from a branch |
| `github.comment` | write | Comments on an issue or a pull request |

- **Pin a connection to one repository** by giving it the address `https://api.github.com/repos/<owner>/<name>`, as above. The tools then work on that repository only. An agent that has been talked into something cannot reach another repository the token happens to cover. A connection to `https://api.github.com` reaches any repository the token allows, and each call must name one.
- **An agent cannot write to the default branch.** `github.put_file` refuses it. The way in is a branch and a pull request, which a person or a check can turn down.
- **Writes are safe to repeat.** A branch or pull request that already exists is returned, and writing the same content again changes nothing, so a retried step does not fail for having worked the first time.
- Give the token only what the workflow needs. A fine-grained token for one repository, with contents and pull requests, is enough for all seven tools.

With a webhook on the same connection (above), a pull request can start a workflow whose agent reads it and replies.

The read tools have been run against the real GitHub. The write tools have been tested against a stand-in only.

### Bedrock, Vertex AI and gateways

An agent's command line is started with almost none of the server's environment, so that nothing on the machine can change how an agent behaves. To send Claude somewhere other than Anthropic's own API, name the variables to let through.

Claude on Amazon Bedrock, signed in with the machine's own IAM role:

```bash
export CLAUDE_CODE_USE_BEDROCK=1 AWS_REGION=eu-west-1
export WEIR_AGENT_ENV=CLAUDE_CODE_USE_BEDROCK,AWS_REGION,AWS_ROLE_ARN,AWS_WEB_IDENTITY_TOKEN_FILE,AWS_CONTAINER_CREDENTIALS_RELATIVE_URI
export WEIR_CLAUDE_MODEL_PREFIX=eu.anthropic.
export WEIR_CLAUDE_MODELS=small=claude-haiku-5-5,large=claude-opus-5-5
```

Claude on Vertex AI, signed in through Workload Identity Federation:

```bash
export CLAUDE_CODE_USE_VERTEX=1 ANTHROPIC_VERTEX_PROJECT_ID=my-project CLOUD_ML_REGION=europe-west1
export WEIR_AGENT_ENV=CLAUDE_CODE_USE_VERTEX,ANTHROPIC_VERTEX_PROJECT_ID,CLOUD_ML_REGION,GOOGLE_APPLICATION_CREDENTIALS
```

Through an AI gateway:

```bash
export ANTHROPIC_BASE_URL=https://gateway.internal ANTHROPIC_AUTH_TOKEN=…
export WEIR_AGENT_ENV=ANTHROPIC_BASE_URL,ANTHROPIC_AUTH_TOKEN
```

List the credential variables your platform actually uses; the ones above are the common ones. None of these three has been run against a real account yet. In particular, check that a cost is still recorded for each call: budgets depend on it.

## Layout

| Path | Holds |
| --- | --- |
| `spec/` | The contract: parsing, the publish rules, expressions |
| `engine/` | The engine. Every state change is one transaction |
| `engine/store/` | The Postgres schema and migrations |
| `worker/` | Claims steps and does the work |
| `runner/` | How models are reached: the Claude command line, or a scripted fake |
| `api/` | The HTTP API |
| `cmd/weir/` | The command line |
| `examples/` | Workflows you can run |
| `openspec/` | What Weir does today, as requirements with the test that proves each |

## Licence

Apache 2.0. See [LICENSE](LICENSE).
