package spec

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// The contract, written out.
//
// Something that writes a definition for a person, such as a chat assistant,
// has to be told what a definition may hold. That text is built here from the
// same tables publishing checks against, so that it cannot say one thing while
// the check does another.

// KindFields lists the fields that belong to each kind of step. A step that
// sets a field of another kind is refused.
var KindFields = map[string][]string{
	KindDecide:        {"template", "labels", "describe", "confidence", "default", "provider", "tier"},
	KindAI:            {"prompt", "tier", "budget", "tools", "files", "writes", "shell", "workspace"},
	KindDeterministic: {"handler"},
	KindHuman:         {"assign", "escalate", "outcomes"},
	KindExternal:      {"connection", "call", "resume", "poll", "event", "when"},
}

// kindOrder is the order the kinds are described in.
var kindOrder = []string{KindDecide, KindAI, KindDeterministic, KindHuman, KindExternal}

// kindNotes says what each kind of step is for.
var kindNotes = map[string]string{
	KindDecide:        "A small model picks one label from a closed list. An unsure or failed answer becomes the default.",
	KindAI:            "An agent does a piece of work from a pinned prompt, within a budget, and its output is checked against a schema.",
	KindDeterministic: "Code runs: a handler registered on the server. Use this wherever no judgement is needed. It costs no tokens.",
	KindHuman:         "A person decides. The run waits for them.",
	KindExternal:      "Another system is called through a connection, or the run waits for it: for a callback, for a poll to come true, or for an event.",
}

// fieldNotes says what each field of a step is. Every field in the tables
// must have a note: a test fails when one is missing.
var fieldNotes = map[string]string{
	// Every step.
	"id":         "Required. Lower-case letters, digits and underscores. Unique in the workflow.",
	"kind":       "Required. One of the kinds below.",
	"input":      "What the step is given: a map of names to expressions, such as `message: input.message` or `label: steps.classify.label`.",
	"output":     "`output: { schema: {...} }`, a JSON Schema the step's output must match. Required on an ai step.",
	"next":       "Where to go next: a list of `{ when: <expression>, go: <step id> }`. The first rule that is true wins. With no rule that is true, the run goes on to the step written after this one.",
	"end":        "`end: true` finishes the run after this step.",
	"retry":      "`{ attempts: 3, backoff: 30s }`.",
	"timeout":    "How long the step may take, such as 30s, 5m, 48h or 2d.",
	"on_failure": "What a failure does to the run: `block` (the default, a person can resume it), `cancel` or `continue`.",
	"compensate": "A handler that undoes this step if the run is cancelled later. Only on a deterministic step.",
	"hooks":      "Accepted and not acted on. Leave it out.",
	"sandbox":    "Accepted and not acted on. Leave it out.",
	// decide
	"template":   "Required. A pinned prompt, written `key@version`.",
	"labels":     "Required. The closed list of answers.",
	"describe":   "What each label means, by label. It helps the model choose.",
	"confidence": "From 0 to 1. An answer the model is less sure of than this becomes the default.",
	"default":    "Required. The label used when the model is unsure, wrong or fails. It must be one of the labels.",
	"provider":   "What answers. Leave it out for the server's default.",
	"tier":       "How large a model to use, such as `small`. Leave it out for the server's default.",
	// ai
	"prompt":    "Required. A pinned prompt, written `key@version`.",
	"budget":    "Required. `{ usd: 0.50 }`, and optionally `minutes`. The step is stopped when it would go over.",
	"tools":     "`{ read: [...], write: [...] }`, naming tools from the catalogue. A tool that can change things must be under `write`. The agent gets no other tools.",
	"files":     "Documents fetched for the agent to read.",
	"writes":    "Lets the agent produce files, which Weir keeps for later steps.",
	"shell":     "Gives the agent a sandboxed shell.",
	"workspace": "Prepares the agent's working directory before it runs, such as a clone of a repository.",
	// deterministic
	"handler": "Required. The name of a handler from the catalogue.",
	// human
	"assign":   "Required. `{ role: team_lead }` or `{ user: someone }`. Add `not: run.requester` so that whoever started the run cannot approve it.",
	"escalate": "A list of `{ after: 4h, role: manager }`: who is asked when nobody has decided in time.",
	"outcomes": "The answers a person may give. Left out, they are `approved` and `rejected`.",
	// external
	"connection": "A connection from the catalogue. Not needed when the step only waits for an event.",
	"call":       "`{ method: POST, path: /orders, body: {...} }`, sent through the connection.",
	"resume":     "Required. How the step finishes: `callback`, when the other system calls back; `poll`, when a repeated call comes true; `event`, when an event arrives. Set a `timeout` with `callback` and with `event`.",
	"poll":       "With `resume: poll`: `{ every: 1m, until: <expression> }`.",
	"event":      "With `resume: event`: the type of event to wait for.",
	"when":       "With `resume: event`: required. An expression that says which event is this run's.",
}

