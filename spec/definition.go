// Package spec defines the workflow contract: the shape of a definition,
// how it is parsed, and the rules it must obey before it can be published.
package spec

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	ignore "github.com/sabhiram/go-gitignore"
	"gopkg.in/yaml.v3"

	"github.com/bobbydeveaux/weir/internal/secrets"
)

// ContractVersion is the only value of the top-level `weir:` key this engine accepts.
const ContractVersion = "0.1"

// Step kinds.
const (
	KindDecide        = "decide"
	KindAI            = "ai"
	KindDeterministic = "deterministic"
	KindHuman         = "human"
	KindExternal      = "external"
)

// ResumeEvent is the resume mode of an external step that waits for an event.
const ResumeEvent = "event"

// Failure policies: what happens to the run when a step fails for good.
const (
	OnFailureBlock    = "block"
	OnFailureCancel   = "cancel"
	OnFailureContinue = "continue"
)

// Definition is one workflow.
type Definition struct {
	Weir      string  `yaml:"weir" json:"weir"`
	Namespace string  `yaml:"namespace" json:"namespace"`
	Name      string  `yaml:"name" json:"name"`
	Version   int     `yaml:"version,omitempty" json:"version,omitempty"` // informational; the engine assigns versions
	Input     *Schema `yaml:"input,omitempty" json:"input,omitempty"`
	Budget    *Budget `yaml:"budget,omitempty" json:"budget,omitempty"`
	Steps     []Step  `yaml:"steps" json:"steps"`

	// Triggers say which events start a run of this workflow.
	Triggers []Trigger `yaml:"triggers,omitempty" json:"triggers,omitempty"`
	// Tiers is accepted so that documents written against the full spec still
	// parse. The engine does not act on it yet; Unsupported reports it when set.
	Tiers any `yaml:"tiers,omitempty" json:"tiers,omitempty"`
	// Hooks tell an application when something happens to a run.
	Hooks []Hook `yaml:"hooks,omitempty" json:"hooks,omitempty"`
}

// Schema holds a JSON Schema, written inline in the definition.
type Schema struct {
	Schema map[string]any `yaml:"schema" json:"schema"`
}

// Budget limits spend, and for a step how long its agent may run. A run has no
// time limit: Minutes on a definition's own budget is not acted on, and
// Unsupported reports it.
type Budget struct {
	USD     float64 `yaml:"usd,omitempty" json:"usd,omitempty"`
	Minutes float64 `yaml:"minutes,omitempty" json:"minutes,omitempty"`
}

