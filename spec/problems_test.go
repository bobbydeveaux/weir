package spec

import (
	"strings"
	"testing"
)

// object is the smallest output schema an ai step may declare.
var object = &Schema{Schema: map[string]any{"type": "object"}}

// TestProblemsAreTheSameOnesInTheSameOrder pins the whole list Problems
// returns, word for word. People are shown the list and Validate leads with
// its first entry, so the order is part of the behaviour.
//
// Each case sets at most one entry in any map the checker ranges over, since
// Go visits a map's keys in no fixed order.
func TestProblemsAreTheSameOnesInTheSameOrder(t *testing.T) {
	registered := func(name string) bool { return name == "core.noop" || name == "github.checkout" }
	opts := ValidateOptions{
		HandlerExists:   registered,
		WorkspaceExists: registered,
		HandlerRules: func(s *Step) []string {
			if s.ID == "ruled" {
				return []string{"input needs a title", "input needs a body"}
			}
			return nil
		},
	}
	for _, tc := range []struct {
		name string
		def  Definition
		opts ValidateOptions
		want []string
	}{
		{
			name: "the document, its hooks and its triggers",
			want: []string{
				`weir: must be "0.1", got "9"`,
				`namespace: "Bad" must be lower-case letters, digits and hyphens, starting with a letter`,
				`name: "" must be lower-case letters, digits and hyphens, starting with a letter`,
				`steps: a definition needs at least one step`,
				`hooks[0]: needs a connection and a path starting with a slash`,
				`hooks[0]: on must list at least one thing to report, such as run.succeeded`,
				`hooks[1]: needs a connection and a path starting with a slash`,
				`hooks[1]: secret: a secret is named as env:NAME or file:name, not "vault:x"`,
				`hooks[1]: on "Run" must be a name such as run.succeeded, a family such as run.*, or *`,
				`hooks[1]: on "run" must be a name such as run.succeeded, a family such as run.*, or *`,
				`hooks[3]: needs a connection and a path starting with a slash`,
				`triggers[0]: a trigger has an event or a schedule, not both`,
				`triggers[0]: when: ` + bad(`event.data.x ==`),
				`triggers[0]: input: a: ` + bad(`event.data.a +`),
				`triggers[1]: schedule: minute: "61" is outside 0 to 59`,
				`triggers[1]: when applies to an event, not to a schedule`,
				`triggers[3]: event "Order Placed" must be lower-case words joined by dots, such as order.placed`,
				`triggers[4]: event "" must be lower-case words joined by dots, such as order.placed`,
				`triggers[6]: when applies to an event, not to a schedule`,
				`triggers[6]: when: ` + bad(`event.data.x ==`),
			},
			def: Definition{
				Weir: "9", Namespace: "Bad", Name: "",
				Hooks: []Hook{
					{},
					{Connection: "app", Path: "hook", On: []string{"run.succeeded", "Run", "*", "run"}, Secret: "vault:x"},
					{Connection: "app", Path: "/hook", On: []string{"run.*"}, Secret: "env:KEY"},
					{Path: "/hook", On: []string{"step.failed"}},
				},
				Triggers: []Trigger{
					{Event: "order.placed", Schedule: "0 7 * * *", When: "event.data.x ==", Input: map[string]any{"a": "event.data.a +"}},
					{Schedule: "61 * * * *", When: "true"},
					{Schedule: "0 7 * * *", Input: map[string]any{"at": "event.data.at"}},
					{Event: "Order Placed"},
					{},
					{Event: "order.placed", When: "event.data.ok", Input: map[string]any{"a": "event.data.a"}},
					{Schedule: "0 7 * * *", When: "event.data.x =="},
				},
			},
		},
		{
			name: "ids, files between steps and the shared envelope",
			want: []string{
				`steps: id "plain" is used more than once`,
				`steps: write: files[0] names the step itself`,
				`steps: write: files[1] names step "plain", which is not a step that writes files`,
				`steps: write: files[2] names step "nowhere", which is not a step that writes files`,
				`steps[1] (plain): on_failure "explode" is not one of block, cancel, continue`,
				`steps[1] (plain): timeout: "soon" is not a duration (use forms such as 30s, 5m, 48h or 2d)`,
				`steps[1] (plain): retry.attempts must be at least 1`,
				`steps[1] (plain): retry.backoff: "later" is not a duration (use forms such as 30s, 5m, 48h or 2d)`,
				`steps[1] (plain): next[0].go names step "nowhere", which does not exist`,
				`steps[1] (plain): next[0].when: ` + bad(`label ==`),
				`steps[1] (plain): input: title: ` + bad(`input.title +`),
				`steps[1] (plain): compensate handler "core.undo" is not registered`,
				`steps[2] (plain): compensate is only allowed on a deterministic step`,
				`steps[3] (Bad-ID): id must be lower-case letters, digits and underscores, starting with a letter`,
				`steps[3] (Bad-ID): kind "magic" is not one of decide, ai, deterministic, human, external`,
				`steps[4] (ruled): a deterministic step must name a handler`,
				`steps[4] (ruled): input needs a title`,
				`steps[4] (ruled): input needs a body`,
				`steps[4] (ruled): labels is not a field of a deterministic step`,
				`steps[4] (ruled): prompt is not a field of a deterministic step`,
				`steps[5] (unnamed): a deterministic step must name a handler`,
			},
			def: Definition{
				Weir: ContractVersion, Namespace: "test", Name: "sample",
				Steps: []Step{
					{
						ID: "write", Kind: KindAI, Prompt: "write@1", Output: object, Budget: &Budget{USD: 1}, Writes: &Writes{},
						Files: []FileRef{{Step: "write"}, {Step: "plain"}, {Step: "nowhere"}, {Connection: "docs", Path: "/a", Name: "a.txt"}},
					},
					{
						ID: "plain", Kind: KindDeterministic, Handler: "core.noop", Compensate: "core.undo",
						OnFailure: "explode", Timeout: "soon",
						Retry: &Retry{Attempts: 0, Backoff: "later"},
						Next:  []Next{{Go: "nowhere", When: "label =="}, {Go: "write"}, {Go: "write", When: "true"}},
						Input: map[string]any{"title": "input.title +"},
					},
					{ID: "plain", Kind: KindHuman, Assign: &Assign{Role: "ops"}, Compensate: "core.undo", Retry: &Retry{Attempts: 2, Backoff: "5s"}},
					{ID: "Bad-ID", Kind: "magic", OnFailure: OnFailureContinue, Timeout: "2d"},
					{ID: "ruled", Kind: KindDeterministic, Prompt: "fix@1", Labels: []string{"a"}},
					{ID: "unnamed", Kind: KindDeterministic},
				},
			},
			opts: opts,
		},
		{
			name: "a decide step",
			want: []string{
				`steps[0] (route): template must name a pinned version, such as incident-route@3`,
				`steps[0] (route): labels needs at least two labels`,
				`steps[0] (route): default "other" must be one of the labels`,
				`steps[0] (route): confidence must be between 0 and 1`,
				`steps[0] (route): describe has "missing", which is not one of the labels`,
				`steps[0] (route): provider "crystal-ball" is not known; it must be one of jev, gemini-decision, claude, codex`,
				`steps[0] (route): handler is not a field of a decide step`,
				`steps[0] (route): poll is not a field of a decide step`,
				`steps[1] (low): confidence must be between 0 and 1`,
			},
			def: Definition{
				Weir: ContractVersion, Namespace: "test", Name: "sample",
				Steps: []Step{
					{
						ID: "route", Kind: KindDecide, Template: "route", Labels: []string{"only"}, Default: "other", Confidence: 1.5,
						Describe: map[string]string{"missing": "Not a label"}, Provider: "crystal-ball", Handler: "core.noop", Poll: &Poll{},
					},
					{ID: "low", Kind: KindDecide, Template: "route@1", Labels: []string{"a", "b"}, Default: "a", Confidence: -0.1},
				},
			},
		},
		{
			name: "an ai step with everything wrong",
			want: []string{
				`steps: fix: files[0] names the step itself`,
				`steps: fix: files[1] names the step itself`,
				`steps: fix: files[2] names the step itself`,
				`steps[0] (fix): prompt must name a pinned version, such as fix-incident@7`,
				`steps[0] (fix): an ai step must declare an output schema`,
				`steps[0] (fix): an ai step must declare a budget in usd`,
				`steps[0] (fix): files[0] names a step, so it must not also set connection, path or name`,
				`steps[0] (fix): files[1] names a step, so it must not also set connection, path or name`,
				`steps[0] (fix): files[2] names a step, so it must not also set connection, path or name`,
				`steps[0] (fix): files[4] needs either a step, or a connection, a path starting with a slash, and a plain name`,
				`steps[0] (fix): files[5] needs either a step, or a connection, a path starting with a slash, and a plain name`,
				`steps[0] (fix): files[6] needs either a step, or a connection, a path starting with a slash, and a plain name`,
				`steps[0] (fix): files[7] needs either a step, or a connection, a path starting with a slash, and a plain name`,
				`steps[0] (fix): files[8] needs either a step, or a connection, a path starting with a slash, and a plain name`,
				`steps[0] (fix): writes.max_files must be between 1 and 200`,
				`steps[0] (fix): writes.max_megabytes must be between 1 and 64`,
				`steps[0] (fix): writes.only lists more than 50 paths`,
				`steps[0] (fix): writes.only: " " is not a path pattern, such as *_test.go or billing/`,
				`steps[0] (fix): writes.only: "!keep" is not a path pattern, such as *_test.go or billing/`,
				`steps[0] (fix): writes.only: "#note" is not a path pattern, such as *_test.go or billing/`,
				`steps[0] (fix): shell.hosts lists more than 50 hosts`,
				`steps[0] (fix): shell.hosts: "Proxy.Golang.org" is not a host name, such as proxy.golang.org or *.githubusercontent.com`,
				`steps[0] (fix): shell.hosts: "localhost" is not a host name, such as proxy.golang.org or *.githubusercontent.com`,
				`steps[0] (fix): workspace.handler must name what prepares the directory, such as github.checkout`,
				`steps[0] (fix): a step with a workspace cannot also list files; what it needs must be in the directory it is given`,
				`steps[0] (fix): assign is not a field of a ai step`,
				`steps[0] (fix): call is not a field of a ai step`,
				`steps[0] (fix): handler is not a field of a ai step`,
				`steps[0] (fix): template is not a field of a ai step`,
				`steps[1] (over): an ai step must declare an output schema`,
				`steps[1] (over): an ai step must declare a budget in usd`,
				`steps[1] (over): writes.max_files must be between 1 and 200`,
				`steps[1] (over): writes.max_megabytes must be between 1 and 64`,
				`steps[1] (over): writes.never: "" is not a path pattern, such as *_test.go or billing/`,
				`steps[1] (over): workspace.handler "github.clone" is not registered`,
				`steps[3] (both): a step with a workspace cannot also list files; what it needs must be in the directory it is given`,
			},
			def: Definition{
				Weir: ContractVersion, Namespace: "test", Name: "sample",
				Steps: []Step{
					{
						ID: "fix", Kind: KindAI, Prompt: "fix", Output: &Schema{}, Budget: &Budget{},
						Files: []FileRef{
							{Step: "fix", Connection: "docs"},
							{Step: "fix", Path: "/a"},
							{Step: "fix", Name: "a.txt"},
							{Connection: "docs", Path: "/a", Name: "a.txt"},
							{Path: "/a", Name: "a.txt"},
							{Connection: "docs", Path: "a", Name: "a.txt"},
							{Connection: "docs", Path: "/a"},
							{Connection: "docs", Path: "/a", Name: "dir/a.txt"},
							{Connection: "docs", Path: "/a", Name: `dir\a.txt`},
						},
						Writes:    &Writes{MaxFiles: -1, MaxMegabytes: MaxWriteMegabytes + 1, Only: append(manyRules(MaxPathRules), " ", "!keep", "#note")},
						Shell:     &Shell{Hosts: append(manyHosts(MaxShellHosts), "Proxy.Golang.org", "*.githubusercontent.com", "localhost")},
						Workspace: &Workspace{Handler: "checkout"},
						Template:  "route@1", Handler: "core.noop", Assign: &Assign{}, Call: &Call{},
					},
					{
						ID: "over", Kind: KindAI, Prompt: "fix@1", Budget: &Budget{Minutes: 5},
						Writes:    &Writes{MaxFiles: MaxWriteFiles + 1, MaxMegabytes: -1, Never: []string{"billing/", ""}},
						Shell:     &Shell{},
						Workspace: &Workspace{Handler: "github.clone"},
					},
					{
						ID: "fine", Kind: KindAI, Prompt: "fix@1", Output: object, Budget: &Budget{USD: 2}, Tier: "fast",
						Tools:     &Tools{Read: []string{"files.read"}},
						Writes:    &Writes{MaxFiles: MaxWriteFiles, MaxMegabytes: MaxWriteMegabytes, Only: []string{"*_test.go"}, Never: []string{"billing/"}},
						Shell:     &Shell{Hosts: []string{"proxy.golang.org"}},
						Workspace: &Workspace{Handler: "github.checkout"},
					},
					{
						ID: "both", Kind: KindAI, Prompt: "fix@1", Output: object, Budget: &Budget{USD: 2},
						Files:     []FileRef{{Connection: "docs", Path: "/a", Name: "a.txt"}},
						Workspace: &Workspace{Handler: "github.checkout"},
					},
				},
			},
			opts: opts,
		},
		{
			name: "an ai step when nothing is known about workspaces",
			want: []string{
				`steps[1] (bare): prompt must name a pinned version, such as fix-incident@7`,
				`steps[1] (bare): an ai step must declare an output schema`,
				`steps[1] (bare): an ai step must declare a budget in usd`,
			},
			def: Definition{
				Weir: ContractVersion, Namespace: "test", Name: "sample",
				Steps: []Step{
					{ID: "fix", Kind: KindAI, Prompt: "fix@1", Output: object, Budget: &Budget{USD: 2}, Workspace: &Workspace{Handler: "github.clone"}},
					{ID: "bare", Kind: KindAI},
				},
			},
		},
		{
			name: "a human step",
			want: []string{
				`steps[0] (nobody): a human step must assign a role or a user`,
				`steps[0] (nobody): escalate[0].after: "soon" is not a duration (use forms such as 30s, 5m, 48h or 2d)`,
				`steps[0] (nobody): escalate[0] must name a role`,
				`steps[0] (nobody): a human step with an escalation chain must also set a timeout`,
				`steps[0] (nobody): resume is not a field of a human step`,
				`steps[1] (empty): a human step must assign a role or a user`,
				`steps[1] (empty): assign.not must be run.requester`,
			},
			def: Definition{
				Weir: ContractVersion, Namespace: "test", Name: "sample",
				Steps: []Step{
					{ID: "nobody", Kind: KindHuman, Escalate: []Escalation{{After: "soon"}, {After: "1h", Role: "lead"}}, Resume: "poll"},
					{ID: "empty", Kind: KindHuman, Assign: &Assign{Not: "run.owner"}},
					{ID: "fine", Kind: KindHuman, Assign: &Assign{User: "sam", Not: "run.requester"}, Escalate: []Escalation{{After: "1h", Role: "lead"}}, Timeout: "2d"},
				},
			},
		},
		{
			name: "an external step",
			want: []string{
				`steps[0] (bare): an external step must name a connection`,
				`steps[0] (bare): an external step must declare the call to make`,
				`steps[0] (bare): resume must be callback, poll or event`,
				`steps[1] (callback): an external step must declare the call to make`,
				`steps[1] (callback): event and when are only allowed with resume: event`,
				`steps[1] (callback): poll is only allowed with resume: poll`,
				`steps[1] (callback): a step that waits for a callback must set a timeout`,
				`steps[2] (twice): what is sent is said twice, as input and as call.body; keep one`,
				`steps[2] (twice): event and when are only allowed with resume: event`,
				`steps[3] (body): an external step must name a connection`,
				`steps[3] (body): call.body: id: ` + bad(`input.id +`),
				`steps[4] (poll_bare): resume: poll needs poll.until`,
				`steps[5] (poll_empty): resume: poll needs poll.until`,
				`steps[6] (poll_bad): event and when are only allowed with resume: event`,
				`steps[6] (poll_bad): poll.until: ` + bad(`response.done ==`),
				`steps[6] (poll_bad): poll.every: "soon" is not a duration (use forms such as 30s, 5m, 48h or 2d)`,
				`steps[8] (event_bare): resume: event needs event, the type to wait for: lower-case words joined by dots, such as order.placed`,
				`steps[8] (event_bare): resume: event needs when, which says which event is this run's`,
				`steps[8] (event_bare): a step that waits for an event must set a timeout`,
				`steps[9] (event_bad): poll is only allowed with resume: poll`,
				`steps[9] (event_bad): resume: event needs event, the type to wait for: lower-case words joined by dots, such as order.placed`,
				`steps[9] (event_bad): when: ` + bad(`event.data.id ==`),
				`steps[10] (event_calls): an external step must declare the call to make`,
				`steps[11] (event_call_only): an external step must name a connection`,
				`steps[13] (other): resume must be callback, poll or event`,
				`steps[13] (other): budget is not a field of a external step`,
				`steps[13] (other): prompt is not a field of a external step`,
			},
			def: Definition{
				Weir: ContractVersion, Namespace: "test", Name: "sample",
				Steps: []Step{
					{ID: "bare", Kind: KindExternal},
					{ID: "callback", Kind: KindExternal, Resume: "callback", Connection: "crm", Call: &Call{}, Event: "order.placed", Poll: &Poll{Until: "true"}},
					{
						ID: "twice", Kind: KindExternal, Resume: "callback", Timeout: "1h", Connection: "crm",
						Call:  &Call{Path: "/orders", Body: map[string]any{"id": "input.id"}},
						Input: map[string]any{"id": "input.id"}, When: "true",
					},
					{ID: "body", Kind: KindExternal, Resume: "callback", Timeout: "1h", Call: &Call{Path: "/orders", Body: map[string]any{"id": "input.id +"}}, Input: map[string]any{"id": "input.id"}},
					{ID: "poll_bare", Kind: KindExternal, Resume: "poll", Connection: "crm", Call: &Call{Path: "/orders"}},
					{ID: "poll_empty", Kind: KindExternal, Resume: "poll", Connection: "crm", Call: &Call{Path: "/orders"}, Poll: &Poll{Every: "soon"}},
					{ID: "poll_bad", Kind: KindExternal, Resume: "poll", Connection: "crm", Call: &Call{Path: "/orders"}, Poll: &Poll{Until: "response.done ==", Every: "soon"}, When: "true"},
					{ID: "poll_fine", Kind: KindExternal, Resume: "poll", Connection: "crm", Call: &Call{Path: "/orders"}, Poll: &Poll{Until: "response.done", Every: "30s"}},
					{ID: "event_bare", Kind: KindExternal, Resume: ResumeEvent},
					{ID: "event_bad", Kind: KindExternal, Resume: ResumeEvent, Event: "Order Placed", When: "event.data.id ==", Timeout: "1h", Poll: &Poll{}},
					{ID: "event_calls", Kind: KindExternal, Resume: ResumeEvent, Event: "order.placed", When: "true", Timeout: "1h", Connection: "crm"},
					{ID: "event_call_only", Kind: KindExternal, Resume: ResumeEvent, Event: "order.placed", When: "true", Timeout: "1h", Call: &Call{Path: "/orders"}},
					{ID: "event_fine", Kind: KindExternal, Resume: ResumeEvent, Event: "order.placed", When: "event.data.id == input.id", Timeout: "1h"},
					{ID: "other", Kind: KindExternal, Resume: "webhook", Connection: "crm", Call: &Call{Path: "/orders"}, Prompt: "fix@1", Budget: &Budget{}},
				},
			},
		},
		{
			name: "a definition with nothing wrong",
			def: Definition{
				Weir: ContractVersion, Namespace: "test", Name: "sample",
				Steps: []Step{{ID: "work", Kind: KindDeterministic, Handler: "core.noop", Compensate: "core.noop", End: true}},
			},
			opts: opts,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.def.Problems(tc.opts)
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("Problems() =\n%s\nwant\n%s", quoted(got), quoted(tc.want))
			}
			if tc.want == nil && got != nil {
				t.Errorf("Problems() = %#v, want nil", got)
			}
			err := tc.def.Validate(tc.opts)
			switch {
			case len(tc.want) == 0 && err != nil:
				t.Errorf("Validate() = %v, want no error", err)
			case len(tc.want) > 0 && (err == nil || !strings.HasPrefix(err.Error(), "definition is not valid:\n  - "+tc.want[0])):
				t.Errorf("Validate() = %v, want it to lead with %q", err, tc.want[0])
			}
		})
	}
}

