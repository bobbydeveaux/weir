package spec

import (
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