// topNotes says what each top-level key of a definition is.
var topNotes = map[string]string{
	"weir":      "Required. Always \"" + ContractVersion + "\".",
	"namespace": "Required. Lower-case letters, digits and hyphens, starting with a letter. It groups workflows, such as `support`.",
	"name":      "Required. The same form. With the namespace it names the workflow.",
	"version":   "Leave it out. Weir numbers versions itself.",
	"input":     "`input: { schema: {...} }`, a JSON Schema for what a run is started with.",
	"budget":    "`{ usd: 5 }`: the most one run may spend on models.",
	"steps":     "Required. The steps, in the order they run unless a `next` rule says otherwise.",
	"triggers":  "What starts a run without being asked: an event, or a schedule.",
	"tiers":     "Accepted and not acted on. Leave it out.",
	"hooks":     "Tells an application when something happens to a run, through a connection.",
}

// example is a whole definition. A test checks that it publishes.
const example = `weir: "0.1"
namespace: support
name: inbox
budget: { usd: 1.00 }

steps:
  - id: classify
    kind: decide
    template: inbox-classify@1
    labels: [refund, bug, other]
    describe:
      refund: Wants money back for something already paid for
      bug: Reports something that does not work
      other: Anything else
    confidence: 0.7
    default: other
    next:
      - when: label == "other"
        go: file

  - id: draft
    kind: ai
    prompt: inbox-reply@1
    input:
      message: input.message
      kind: steps.classify.label
    output:
      schema:
        type: object
        required: [reply]
        properties:
          reply: { type: string }
    budget: { usd: 0.50 }

  - id: approve
    kind: human
    assign: { role: team_lead, not: run.requester }
    next:
      - when: outcome == "rejected"
        go: file

  - id: send
    kind: deterministic
    handler: core.echo
    input:
      reply: steps.draft.output.reply
    end: true

  - id: file
    kind: deterministic
    handler: core.noop
`

// Example returns a whole definition, the one the contract shows. It names
// two prompts, inbox-classify@1 and inbox-reply@1, and two handlers.
func Example() string { return example }

// yamlKeys lists the YAML keys of a struct's fields, in the order they are declared.
func yamlKeys(of any) []string {
	t := reflect.TypeOf(of)
	var keys []string
	for i := range t.NumField() {
		key, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
		if key != "" && key != "-" {
			keys = append(keys, key)
		}
	}
	return keys
}

// CommonFields lists the fields any step may set, whatever its kind.
func CommonFields() []string {
	specific := kindFields(&Step{})
	var out []string
	for _, key := range yamlKeys(Step{}) {
		if !specific[key] {
			out = append(out, key)
		}
	}
	return out
}

