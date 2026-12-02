# Weir's documents

| Document | What it is |
|---|---|
| [build/02-epics.md](build/02-epics.md) | **The to-do list.** Where the project stands, what is done, what is left, and the decisions made. Start here |
| [../openspec/specs/](../openspec/specs) | **What Weir does today,** one capability to a folder: requirements, scenarios, and the test that proves each |
| [spec/weir-spec.md](spec/weir-spec.md) | What Weir is meant to be: the contract, the five kinds of step, the design |
| [build/01-database-design.md](build/01-database-design.md) | The tables, and why each is the way it is |
| [build/03-agent-runners.md](build/03-agent-runners.md) | How models are reached: command lines, decision models, Bedrock, Vertex AI, gateways, credentials |
| [build/04-agent-demo-on-weir.md](build/04-agent-demo-on-weir.md) | The first application integrated against Weir, and the pattern it follows |
| [build/05-go-quality-tooling.md](build/05-go-quality-tooling.md) | A plan, not built: lint, a vulnerability check, a complexity gate and SQL lint for the Go, with today's backlog |
| [research/](research/) | The research behind the design: other workflow engines, and a benchmark |

`spec/weir-spec.md` describes the destination. `openspec/specs/` says exactly what exists, and the to-do list says what is left. Where the design and the other two differ, the design is the one that is not true yet.

How an application integrates with Weir over HTTP is on the website: <https://weir.stackramp.io/docs/>.