// bad returns what the checker says about an expression that does not
// compile. The words are CEL's, so the test asks for them and does not repeat them.
func bad(expr string) string { return CheckExpression(expr).Error() }

// quoted writes a list of problems as Go source, one to a line, so that a
// failure can be read against the test.
func quoted(lines []string) string {
	var b strings.Builder
	for _, line := range lines {
		b.WriteString("\t`" + line + "`,\n")
	}
	return b.String()
}

func manyRules(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "dir/"
	}
	return out
}

func manyHosts(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "example.com"
	}
	return out
}

func TestALoopWithNoVisitLimitIsWarnedAbout(t *testing.T) {
	step := func(id string, next ...Next) Step {
		return Step{ID: id, Kind: KindDeterministic, Handler: "core.noop", Next: next}
	}
	for _, tc := range []struct {
		name  string
		steps []Step
		want  []string
	}{
		{name: "no steps"},
		{name: "a straight line", steps: []Step{step("a"), step("b"), step("c")}},
		{
			name:  "a step that goes back",
			steps: []Step{step("a"), step("b"), step("c", Next{When: "output.retry", Go: "a"})},
			want:  []string{"the loop a → b → c → a has no visit limit: no rule on it tests steps.<id>.visit, so only the run's budget stops it"},
		},
		{
			name:  "a step that goes back to itself",
			steps: []Step{step("a", Next{When: "output.again", Go: "a"})},
			want:  []string{"the loop a → a has no visit limit: no rule on it tests steps.<id>.visit, so only the run's budget stops it"},
		},
		{
			name:  "a loop that a rule limits",
			steps: []Step{step("a"), step("b", Next{When: "steps.a.visit < 3", Go: "a"})},
		},
		{
			name: "a loop limited by a rule elsewhere on it",
			steps: []Step{
				step("a", Next{When: "steps.a.visit > 3", Go: "c"}),
				step("b", Next{Go: "a"}),
				step("c"),
			},
		},
		{
			// b always goes on to c, so it never falls through; c is the way back.
			name: "the shortest way round is the one named",
			steps: []Step{
				step("a", Next{When: "output.skip", Go: "c"}),
				step("b", Next{Go: "c"}),
				step("c", Next{When: "output.retry", Go: "a"}, Next{When: "output.redo", Go: "b"}),
			},
			want: []string{
				"the loop a → c → a has no visit limit: no rule on it tests steps.<id>.visit, so only the run's budget stops it",
				"the loop b → c → b has no visit limit: no rule on it tests steps.<id>.visit, so only the run's budget stops it",
			},
		},
		{
			name: "a step that ends the run goes nowhere",
			steps: []Step{
				step("a", Next{When: "output.skip", Go: "c"}),
				{ID: "b", Kind: KindDeterministic, Handler: "core.noop", End: true},
				step("c", Next{When: "output.redo", Go: "b"}),
			},
		},
		{
			name:  "a rule that names no step is passed over",
			steps: []Step{step("a"), step("b", Next{When: "output.retry", Go: "nowhere"}, Next{When: "output.again", Go: "a"})},
			want:  []string{"the loop a → b → a has no visit limit: no rule on it tests steps.<id>.visit, so only the run's budget stops it"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			def := Definition{Steps: tc.steps}
			got := def.Warnings()
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("Warnings() =\n%s\nwant\n%s", quoted(got), quoted(tc.want))
			}
			// Callers leave warnings out of a reply when the list is nil.
			if tc.want == nil && got != nil {
				t.Errorf("Warnings() = %#v, want nil", got)
			}
		})
	}
}