// Contract returns how a definition is written, as text for whoever is about
// to write one. The kinds, the fields of each and the providers are read from
// the tables publishing checks against.
func Contract() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	fields := func(keys []string, notes map[string]string) {
		for _, key := range keys {
			line("- `%s`: %s", key, notes[key])
		}
	}

	line("# How a Weir workflow is written")
	line("")
	line("A workflow is one YAML document, called a definition. Weir refuses a key it does not know, at any level, so do not invent one.")
	line("Publishing a definition makes a new numbered version that never changes, and runs start on the newest.")
	line("")
	line("## The definition")
	line("")
	fields(yamlKeys(Definition{}), topNotes)
	line("")
	line("## Every step")
	line("")
	fields(CommonFields(), fieldNotes)
	line("")
	line("## The kinds of step")
	line("")
	line("A step sets the fields of its own kind and no other kind's. Prefer `deterministic` wherever code can do the work: it is exact, and costs nothing.")
	for _, kind := range kindOrder {
		line("")
		line("### `%s`", kind)
		line("")
		line("%s", kindNotes[kind])
		line("")
		fields(KindFields[kind], fieldNotes)
		if kind == KindDecide {
			line("")
			line("`provider` is one of: %s.", strings.Join(DecideProviders, ", "))
		}
	}
	line("")
	line("## Prompts")
	line("")
	line("A `decide` step's `template` and an `ai` step's `prompt` name a prompt that is published separately, pinned to a version: `reply@3`. A reference with no version is refused.")
	line("A prompt has a `user` text, and may have a `system` text, a `model` and an `effort`. The step's `input` is what it is given.")
	line("In a draft, supply any prompt that does not exist yet alongside the definition, and name it at the version it will get: `key@1` for a new key, or one more than the key's newest version in the catalogue.")
	line("")
	line("## Expressions")
	line("")
	line("`input` mappings, `next` rules, `poll.until` and `when` are expressions in CEL. They can read:")
	line("")
	line("- `input`: what the run was started with, such as `input.message`.")
	line("- `steps.<id>.output`: what an earlier step produced, such as `steps.draft.output.reply`.")
	line("- `steps.<id>.label`: the label a decide step chose.")
	line("- `steps.<id>.visit`: how many times a step has run, for putting a limit on a loop: `steps.check.visit < 3`.")
	line("- In a step's own `next` rules: `label` after a decide step, `outcome` after a human step (`outcome == \"rejected\"`), and `state` (`state == \"failed\"`).")
	line("")
	line("A `next` rule that sends a run back to an earlier step should test a `visit` number, or the run's budget is the only limit on the loop.")
	line("")
	line("## What a definition may name")
	line("")
	line("A handler, a tool, a connection and a published prompt must exist in the workspace: read the catalogue before writing. A definition cannot create a connection or hold a secret.")
	line("")
	line("## An example")
	line("")
	line("```yaml")
	b.WriteString(example)
	line("```")
	return b.String()
}

// contractGaps lists every key in the tables that has no note, for the test
// that keeps the contract whole.
func contractGaps() []string {
	var gaps []string
	for _, key := range yamlKeys(Definition{}) {
		if topNotes[key] == "" {
			gaps = append(gaps, "definition."+key)
		}
	}
	for _, key := range yamlKeys(Step{}) {
		if fieldNotes[key] == "" {
			gaps = append(gaps, "step."+key)
		}
	}
	for _, kind := range kindOrder {
		if kindNotes[kind] == "" {
			gaps = append(gaps, "kind."+kind)
		}
	}
	sort.Strings(gaps)
	return gaps
}

// Uses is what a workflow names outside itself: what a reviewer needs to see
// before publishing it.
type Uses struct {
	// Handlers are the functions its steps run, run to undo a step, and run
	// to fill an agent's working directory.
	Handlers []string `json:"handlers"`
	// Connections are the third parties it calls, tells, or fetches files from.
	Connections []string `json:"connections"`
	// Prompts are the prompts its ai and decide steps are given.
	Prompts []string `json:"prompts"`
	// Tools are what its agents may call.
	Tools []string `json:"tools"`
	// ShellHosts are the hosts its agents' shells may connect to.
	ShellHosts []string `json:"shell_hosts"`
}

// Uses lists what the definition names, each list sorted and without repeats.
// It is read from the parsed definition, so it finds a name however the YAML
// was written.
func (d *Definition) Uses() Uses {
	sets := [5]map[string]bool{{}, {}, {}, {}, {}}
	add := func(i int, names ...string) {
		for _, n := range names {
			if n != "" {
				sets[i][n] = true
			}
		}
	}
	for _, s := range d.Steps {
		add(0, s.Handler, s.Compensate)
		add(1, s.Connection)
		add(2, s.Prompt, s.Template)
		for _, f := range s.Files {
			add(1, f.Connection)
		}
		if s.Workspace != nil {
			add(0, s.Workspace.Handler)
		}
		if s.Shell != nil {
			add(4, s.Shell.Hosts...)
		}
		if s.Tools != nil {
			add(3, s.Tools.Read...)
			add(3, s.Tools.Write...)
			add(3, s.Tools.Approve...)
		}
	}
	for _, h := range d.Hooks {
		add(1, h.Connection)
	}
	list := func(i int) []string {
		out := make([]string, 0, len(sets[i]))
		for n := range sets[i] {
			out = append(out, n)
		}
		sort.Strings(out)
		return out
	}
	return Uses{Handlers: list(0), Connections: list(1), Prompts: list(2), Tools: list(3), ShellHosts: list(4)}
}
