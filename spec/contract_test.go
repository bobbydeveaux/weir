package spec

import (
	"reflect"
	"strings"
	"testing"
)

func TestTheContractDescribesEverythingTheCheckerKnows(t *testing.T) {
	if gaps := contractGaps(); len(gaps) > 0 {
		t.Errorf("the contract has no note for: %s", strings.Join(gaps, ", "))
	}
	// Every kind-specific field belongs to a kind in the table, and to no field twice.
	listed := map[string]string{}
	for kind, fields := range KindFields {
		for _, f := range fields {
			if _, known := kindFields(&Step{})[f]; !known {
				t.Errorf("%s lists %s, which is not a field of any kind", kind, f)
			}
			listed[f] = kind
		}
	}
	for f := range kindFields(&Step{}) {
		if listed[f] == "" {
			t.Errorf("the field %s belongs to no kind in the table", f)
		}
	}

	text := Contract()
	for _, kind := range []string{KindDecide, KindAI, KindDeterministic, KindHuman, KindExternal} {
		if !strings.Contains(text, "### `"+kind+"`") {
			t.Errorf("the contract does not describe the kind %s", kind)
		}
		for _, f := range KindFields[kind] {
			if !strings.Contains(text, "- `"+f+"`: ") {
				t.Errorf("the contract does not describe %s, a field of %s", f, kind)
			}
		}
	}
	for _, provider := range DecideProviders {
		if !strings.Contains(text, provider) {
			t.Errorf("the contract does not name the provider %s", provider)
		}
	}
	if !strings.Contains(text, `"`+ContractVersion+`"`) {
		t.Error("the contract does not say which contract version to write")
	}
}

func TestTheContractsExampleIsValid(t *testing.T) {
	def, err := Parse([]byte(Example()))
	if err != nil {
		t.Fatal(err)
	}
	problems := def.Problems(ValidateOptions{HandlerExists: func(string) bool { return true }})
	if len(problems) > 0 {
		t.Errorf("the example in the contract has problems: %v", problems)
	}
	if !strings.Contains(Contract(), Example()) {
		t.Error("the contract does not hold the example")
	}
}

func TestUsesListsEverythingADefinitionReaches(t *testing.T) {
	def, err := Parse([]byte(`
weir: "0.1"
namespace: support
name: fix
steps:
  - id: label
    kind: decide
    template: label@2
    labels: [bug, other]
  - id: fix
    kind: ai
    prompt: fix@1
    tools: { read: [tracker.search], write: [tracker.comment], approve: [tracker.close] }
    files:
      - { connection: store, path: /spec.pdf, name: spec.pdf }
    workspace: { handler: github.checkout }
    shell: { hosts: [proxy.golang.org, "*.githubusercontent.com"] }
  - { id: file, kind: deterministic, "handler": demo.file, compensate: demo.unfile }
  - id: tell
    kind: external
    connection: tracker
    call: { path: /done }
    resume: none
hooks:
  - { "connection": pager, path: /done, on: [run.failed] }
`))
	if err != nil {
		t.Fatal(err)
	}
	got := def.Uses()
	want := Uses{
		Handlers:    []string{"demo.file", "demo.unfile", "github.checkout"},
		Connections: []string{"pager", "store", "tracker"},
		Prompts:     []string{"fix@1", "label@2"},
		Tools:       []string{"tracker.close", "tracker.comment", "tracker.search"},
		ShellHosts:  []string{"*.githubusercontent.com", "proxy.golang.org"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Uses() = %+v\nwant     %+v", got, want)
	}
	// Nothing named is an empty list, not a missing one.
	if none := (&Definition{}).Uses(); none.Handlers == nil || none.ShellHosts == nil {
		t.Errorf("a definition that names nothing = %+v, want empty lists", none)
	}
}