func TestAScheduleThatCannotBeReadSaysWhy(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{"* * * *", `a schedule has five fields (minute, hour, day of month, month, day of week), and "* * * *" has 4`},
		{"60 * * * *", `minute: "60" is outside 0 to 59`},
		{"* 24 * * *", `hour: "24" is outside 0 to 23`},
		{"* * 0 * *", `day of month: "0" is outside 1 to 31`},
		{"* * * 13 *", `month: "13" is outside 1 to 12`},
		{"* * * * 8", `day of week: "8" is outside 0 to 7`},
		{"a * * * *", `minute: "a" is not a number, a range or *`},
		{"*/0 * * * *", `minute: "*/0": the step after / must be a whole number above zero`},
		{"*/x * * * *", `minute: "*/x": the step after / must be a whole number above zero`},
		{"5-1 * * * *", `minute: "5-1" is outside 0 to 59`},
		{"1- * * * *", `minute: "1-" is not a range`},
		{"1-x/2 * * * *", `minute: "1-x/2" is not a range`},
		{"-5 * * * *", `minute: "-5" is not a number, a range or *`},
		{"1,,2 * * * *", `minute: "" is not a number, a range or *`},
		{"1,70 * * * *", `minute: "70" is outside 0 to 59`},
		// The step is read before the range, so it is the one reported.
		{"a/0 * * * *", `minute: "a/0": the step after / must be a whole number above zero`},
		{"0 7 * * 1-9/2", `day of week: "1-9/2" is outside 0 to 7`},
	} {
		_, err := ParseSchedule(tc.expr)
		if err == nil || err.Error() != tc.want {
			t.Errorf("ParseSchedule(%q) = %v, want %q", tc.expr, err, tc.want)
		}
	}
}

func TestAScheduleFieldAllowsExactlyTheValuesItNames(t *testing.T) {
	bits := func(ns ...int) field {
		var f field
		for _, n := range ns {
			f |= 1 << uint(n)
		}
		return f
	}
	for _, tc := range []struct {
		text     string
		min, max int
		want     field
	}{
		{"*", 0, 7, bits(0, 1, 2, 3, 4, 5, 6, 7)},
		{"*/3", 0, 7, bits(0, 3, 6)},
		{"*/3", 1, 12, bits(1, 4, 7, 10)},
		{"5", 0, 59, bits(5)},
		{"5/20", 0, 59, bits(5, 25, 45)}, // from 5 onwards, every 20
		{"9-17/4", 0, 23, bits(9, 13, 17)},
		{"1-3", 0, 7, bits(1, 2, 3)},
		{"1,3,5-6", 0, 7, bits(1, 3, 5, 6)},
		{"7", 0, 7, bits(7)},
		{"3-3", 0, 7, bits(3)},
	} {
		got, err := parseField(tc.text, tc.min, tc.max)
		if err != nil || got != tc.want {
			t.Errorf("parseField(%q, %d, %d) = %b, %v; want %b", tc.text, tc.min, tc.max, got, err, tc.want)
		}
	}
}