// Step is one unit of work. Which fields apply depends on Kind.
type Step struct {
	ID   string `yaml:"id" json:"id"`
	Kind string `yaml:"kind" json:"kind"`

	// The shared envelope.
	Input      map[string]any `yaml:"input,omitempty" json:"input,omitempty"`
	Output     *Schema        `yaml:"output,omitempty" json:"output,omitempty"`
	Retry      *Retry         `yaml:"retry,omitempty" json:"retry,omitempty"`
	Timeout    string         `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	Next       []Next         `yaml:"next,omitempty" json:"next,omitempty"`
	OnFailure  string         `yaml:"on_failure,omitempty" json:"on_failure,omitempty"`
	Compensate string         `yaml:"compensate,omitempty" json:"compensate,omitempty"`
	End        bool           `yaml:"end,omitempty" json:"end,omitempty"`

	// decide
	Template   string   `yaml:"template,omitempty" json:"template,omitempty"`
	Labels     []string `yaml:"labels,omitempty" json:"labels,omitempty"`
	Confidence float64  `yaml:"confidence,omitempty" json:"confidence,omitempty"`
	Default    string   `yaml:"default,omitempty" json:"default,omitempty"`
	// Describe says what each label means, by label. It is optional, and
	// helps the model choose.
	Describe map[string]string `yaml:"describe,omitempty" json:"describe,omitempty"`
	// Provider names what answers a decide step: a decision model (jev,
	// gemini-decision) or a language model (claude, codex). Empty means the
	// server's default.
	Provider string `yaml:"provider,omitempty" json:"provider,omitempty"`

	// ai
	Prompt string `yaml:"prompt,omitempty" json:"prompt,omitempty"`
	Tier   string `yaml:"tier,omitempty" json:"tier,omitempty"`
	Tools  *Tools `yaml:"tools,omitempty" json:"tools,omitempty"`
	// Files are documents fetched for the agent to read.
	Files []FileRef `yaml:"files,omitempty" json:"files,omitempty"`
	// Writes lets the agent produce files, which Weir keeps for later steps
	// and for the application.
	Writes *Writes `yaml:"writes,omitempty" json:"writes,omitempty"`
	// Shell gives the agent a sandboxed shell.
	Shell *Shell `yaml:"shell,omitempty" json:"shell,omitempty"`
	// Workspace prepares the agent's working directory before it runs.
	Workspace *Workspace `yaml:"workspace,omitempty" json:"workspace,omitempty"`
	Budget    *Budget    `yaml:"budget,omitempty" json:"budget,omitempty"`

	// deterministic
	Handler string `yaml:"handler,omitempty" json:"handler,omitempty"`

	// human
	Assign   *Assign      `yaml:"assign,omitempty" json:"assign,omitempty"`
	Escalate []Escalation `yaml:"escalate,omitempty" json:"escalate,omitempty"`
	Outcomes []string     `yaml:"outcomes,omitempty" json:"outcomes,omitempty"`

	// external
	Connection string `yaml:"connection,omitempty" json:"connection,omitempty"`
	Call       *Call  `yaml:"call,omitempty" json:"call,omitempty"`
	Resume     string `yaml:"resume,omitempty" json:"resume,omitempty"`
	Poll       *Poll  `yaml:"poll,omitempty" json:"poll,omitempty"`
	// Event and When are for resume: event. The step waits for an event of
	// this type for which When is true. When can see the run's own steps, so
	// a run takes only the event that is about it.
	Event string `yaml:"event,omitempty" json:"event,omitempty"`
	When  string `yaml:"when,omitempty" json:"when,omitempty"`

	// Accepted but not yet acted on.
	Hooks   any `yaml:"hooks,omitempty" json:"hooks,omitempty"`
	Sandbox any `yaml:"sandbox,omitempty" json:"sandbox,omitempty"`
}

// Retry controls how many times a step is tried.
type Retry struct {
	Attempts int    `yaml:"attempts,omitempty" json:"attempts,omitempty"`
	Backoff  string `yaml:"backoff,omitempty" json:"backoff,omitempty"`
}

// Next is one routing rule. The first rule whose When is empty or true wins.
type Next struct {
	When string `yaml:"when,omitempty" json:"when,omitempty"`
	Go   string `yaml:"go" json:"go"`
}

// Tools lists what an ai step may call.
type Tools struct {
	Read    []string `yaml:"read,omitempty" json:"read,omitempty"`
	Write   []string `yaml:"write,omitempty" json:"write,omitempty"`
	Approve []string `yaml:"approve,omitempty" json:"approve,omitempty"`
}

// Assign says who a human step waits for.
type Assign struct {
	Role string `yaml:"role,omitempty" json:"role,omitempty"`
	User string `yaml:"user,omitempty" json:"user,omitempty"`
	// Not names who may not decide. The only supported value is "run.requester".
	Not string `yaml:"not,omitempty" json:"not,omitempty"`
}

// Escalation reassigns a waiting human step after a delay.
type Escalation struct {
	After string `yaml:"after" json:"after"`
	Role  string `yaml:"role" json:"role"`
}

// Call is the request an external step makes.
type Call struct {
	Method string         `yaml:"method,omitempty" json:"method,omitempty"`
	Path   string         `yaml:"path" json:"path"`
	Body   map[string]any `yaml:"body,omitempty" json:"body,omitempty"`
}

// Poll repeats an external call until a condition holds.
type Poll struct {
	Every string `yaml:"every,omitempty" json:"every,omitempty"`
	Until string `yaml:"until" json:"until"`
}

// Parse reads a YAML definition. Unknown keys are an error, so a typo cannot
// silently disable a rule.
func Parse(source []byte) (*Definition, error) {
	dec := yaml.NewDecoder(bytes.NewReader(source))
	dec.KnownFields(true)
	var def Definition
	if err := dec.Decode(&def); err != nil {
		return nil, fmt.Errorf("parse definition: %w", err)
	}
	return &def, nil
}

// WellFormed reports whether source can be read as YAML at all, whatever it
// holds. A definition with an unknown key is well formed, and not valid.
func WellFormed(source []byte) error {
	var doc map[string]any
	if err := yaml.Unmarshal(source, &doc); err != nil {
		return err
	}
	if doc == nil {
		return errors.New("it is empty")
	}
	return nil
}

// ValidateOptions supplies what Validate cannot know from the document alone.
type ValidateOptions struct {
	// HandlerExists reports whether a deterministic handler is registered.
	// When nil, handler names are not checked.
	HandlerExists func(name string) bool
	// WorkspaceExists reports whether a way of preparing a working directory
	// is registered.
	WorkspaceExists func(name string) bool
	// HandlerRules returns what is wrong with a deterministic step as its
	// handler sees it: an input it must have, a field it must set. When nil,
	// no handler is asked.
	HandlerRules func(s *Step) []string
}

var (
	namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	idPattern   = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	refPattern  = regexp.MustCompile(`^([a-z][a-z0-9-]*)@([1-9][0-9]*)$`)
)

// Validate checks every rule a definition must obey before it is published.
// It returns all the problems it finds, not just the first.
func (d *Definition) Validate(opts ValidateOptions) error {
	if problems := d.Problems(opts); len(problems) > 0 {
		return errors.New("definition is not valid:\n  - " + strings.Join(problems, "\n  - "))
	}
	return nil
}

// Problems lists every rule the definition breaks, each naming the step and
// the field it is about. It is empty for a definition that is valid.
func (d *Definition) Problems(opts ValidateOptions) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	d.validateDocument(add)
	for i, h := range d.Hooks {
		validateHook(i, h, add)
	}
	for i, t := range d.Triggers {
		validateTrigger(i, t, add)
	}

	ids := d.stepIDs(add)
	d.validateFileSteps(add)

	for i := range d.Steps {
		validateStep(&d.Steps[i], i, ids, opts, add)
	}

	return problems
}

// validateDocument checks what a definition says about itself, apart from
// its hooks, triggers and steps.
func (d *Definition) validateDocument(add func(string, ...any)) {
	if d.Weir != ContractVersion {
		add("weir: must be %q, got %q", ContractVersion, d.Weir)
	}
	if !namePattern.MatchString(d.Namespace) {
		add("namespace: %q must be lower-case letters, digits and hyphens, starting with a letter", d.Namespace)
	}
	if !namePattern.MatchString(d.Name) {
		add("name: %q must be lower-case letters, digits and hyphens, starting with a letter", d.Name)
	}
	if len(d.Steps) == 0 {
		add("steps: a definition needs at least one step")
	}
}

// validateHook checks the hook at position i.
func validateHook(i int, h Hook, add func(string, ...any)) {
	if h.Connection == "" || !strings.HasPrefix(h.Path, "/") {
		add("hooks[%d]: needs a connection and a path starting with a slash", i)
	}
	if len(h.On) == 0 {
		add("hooks[%d]: on must list at least one thing to report, such as run.succeeded", i)
	}
	if h.Secret != "" {
		if err := secrets.CheckRef(h.Secret); err != nil {
			add("hooks[%d]: secret: %v", i, err)
		}
	}
	for _, on := range h.On {
		if !hookPattern.MatchString(on) {
			add("hooks[%d]: on %q must be a name such as run.succeeded, a family such as run.*, or *", i, on)
		}
	}
}

// validateTrigger checks the trigger at position i.
func validateTrigger(i int, t Trigger, add func(string, ...any)) {
	switch {
	case t.Event != "" && t.Schedule != "":
		add("triggers[%d]: a trigger has an event or a schedule, not both", i)
	case t.Schedule != "":
		if _, err := ParseSchedule(t.Schedule); err != nil {
			add("triggers[%d]: schedule: %v", i, err)
		}
		if t.When != "" {
			add("triggers[%d]: when applies to an event, not to a schedule", i)
		}
	case !eventPattern.MatchString(t.Event):
		add("triggers[%d]: event %q must be lower-case words joined by dots, such as order.placed", i, t.Event)
	}
	if t.When != "" {
		if err := CheckExpression(t.When); err != nil {
			add("triggers[%d]: when: %v", i, err)
		}
	}
	if err := checkMapping(t.Input); err != nil {
		add("triggers[%d]: input: %v", i, err)
	}
}

// stepIDs returns the set of step ids, and reports any id that more than one
// step uses.
func (d *Definition) stepIDs(add func(string, ...any)) map[string]bool {
	ids := map[string]bool{}
	for _, s := range d.Steps {
		if ids[s.ID] {
			add("steps: id %q is used more than once", s.ID)
		}
		ids[s.ID] = true
	}
	return ids
}

// validateFileSteps checks that a step asking for another step's files names
// a different step, and one that writes files.
func (d *Definition) validateFileSteps(add func(string, ...any)) {
	writers := map[string]bool{}
	for _, s := range d.Steps {
		writers[s.ID] = s.Writes != nil
	}
	for _, s := range d.Steps {
		for i, f := range s.Files {
			switch {
			case f.Step == "":
			case f.Step == s.ID:
				add("steps: %s: files[%d] names the step itself", s.ID, i)
			case !writers[f.Step]:
				add("steps: %s: files[%d] names step %q, which is not a step that writes files", s.ID, i, f.Step)
			}
		}
	}
}

// validateStep checks the step at position i: its id, the envelope every kind
// shares, and then the rules of its own kind.
func validateStep(s *Step, i int, ids map[string]bool, opts ValidateOptions, add func(string, ...any)) {
	at := fmt.Sprintf("steps[%d] (%s)", i, s.ID)
	if !idPattern.MatchString(s.ID) {
		add("%s: id must be lower-case letters, digits and underscores, starting with a letter", at)
	}
	validateEnvelope(s, at, ids, add)
	switch s.Kind {
	case KindDecide:
		validateDecide(s, at, add)
	case KindAI:
		validateAI(s, at, opts, add)
	case KindDeterministic:
		validateDeterministic(s, at, opts, add)
	case KindHuman:
		validateHuman(s, at, add)
	case KindExternal:
		validateExternal(s, at, add)
	default:
		add("%s: kind %q is not one of decide, ai, deterministic, human, external", at, s.Kind)
	}
}

func validateEnvelope(s *Step, at string, ids map[string]bool, add func(string, ...any)) {
	switch s.OnFailure {
	case "", OnFailureBlock, OnFailureCancel, OnFailureContinue:
	default:
		add("%s: on_failure %q is not one of block, cancel, continue", at, s.OnFailure)
	}
	if s.Timeout != "" {
		if _, err := ParseDuration(s.Timeout); err != nil {
			add("%s: timeout: %v", at, err)
		}
	}
	validateRetry(s, at, add)
	validateNext(s, at, ids, add)
	if err := checkMapping(s.Input); err != nil {
		add("%s: input: %v", at, err)
	}
	if s.Compensate != "" && s.Kind != KindDeterministic {
		add("%s: compensate is only allowed on a deterministic step", at)
	}
}

// validateRetry checks how many times a step is tried, and how long it waits
// between tries.
func validateRetry(s *Step, at string, add func(string, ...any)) {
	if s.Retry == nil {
		return
	}
	if s.Retry.Attempts < 1 {
		add("%s: retry.attempts must be at least 1", at)
	}
	if s.Retry.Backoff != "" {
		if _, err := ParseDuration(s.Retry.Backoff); err != nil {
			add("%s: retry.backoff: %v", at, err)
		}
	}
}

// validateNext checks that each routing rule names a step that exists, and
// that its condition compiles.
func validateNext(s *Step, at string, ids map[string]bool, add func(string, ...any)) {
	for j, n := range s.Next {
		if !ids[n.Go] {
			add("%s: next[%d].go names step %q, which does not exist", at, j, n.Go)
		}
		if n.When != "" {
			if err := CheckExpression(n.When); err != nil {
				add("%s: next[%d].when: %v", at, j, err)
			}
		}
	}
}

func validateDecide(s *Step, at string, add func(string, ...any)) {
	if !refPattern.MatchString(s.Template) {
		add("%s: template must name a pinned version, such as incident-route@3", at)
	}
	if len(s.Labels) < 2 {
		add("%s: labels needs at least two labels", at)
	}
	found := false
	for _, l := range s.Labels {
		if l == s.Default {
			found = true
		}
	}
	if !found {
		add("%s: default %q must be one of the labels", at, s.Default)
	}
	if s.Confidence < 0 || s.Confidence > 1 {
		add("%s: confidence must be between 0 and 1", at)
	}
	for label := range s.Describe {
		if !slices.Contains(s.Labels, label) {
			add("%s: describe has %q, which is not one of the labels", at, label)
		}
	}
	if s.Provider != "" && !slices.Contains(DecideProviders, s.Provider) {
		add("%s: provider %q is not known; it must be one of %s", at, s.Provider, strings.Join(DecideProviders, ", "))
	}
	forbid(s, at, add, "decide", fieldsExcept(KindFields[KindDecide]...))
}

func validateAI(s *Step, at string, opts ValidateOptions, add func(string, ...any)) {
	if !refPattern.MatchString(s.Prompt) {
		add("%s: prompt must name a pinned version, such as fix-incident@7", at)
	}
	if s.Output == nil || len(s.Output.Schema) == 0 {
		add("%s: an ai step must declare an output schema", at)
	}
	if s.Budget == nil || s.Budget.USD <= 0 {
		add("%s: an ai step must declare a budget in usd", at)
	}
	validateFiles(s, at, add)
	validateWrites(s, at, add)
	validateShell(s, at, add)
	validateWorkspace(s, at, opts, add)
	forbid(s, at, add, "ai", fieldsExcept(KindFields[KindAI]...))
}

// validateFiles checks the form of each file an ai step asks for. Whether a
// step it names writes files is checked across the whole definition, by
// validateFileSteps.
func validateFiles(s *Step, at string, add func(string, ...any)) {
	for i, f := range s.Files {
		if f.Step != "" {
			// Files an earlier step produced. Nothing else may be set.
			if f.Connection != "" || f.Path != "" || f.Name != "" {
				add("%s: files[%d] names a step, so it must not also set connection, path or name", at, i)
			}
			continue
		}
		if f.Connection == "" || !strings.HasPrefix(f.Path, "/") || f.Name == "" || strings.ContainsAny(f.Name, `/\`) {
			add("%s: files[%d] needs either a step, or a connection, a path starting with a slash, and a plain name", at, i)
		}
	}
}

// validateWrites checks the limits and the path rules on what an ai step may
// write.
func validateWrites(s *Step, at string, add func(string, ...any)) {
	w := s.Writes
	if w == nil {
		return
	}
	if w.MaxFiles < 0 || w.MaxFiles > MaxWriteFiles {
		add("%s: writes.max_files must be between 1 and %d", at, MaxWriteFiles)
	}
	if w.MaxMegabytes < 0 || w.MaxMegabytes > MaxWriteMegabytes {
		add("%s: writes.max_megabytes must be between 1 and %d", at, MaxWriteMegabytes)
	}
	for name, rules := range map[string][]string{"only": w.Only, "never": w.Never} {
		validatePathRules(at, name, rules, add)
	}
}

// validatePathRules checks one list of path patterns, the one under
// writes.only or writes.never as name says.
func validatePathRules(at, name string, rules []string, add func(string, ...any)) {
	if len(rules) > MaxPathRules {
		add("%s: writes.%s lists more than %d paths", at, name, MaxPathRules)
	}
	for _, rule := range rules {
		if strings.TrimSpace(rule) == "" || strings.HasPrefix(rule, "!") || strings.HasPrefix(rule, "#") {
			add("%s: writes.%s: %q is not a path pattern, such as *_test.go or billing/", at, name, rule)
		}
	}
}

// validateShell checks the hosts an ai step's shell may reach.
func validateShell(s *Step, at string, add func(string, ...any)) {
	if s.Shell == nil {
		return
	}
	if len(s.Shell.Hosts) > MaxShellHosts {
		add("%s: shell.hosts lists more than %d hosts", at, MaxShellHosts)
	}
	for _, h := range s.Shell.Hosts {
		if !hostPattern.MatchString(h) {
			add("%s: shell.hosts: %q is not a host name, such as proxy.golang.org or *.githubusercontent.com", at, h)
		}
	}
}

// validateWorkspace checks how an ai step's working directory is prepared.
func validateWorkspace(s *Step, at string, opts ValidateOptions, add func(string, ...any)) {
	w := s.Workspace
	if w == nil {
		return
	}
	switch {
	case !handlerPattern.MatchString(w.Handler):
		add("%s: workspace.handler must name what prepares the directory, such as github.checkout", at)
	case opts.WorkspaceExists != nil && !opts.WorkspaceExists(w.Handler):
		add("%s: workspace.handler %q is not registered", at, w.Handler)
	}
	if len(s.Files) > 0 {
		add("%s: a step with a workspace cannot also list files; what it needs must be in the directory it is given", at)
	}
}

func validateDeterministic(s *Step, at string, opts ValidateOptions, add func(string, ...any)) {
	if s.Handler == "" {
		add("%s: a deterministic step must name a handler", at)
	} else if opts.HandlerExists != nil && !opts.HandlerExists(s.Handler) {
		add("%s: handler %q is not registered", at, s.Handler)
	}
	if s.Compensate != "" && opts.HandlerExists != nil && !opts.HandlerExists(s.Compensate) {
		add("%s: compensate handler %q is not registered", at, s.Compensate)
	}
	if opts.HandlerRules != nil {
		for _, problem := range opts.HandlerRules(s) {
			add("%s: %s", at, problem)
		}
	}
	forbid(s, at, add, "deterministic", fieldsExcept(KindFields[KindDeterministic]...))
}

func validateHuman(s *Step, at string, add func(string, ...any)) {
	if s.Assign == nil || (s.Assign.Role == "" && s.Assign.User == "") {
		add("%s: a human step must assign a role or a user", at)
	}
	if s.Assign != nil && s.Assign.Not != "" && s.Assign.Not != "run.requester" {
		add("%s: assign.not must be run.requester", at)
	}
	for j, e := range s.Escalate {
		if _, err := ParseDuration(e.After); err != nil {
			add("%s: escalate[%d].after: %v", at, j, err)
		}
		if e.Role == "" {
			add("%s: escalate[%d] must name a role", at, j)
		}
	}
	if len(s.Escalate) > 0 && s.Timeout == "" {
		add("%s: a human step with an escalation chain must also set a timeout", at)
	}
	forbid(s, at, add, "human", fieldsExcept(KindFields[KindHuman]...))
}

func validateExternal(s *Step, at string, add func(string, ...any)) {
	validateCall(s, at, add)
	if s.Resume != ResumeEvent && (s.Event != "" || s.When != "") {
		add("%s: event and when are only allowed with resume: event", at)
	}
	if s.Resume != "poll" && s.Poll != nil {
		add("%s: poll is only allowed with resume: poll", at)
	}
	switch s.Resume {
	case "callback":
		if s.Timeout == "" {
			add("%s: a step that waits for a callback must set a timeout", at)
		}
	case "poll":
		validatePoll(s, at, add)
	case ResumeEvent:
		validateEventWait(s, at, add)
	default:
		add("%s: resume must be callback, poll or event", at)
	}
	forbid(s, at, add, "external", fieldsExcept(KindFields[KindExternal]...))
}

// validateCall checks the request an external step makes, when it must make one.
func validateCall(s *Step, at string, add func(string, ...any)) {
	// A step that waits for an event need not call anyone first: the event
	// may be caused by an earlier step, or by a person.
	calls := s.Resume != ResumeEvent || s.Connection != "" || s.Call != nil
	if !calls {
		return
	}
	if s.Connection == "" {
		add("%s: an external step must name a connection", at)
	}
	if s.Call == nil || s.Call.Path == "" {
		add("%s: an external step must declare the call to make", at)
	} else if err := checkMapping(s.Call.Body); err != nil {
		add("%s: call.body: %v", at, err)
	} else if s.Call.Body != nil && s.Input != nil {
		add("%s: what is sent is said twice, as input and as call.body; keep one", at)
	}
}

// validatePoll checks an external step that repeats its call until a
// condition holds.
func validatePoll(s *Step, at string, add func(string, ...any)) {
	if s.Poll == nil || s.Poll.Until == "" {
		add("%s: resume: poll needs poll.until", at)
		return
	}
	if err := CheckExpression(s.Poll.Until); err != nil {
		add("%s: poll.until: %v", at, err)
	}
	if s.Poll.Every != "" {
		if _, err := ParseDuration(s.Poll.Every); err != nil {
			add("%s: poll.every: %v", at, err)
		}
	}
}

// validateEventWait checks an external step that waits for an event.
func validateEventWait(s *Step, at string, add func(string, ...any)) {
	if !eventPattern.MatchString(s.Event) {
		add("%s: resume: event needs event, the type to wait for: lower-case words joined by dots, such as order.placed", at)
	}
	// Without a rule, any event of the type would move every run waiting
	// for one. A step that really means that says when: "true".
	if s.When == "" {
		add("%s: resume: event needs when, which says which event is this run's", at)
	} else if err := CheckExpression(s.When); err != nil {
		add("%s: when: %v", at, err)
	}
	if s.Timeout == "" {
		add("%s: a step that waits for an event must set a timeout", at)
	}
}

// Hook tells an application about moments in a run. Weir posts to Path on
// Connection each time one of the named things happens.
type Hook struct {
	// On lists what to report: an exact name such as "run.succeeded", a
	// family such as "run.*", or "*" for everything.
	On []string `yaml:"on" json:"on"`
	// Connection is the named third party to tell.
	Connection string `yaml:"connection" json:"connection"`
	// Path is the path on that connection, starting with a slash.
	Path string `yaml:"path" json:"path"`
	// Secret, when set, is a reference to a shared secret (env:NAME or
	// file:name). Weir signs each hook with it, so that the receiver can
	// check the hook came from Weir.
	Secret string `yaml:"secret,omitempty" json:"secret,omitempty"`
}

var hookPattern = regexp.MustCompile(`^(\*|[a-z]+\.(\*|[a-z_]+))$`)

// Matches reports whether the hook wants to hear about an event of this type.
func (h Hook) Matches(eventType string) bool {
	for _, on := range h.On {
		if on == "*" || on == eventType {
			return true
		}
		if family, ok := strings.CutSuffix(on, ".*"); ok && strings.HasPrefix(eventType, family+".") {
			return true
		}
	}
	return false
}

// Trigger starts a run: when a matching event arrives, or on a schedule. It
// has an event or a schedule, never both.
type Trigger struct {
	// Event is the type of event to match, such as "treaty.uploaded".
	Event string `yaml:"event,omitempty" json:"event,omitempty"`
	// Schedule is a five-field cron expression, in UTC, such as
	// "0 7 * * 1-5" for seven in the morning on weekdays.
	Schedule string `yaml:"schedule,omitempty" json:"schedule,omitempty"`
	// When, if set, must be true for the event to start a run. It sees the
	// event as `event`.
	When string `yaml:"when,omitempty" json:"when,omitempty"`
	// Input builds the run's input from the event. Left out, the run's input
	// is the event's data. For a schedule, the event is {"type": "schedule",
	// "data": {"at": <when it was due>}}, and with no mapping the input is {}.
	Input map[string]any `yaml:"input,omitempty" json:"input,omitempty"`
}

var eventPattern = regexp.MustCompile(`^[a-z][a-z0-9]*([._-][a-z0-9]+)*$`)

// Workspace says how an agent's working directory is prepared before it
// runs. The agent may change anything in the directory, and the files it
// added, changed or deleted are kept as the step's files, within the limits
// in writes.
type Workspace struct {
	// Handler names the registered code that fills the directory. It is given
	// the step's input and With.
	Handler string `yaml:"handler" json:"handler"`
	// With holds fixed settings for the handler, such as which connection to use.
	With map[string]any `yaml:"with,omitempty" json:"with,omitempty"`
	// Discard says that nothing the agent changes is kept. It is for a step
	// that reads a directory and must leave no mark, such as an assessment.
	Discard bool `yaml:"discard,omitempty" json:"discard,omitempty"`
}

var handlerPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// Shell gives an agent a shell. It runs in a sandbox: it can write only in
// the step's working directory, and reach only the hosts listed.
type Shell struct {
	// Hosts are the only hosts the shell may connect to: a name, or a name
	// beginning "*." for every host under it. None means no network at all.
	Hosts []string `yaml:"hosts,omitempty" json:"hosts,omitempty"`
}

// MaxShellHosts is the most hosts a step's shell may list.
const MaxShellHosts = 50

var hostPattern = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// Writes says how much an agent may write. A zero limit means the default.
type Writes struct {
	// MaxFiles is the most files the agent may produce.
	MaxFiles int `yaml:"max_files,omitempty" json:"max_files,omitempty"`
	// MaxMegabytes is the most those files may add up to.
	MaxMegabytes int `yaml:"max_megabytes,omitempty" json:"max_megabytes,omitempty"`
	// Only, when set, lists the only paths the agent may change, in the form
	// a .gitignore uses. A step that may write tests and nothing else says so here.
	Only []string `yaml:"only,omitempty" json:"only,omitempty"`
	// Never lists paths the agent may not change, in the same form.
	Never []string `yaml:"never,omitempty" json:"never,omitempty"`
	// Protected says whether the paths in ProtectedPaths are off limits. It
	// is true unless a step sets it to false.
	Protected *bool `yaml:"protected,omitempty" json:"protected,omitempty"`
}

// ProtectedPaths may not be changed by an agent unless its step says
// otherwise, because changing them changes what runs later: a repository's
// own records, its automation, and the instructions other agents read.
var ProtectedPaths = []string{".git/", ".github/workflows/", ".claude/", "CLAUDE.md", "AGENTS.md"}

// MaxPathRules is the most patterns a step may list under only or never.
const MaxPathRules = 50

// Refuse reports the first of paths that the step may not change, and why.
// It returns "" when every path is allowed. A nil Writes still protects
// ProtectedPaths.
func (w *Writes) Refuse(paths []string) string {
	var only, never []string
	protect := true
	if w != nil {
		only, never = w.Only, w.Never
		protect = w.Protected == nil || *w.Protected
	}
	protected := ignore.CompileIgnoreLines(ProtectedPaths...)
	forbidden := ignore.CompileIgnoreLines(never...)
	allowed := ignore.CompileIgnoreLines(only...)
	for _, p := range paths {
		switch {
		case protect && protected.MatchesPath(p):
			return fmt.Sprintf("%s is protected: an agent may not change it unless its step sets writes.protected to false", p)
		case len(never) > 0 && forbidden.MatchesPath(p):
			return fmt.Sprintf("%s is a path this step may never change", p)
		case len(only) > 0 && !allowed.MatchesPath(p):
			return fmt.Sprintf("%s is not one of the paths this step may change", p)
		}
	}
	return ""
}

// Rules describes the path rules in words, for telling an agent. It returns
// "" when there are none beyond the protected paths.
func (w *Writes) Rules() string {
	var parts []string
	if w != nil && len(w.Only) > 0 {
		parts = append(parts, "You may change only paths matching: "+strings.Join(w.Only, ", ")+".")
	}
	if w != nil && len(w.Never) > 0 {
		parts = append(parts, "You must never change paths matching: "+strings.Join(w.Never, ", ")+".")
	}
	if w == nil || w.Protected == nil || *w.Protected {
		parts = append(parts, "You must never change: "+strings.Join(ProtectedPaths, ", ")+".")
	}
	return strings.Join(parts, " ")
}

// The limits on what an agent may write: the defaults, and the most a
// definition may ask for.
const (
	DefaultWriteFiles     = 20
	DefaultWriteMegabytes = 8
	MaxWriteFiles         = 200
	MaxWriteMegabytes     = 64
)

// Limits returns the limits in force: the number of files and their total size in bytes.
func (w *Writes) Limits() (files int, bytes int64) {
	files, mb := DefaultWriteFiles, DefaultWriteMegabytes
	if w != nil && w.MaxFiles > 0 {
		files = w.MaxFiles
	}
	if w != nil && w.MaxMegabytes > 0 {
		mb = w.MaxMegabytes
	}
	return files, int64(mb) << 20
}

// FileRef says which files to give an agent. It names either an earlier step,
// for the files that step produced, or a connection to fetch one document
// from. Path and Name may hold {{name}} placeholders, filled from the step's input.
type FileRef struct {
	// Step is another step of this workflow. The agent is given every file
	// that step produced, under the paths it was written at.
	Step string `yaml:"step,omitempty" json:"step,omitempty"`
	// Connection is the named third party to fetch from.
	Connection string `yaml:"connection,omitempty" json:"connection,omitempty"`
	// Path is the path on that connection, starting with a slash.
	Path string `yaml:"path,omitempty" json:"path,omitempty"`
	// Name is what the agent sees the file called.
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
}

// DecideProviders are the names a decide step may give as its provider.
var DecideProviders = []string{"jev", "gemini-decision", "claude", "codex"}

// kindFields maps each kind-specific field to whether a step has set it.
func kindFields(s *Step) map[string]bool {
	return map[string]bool{
		"template":   s.Template != "",
		"labels":     len(s.Labels) > 0,
		"confidence": s.Confidence != 0,
		"default":    s.Default != "",
		"provider":   s.Provider != "",
		"describe":   len(s.Describe) > 0,
		"prompt":     s.Prompt != "",
		"tier":       s.Tier != "",
		"tools":      s.Tools != nil,
		"files":      len(s.Files) > 0,
		"writes":     s.Writes != nil,
		"shell":      s.Shell != nil,
		"workspace":  s.Workspace != nil,
		"budget":     s.Budget != nil,
		"handler":    s.Handler != "",
		"assign":     s.Assign != nil,
		"escalate":   len(s.Escalate) > 0,
		"outcomes":   len(s.Outcomes) > 0,
		"connection": s.Connection != "",
		"call":       s.Call != nil,
		"resume":     s.Resume != "",
		"poll":       s.Poll != nil,
		"event":      s.Event != "",
		"when":       s.When != "",
	}
}

// fieldsExcept returns every kind-specific field name apart from those allowed.
func fieldsExcept(allowed ...string) []string {
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	var out []string
	for name := range kindFields(&Step{}) {
		if !ok[name] {
			out = append(out, name)
		}
	}
	return out
}

// forbid reports any field set on a step whose kind does not use it.
func forbid(s *Step, at string, add func(string, ...any), kind string, names []string) {
	set := kindFields(s)
	sort.Strings(names) // a stable order for error messages
	for _, name := range names {
		if set[name] {
			add("%s: %s is not a field of a %s step", at, name, kind)
		}
	}
}

// Unsupported lists parts of the definition that parse but that this engine
// does not act on yet, so a publisher is never led to believe they are in force.
func (d *Definition) Unsupported() []string {
	var out []string
	if d.Tiers != nil {
		out = append(out, "tiers")
	}
	// A step's budget.minutes is enforced by the worker. The run's is not.
	if d.Budget != nil && d.Budget.Minutes > 0 {
		out = append(out, "budget.minutes")
	}
	for _, s := range d.Steps {
		if s.Hooks != nil {
			out = append(out, "steps."+s.ID+".hooks")
		}
		if s.Sandbox != nil {
			out = append(out, "steps."+s.ID+".sandbox")
		}
		if s.Tools != nil && len(s.Tools.Approve) > 0 {
			out = append(out, "steps."+s.ID+".tools.approve")
		}
	}
	return out
}

// Step returns the step with the given id and its position.
func (d *Definition) Step(id string) (*Step, int) {
	for i := range d.Steps {
		if d.Steps[i].ID == id {
			return &d.Steps[i], i
		}
	}
	return nil, -1
}

// MaxAttempts is how many times a step may be tried. An ai step defaults to
// one, because every retry costs money.
func (s *Step) MaxAttempts() int {
	if s.Retry != nil && s.Retry.Attempts > 0 {
		return s.Retry.Attempts
	}
	return 1
}

// FailurePolicy is the step's on_failure, defaulting to block.
func (s *Step) FailurePolicy() string {
	if s.OnFailure == "" {
		return OnFailureBlock
	}
	return s.OnFailure
}

// HumanOutcomes is the set of outcomes a human step accepts.
func (s *Step) HumanOutcomes() []string {
	if len(s.Outcomes) > 0 {
		return s.Outcomes
	}
	return []string{"approved", "rejected"}
}

// TemplateRef splits a pinned reference such as "fix-incident@7".
func TemplateRef(ref string) (key string, version int, ok bool) {
	m := refPattern.FindStringSubmatch(ref)
	if m == nil {
		return "", 0, false
	}
	v, _ := strconv.Atoi(m[2])
	return m[1], v, true
}

// ParseDuration reads a duration such as 30s, 5m, 48h or 2d.
func ParseDuration(s string) (time.Duration, error) {
	if strings.HasSuffix(s, "d") {
		days, err := strconv.ParseFloat(strings.TrimSuffix(s, "d"), 64)
		if err != nil || days < 0 {
			return 0, fmt.Errorf("%q is not a duration", s)
		}
		return time.Duration(days * 24 * float64(time.Hour)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%q is not a duration (use forms such as 30s, 5m, 48h or 2d)", s)
	}
	return d, nil
}
