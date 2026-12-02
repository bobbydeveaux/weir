// Package worker claims steps from the engine and does the work: it calls
// handlers, runs models through a runner, and calls third parties.
package worker

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/internal/secrets"
	"github.com/bobbydeveaux/weir/runner"
	"github.com/bobbydeveaux/weir/spec"
)

// Call is what a deterministic handler receives.
type Call struct {
	// Input is the step's resolved input as JSON.
	Input json.RawMessage
	// IdempotencyKey is the same for every attempt at this step, so a handler
	// that has side effects can make a retry safe.
	IdempotencyKey string
	RunID          string
	Step           string
	// Tries is how many times the handler has answered "not yet" for this
	// step, and Waited is how long ago the first of those runs began. Both
	// are zero the first time.
	Tries  int
	Waited time.Duration
}

// Workspace is a request to prepare the directory an agent will work in.
type Workspace struct {
	Call
	// Dir is the directory to fill. It is new and empty.
	Dir string
	// With holds the fixed settings the step gave.
	With map[string]any
}

// Preparer is registered code that fills an agent's working directory. It
// runs on the worker, outside the agent's sandbox, immediately before the
// agent starts.
type Preparer func(ctx context.Context, w Workspace) (runner.Prepared, error)

// Handler is a piece of registered code that a deterministic step runs.
type Handler func(ctx context.Context, call Call) (json.RawMessage, error)

// permanent marks an error that retrying will not fix.
type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// notYetError is a handler's answer that its work is not ready.
type notYetError struct{ after time.Duration }

func (n notYetError) Error() string { return "not ready; to be run again in " + n.after.String() }

// NotYet is returned by a handler whose work is not ready. The step is run
// again after the delay, with the same input and idempotency key, and uses
// none of its attempts. The step's timeout is the limit on how long that
// goes on.
func NotYet(after time.Duration) error { return notYetError{after} }

// Permanent wraps an error to say that retrying will not help.
func Permanent(err error) error { return permanent{err} }

// Registry holds the handlers a worker can run.
type Registry struct {
	mu         sync.RWMutex
	handlers   map[string]Handler
	rules      map[string]func(*spec.Step) []string
	tools      map[string]Tool
	workspaces map[string]Preparer
	github     githubTokens

	// GitRemote says where git clones a repository from, given the API's
	// address. Nil means GitHub's own layout.
	GitRemote func(api, repo string) (string, error)

	// Secrets finds the value of a connection's secret when a call is made.
	// NewRegistry sets it to read this process's environment.
	Secrets *secrets.Resolver
}

// SecretStatus reports whether a workspace's secret can be found, and where
// it is read from. It never returns the value.
func (r *Registry) SecretStatus(workspace, ref string) (found bool, readFrom string) {
	resolver := r.Secrets
	if resolver == nil {
		resolver = secrets.FromEnv(nil)
	}
	readFrom, _ = resolver.Where(workspace, ref)
	_, err := resolver.Resolve(workspace, ref)
	return err == nil, readFrom
}

// ResolveSecret returns the value of a workspace's secret, for checking the
// signature on something a third party sent. The value must not be stored,
// logged or returned to a caller.
func (r *Registry) ResolveSecret(workspace, ref string) (string, error) {
	resolver := r.Secrets
	if resolver == nil {
		resolver = secrets.FromEnv(nil)
	}
	return resolver.Resolve(workspace, ref)
}

// sign adds a connection's credential to a request. If the secret cannot be
// found it returns an error, and the request must not be sent.
func (r *Registry) sign(req *http.Request, to engine.Endpoint) error {
	resolver := r.Secrets
	if resolver == nil {
		resolver = secrets.FromEnv(nil)
	}
	if err := resolver.Apply(req, to.Workspace, to.Auth); err != nil {
		return fmt.Errorf("connection %s: %w", to.Connection, err)
	}
	return nil
}

// NewRegistry returns a registry with the built-in handlers.
func NewRegistry() *Registry {
	r := &Registry{handlers: map[string]Handler{}, Secrets: secrets.FromEnv(nil)}
	r.Register("core.noop", func(context.Context, Call) (json.RawMessage, error) {
		return json.RawMessage(`{}`), nil
	})
	r.Register("core.echo", func(_ context.Context, c Call) (json.RawMessage, error) {
		return c.Input, nil
	})
	return r
}

// Register adds or replaces a handler.
func (r *Registry) Register(name string, h Handler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[name] = h
}

// RegisterWorkspace adds a way of preparing a working directory, under name.
func (r *Registry) RegisterWorkspace(name string, p Preparer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.workspaces == nil {
		r.workspaces = map[string]Preparer{}
	}
	r.workspaces[name] = p
}

// WorkspaceExists reports whether a way of preparing a working directory is registered.
func (r *Registry) WorkspaceExists(name string) bool {
	_, ok := r.workspace(name)
	return ok
}

func (r *Registry) workspace(name string) (Preparer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.workspaces[name]
	return p, ok
}

// HandlerNames lists the registered handlers, in order.
func (r *Registry) HandlerNames() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.handlers))
	for name := range r.handlers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Exists reports whether a handler is registered. It is what the engine uses
// to refuse a definition that names a handler nobody can run.
func (r *Registry) Exists(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.handlers[name]
	return ok
}

// RegisterRules adds a check that a handler makes of a step that names it,
// when a definition is published. It returns what is wrong, in words that
// read after the step's name.
func (r *Registry) RegisterRules(name string, check func(*spec.Step) []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rules == nil {
		r.rules = map[string]func(*spec.Step) []string{}
	}
	r.rules[name] = check
}

// Rules returns what a step's handler says is wrong with it. It is what the
// engine uses to refuse a definition whose step could never work.
func (r *Registry) Rules(s *spec.Step) []string {
	r.mu.RLock()
	check := r.rules[s.Handler]
	r.mu.RUnlock()
	if check == nil {
		return nil
	}
	return check(s)
}

func (r *Registry) get(name string) (Handler, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h, ok := r.handlers[name]
	return h, ok
}

// Worker claims and runs steps.
type Worker struct {
	Engine   *engine.Engine
	Runner   runner.Runner
	Handlers *Registry

	// ID names this worker in the audit record.
	ID string
	// Lease is how long the worker holds an attempt between heartbeats.
	Lease time.Duration
	// Idle is how long to wait when there is nothing to do.
	Idle time.Duration
	// CallbackURL is the public address of the callback endpoint, passed to
	// third parties so they know where to return a token.
	CallbackURL string
	// HTTP makes the calls for external steps.
	HTTP *http.Client
	// PollEvery is the default delay between polls of an external step.
	PollEvery time.Duration
	// Launcher, when set, runs every ai step's agent in a container of its
	// own instead of beside this worker.
	Launcher Launcher
	// AgentURL is Weir's address as an agent's container reaches it. Empty
	// means ToolURL.
	AgentURL string
	// Model chooses the model for a step from its tier and the model its
	// template asks for, when an agent runs in a container. Nil leaves the
	// template's model as it is.
	Model func(tier, model string) string
	// ToolURL is where an agent's tool calls are sent: the address of Weir's
	// own API as the agent's machine sees it. Empty means CallbackURL.
	ToolURL string
	// Concurrency is how many steps Run runs at once. Zero means one. Most
	// of an ai step's time is spent waiting on a model, so one process can
	// hold many at once.
	Concurrency int
}

func (w *Worker) toolURL() string {
	if w.ToolURL != "" {
		return w.ToolURL
	}
	return w.CallbackURL
}

// kinds a worker executes. A human step never reaches a worker.
var kinds = []string{spec.KindDecide, spec.KindAI, spec.KindDeterministic, spec.KindExternal}

func (w *Worker) defaults() {
	if w.ID == "" {
		w.ID = "worker"
	}
	if w.Lease == 0 {
		w.Lease = 30 * time.Second
	}
	if w.Idle == 0 {
		w.Idle = 250 * time.Millisecond
	}
	if w.HTTP == nil {
		// Calls may carry a credential, so a redirect to another host is not followed.
		w.HTTP = &http.Client{Timeout: 30 * time.Second, CheckRedirect: secrets.SameHost}
	}
	if w.PollEvery == 0 {
		w.PollEvery = 5 * time.Second
	}
	if w.Concurrency < 1 {
		w.Concurrency = 1
	}
}

// sweepEvery is how often Run sweeps, busy or not.
const sweepEvery = time.Second

// Run claims and runs steps until ctx is cancelled, sweeping as it goes. It
// runs up to Concurrency steps at once, each in its own goroutine with its own
// heartbeat, and claims a step only when it has a slot free, so that it never
// holds a step it cannot start. When a step returns an error, Run stops
// claiming, lets the steps it holds finish, and returns the first error.
func (w *Worker) Run(ctx context.Context) error {
	w.defaults()
	// Hooks are sent from their own loop, so that an application hears about
	// a run promptly even while this worker is busy with a long step.
	go w.keepDeliveringHooks(ctx)

	steps := &held{w: w, slots: make(chan struct{}, w.Concurrency), failed: make(chan error, 1)}
	var first error
	lastSweep := time.Time{}
	for ctx.Err() == nil && first == nil {
		if time.Since(lastSweep) >= sweepEvery {
			if _, err := w.Engine.Sweep(ctx); err != nil && ctx.Err() == nil {
				first = fmt.Errorf("sweep: %w", err)
				break
			}
			lastSweep = time.Now()
		}
		first = steps.startNext(ctx, lastSweep.Add(sweepEvery))
	}
	// The steps already held are left to finish, not cancelled: each may have
	// spent money on a model, and a cancelled one would only be run again.
	steps.running.Wait()
	if first == nil {
		select {
		case first = <-steps.failed:
		default:
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	return first
}

// keepDeliveringHooks sends the hooks that are due, twice a second, until ctx
// is cancelled.
func (w *Worker) keepDeliveringHooks(ctx context.Context) {
	for ctx.Err() == nil {
		if _, err := w.DeliverHooks(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "weir: delivering hooks: %v\n", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// held is the steps one call of Run holds: a slot for each it may run at
// once, and the first error any of them returned.
type held struct {
	w       *Worker
	slots   chan struct{}
	failed  chan error
	running sync.WaitGroup
}

// startNext claims one step and starts it in a goroutine of its own, once a
// slot is free. It returns early, having started nothing, when sweepDue
// comes, when ctx is cancelled or when nothing is ready. The error it returns
// is the one Run is to stop with: a step's, or the claim's.
func (h *held) startNext(ctx context.Context, sweepDue time.Time) error {
	free, err := h.slot(ctx, sweepDue)
	if !free {
		return err
	}
	work, err := h.w.claim(ctx)
	if err != nil {
		<-h.slots
		if ctx.Err() == nil {
			return err
		}
		return nil
	}
	if work == nil {
		<-h.slots
		select {
		case err := <-h.failed:
			return err
		case <-ctx.Done():
		case <-time.After(h.w.Idle):
		}
		return nil
	}
	h.running.Add(1)
	go func() {
		defer h.running.Done()
		defer func() { <-h.slots }()
		if err := h.w.run(ctx, work); err != nil && ctx.Err() == nil {
			select {
			case h.failed <- err:
			default: // an earlier error is already being returned
			}
		}
	}()
	return nil
}

// slot takes a slot and reports whether it did. It does not when a step has
// failed, whose error it returns, when ctx is cancelled, or when sweepDue
// comes first.
func (h *held) slot(ctx context.Context, sweepDue time.Time) (bool, error) {
	// Wait for a slot, but not for longer than the next sweep is due:
	// a worker whose slots are all busy still sweeps.
	select {
	case h.slots <- struct{}{}:
	case err := <-h.failed:
		return false, err
	case <-ctx.Done():
		return false, nil
	case <-time.After(time.Until(sweepDue)):
		return false, nil
	}
	select {
	case err := <-h.failed: // a step failed while this one waited for its slot
		<-h.slots
		return false, err
	default:
	}
	return true, nil
}

// DeliverHooks sends every hook that is due and returns how many arrived.
func (w *Worker) DeliverHooks(ctx context.Context) (int, error) {
	w.defaults()
	return w.Engine.DeliverHooks(ctx, func(ctx context.Context, d engine.HookDelivery) error {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(d.Body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Weir-Hook-Id", d.ID)
		req.Header.Set("Idempotency-Key", d.ID)
		if err := w.Handlers.sign(req, d.To); err != nil {
			return err // not sent; tried again later, once the secret is there
		}
		if d.Secret != "" {
			// Never sent unsigned when a signature was asked for.
			secret, err := w.Handlers.ResolveSecret(d.To.Workspace, d.Secret)
			if err != nil {
				return fmt.Errorf("the hook could not be signed: %w", err)
			}
			at := strconv.FormatInt(time.Now().Unix(), 10)
			req.Header.Set("Weir-Timestamp", at)
			req.Header.Set("Weir-Signature", "sha256="+SignHook(secret, at, d.Body))
		}
		resp, err := w.HTTP.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("the receiver returned %d", resp.StatusCode)
		}
		return nil
	})
}

// SignHook returns the signature Weir puts on a hook: the HMAC-SHA256, as
// hex, of the timestamp, a full stop, and the body, under the shared secret.
// The timestamp is signed with the body so that a receiver can refuse a hook
// that is old, and nobody can change the time without the secret.
func SignHook(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// RunOnce claims one step and runs it. It reports whether there was a step to run.
func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	w.defaults()
	work, err := w.claim(ctx)
	if err != nil || work == nil {
		return false, err
	}
	return true, w.run(ctx, work)
}

// claim takes one step of the kinds a worker runs, or nil when none is ready.
func (w *Worker) claim(ctx context.Context) (*engine.Work, error) {
	work, err := w.Engine.Claim(ctx, kinds, w.ID, w.Lease)
	if err != nil {
		return nil, fmt.Errorf("claim: %w", err)
	}
	return work, nil
}

// run does one claimed step, keeping its lease alive until it ends.
func (w *Worker) run(ctx context.Context, work *engine.Work) error {
	beat, stop := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tick := time.NewTicker(w.Lease / 3)
		defer tick.Stop()
		for {
			select {
			case <-beat.Done():
				return
			case <-tick.C:
				_ = w.Engine.Heartbeat(beat, work.Token, w.Lease)
			}
		}
	}()

	stepCtx := ctx
	cancel := func() {}
	if work.Step.Timeout != "" && work.Step.Kind != spec.KindExternal {
		if d, err := spec.ParseDuration(work.Step.Timeout); err == nil {
			stepCtx, cancel = context.WithTimeout(ctx, d)
		}
	}
	err := w.execute(stepCtx, work)
	cancel()
	stop()
	wg.Wait()

	// A stale token means the attempt was taken away, for example because the
	// lease ran out. The engine has already dealt with it.
	if errors.Is(err, engine.ErrStaleToken) {
		return nil
	}
	return err
}

func (w *Worker) execute(ctx context.Context, work *engine.Work) error {
	switch work.Step.Kind {
	case spec.KindDeterministic:
		return w.deterministic(ctx, work)
	case spec.KindDecide:
		return w.decide(ctx, work)
	case spec.KindAI:
		return w.ai(ctx, work)
	case spec.KindExternal:
		return w.external(ctx, work)
	}
	return w.Engine.Fail(ctx, work.Token, engine.Failure{Type: "kind_unsupported", Message: "no worker runs " + work.Step.Kind + " steps", Actor: w.ID})
}

func (w *Worker) deterministic(ctx context.Context, work *engine.Work) error {
	h, ok := w.Handlers.get(work.Step.Handler)
	if !ok {
		return w.Engine.Fail(ctx, work.Token, engine.Failure{
			Type:    "handler_missing",
			Message: "handler " + work.Step.Handler + " is not registered on this worker", Actor: w.ID,
		})
	}
	out, err := h(ctx, Call{
		Input: work.Input, IdempotencyKey: work.IdempotencyKey, RunID: work.RunID, Step: work.Step.ID,
		Tries: work.Deferred, Waited: work.Waited,
	})
	var wait notYetError
	if errors.As(err, &wait) {
		return w.Engine.Defer(ctx, work.Token, wait.after)
	}
	if err != nil {
		var perm permanent
		return w.Engine.Fail(context.WithoutCancel(ctx), work.Token, engine.Failure{
			Type: "handler_failed", Message: err.Error(),
			Retryable: !errors.As(err, &perm), Actor: w.ID,
		})
	}
	return w.Engine.Complete(ctx, work.Token, engine.Result{Output: out, Actor: w.ID})
}

func (w *Worker) decide(ctx context.Context, work *engine.Work) error {
	st := work.Step
	system, prompt := render(work.Template, work.Input)
	res, err := w.Runner.Decide(ctx, runner.DecideRequest{Step: st.ID, System: system, Prompt: prompt, Labels: st.Labels, Tier: st.Tier, Provider: st.Provider, Describe: st.Describe})
	call := w.call(work, st.Template, system, prompt, fmt.Sprintf("%s (confidence %.2f)", res.Label, res.Confidence), res.Usage, err)

	// A decide step never fails for want of an answer: anything short of a
	// confident, valid label becomes the declared default.
	threshold := st.Confidence
	label, confident, reason := res.Label, true, ""
	switch {
	case err != nil:
		label, confident, reason = st.Default, false, "the classifier failed: "+err.Error()
	case !slices.Contains(st.Labels, res.Label):
		label, confident, reason = st.Default, false, fmt.Sprintf("the classifier answered %q, which is not a label", res.Label)
	case res.Confidence < threshold:
		label, confident, reason = st.Default, false, fmt.Sprintf("confidence %.2f is below %.2f", res.Confidence, threshold)
	}
	out, _ := json.Marshal(map[string]any{"label": label, "confidence": res.Confidence, "confident": confident, "reason": reason})
	return w.Engine.Complete(context.WithoutCancel(ctx), work.Token, engine.Result{Output: out, Label: label, Actor: w.ID, Calls: []engine.AICall{call}})
}

func (w *Worker) ai(ctx context.Context, work *engine.Work) error {
	st := work.Step
	system, prompt := render(work.Template, work.Input)
	req := runner.RunRequest{Step: st.ID, System: system, Prompt: prompt, Tier: st.Tier}
	if work.Template != nil {
		req.Model, req.Effort = work.Template.Model, work.Template.Effort
	}
	if st.Output != nil {
		req.Schema, _ = json.Marshal(st.Output.Schema)
	}
	// A budget is a limit on the money, so it is settled before any is spent:
	// the call may spend what the step and the run have left, and no more.
	allowed, limited, of := allowance(work)
	if limited && allowed < cent {
		return w.Engine.Fail(context.WithoutCancel(ctx), work.Token, engine.Failure{
			Type:    "budget_exceeded",
			Message: "no model call was made: nothing is left of " + of, Actor: w.ID,
		})
	}
	if limited {
		req.BudgetUSD = allowed
	}
	if st.Budget != nil && st.Budget.Minutes > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(st.Budget.Minutes*float64(time.Minute)))
		defer cancel()
	}
	if refused := w.equip(ctx, work, &req); refused != nil {
		return w.Engine.Fail(context.WithoutCancel(ctx), work.Token, *refused)
	}
	// With a launcher, the agent runs in a container of its own. Without
	// one, it runs beside this worker.
	var res runner.RunResult
	var err error
	if w.Launcher != nil {
		res, err = w.isolated(ctx, work, req)
	} else {
		res, err = w.Runner.Run(ctx, req)
	}
	response := res.Transcript
	if response == "" {
		response = string(res.Output)
	}
	call := w.call(work, st.Prompt, system, prompt, response, res.Usage, err)
	done := context.WithoutCancel(ctx)
	if failure := w.runFailure(err, res, allowed, limited, of); failure != nil {
		return w.Engine.Fail(done, work.Token, *failure, call)
	}
	return w.keep(done, work, res, call)
}

// equip adds to an ai step's request what the step gives its agent: its
// tools, its files, a shell, a working directory and the limits on what it
// may change. It returns the failure to record when something the step needs
// cannot be had, and nil otherwise.
func (w *Worker) equip(ctx context.Context, work *engine.Work, req *runner.RunRequest) *engine.Failure {
	st := work.Step
	if st.Tools != nil {
		// The agent is told about only the tools this step lists, and reaches
		// them only through Weir, presenting this attempt's token.
		names := append(append([]string{}, st.Tools.Read...), st.Tools.Write...)
		req.Tools = DescribeFor(ctx, w.Engine, w.Handlers, work.RunID, names...)
		req.ToolURL, req.ToolToken = strings.TrimRight(w.toolURL(), "/"), work.Token
	}
	for _, ref := range st.Files {
		files, err := w.files(ctx, work, ref)
		if err != nil {
			return &engine.Failure{
				Type:    "file_unavailable",
				Message: err.Error(), Retryable: true, Actor: w.ID,
			}
		}
		req.Files = append(req.Files, files...)
	}
	if st.Shell != nil {
		req.Shell = &runner.Shell{Hosts: st.Shell.Hosts}
	}
	if ws := st.Workspace; ws != nil {
		prepare, ok := w.Handlers.workspace(ws.Handler)
		if !ok {
			return &engine.Failure{
				Type:    "workspace_unavailable",
				Message: fmt.Sprintf("nothing is registered on this worker to prepare a directory as %q", ws.Handler), Actor: w.ID,
			}
		}
		call := Call{Input: work.Input, IdempotencyKey: work.IdempotencyKey, RunID: work.RunID, Step: st.ID}
		req.Workspace = &runner.Workspace{Prepare: func(ctx context.Context, dir string) (runner.Prepared, error) {
			return prepare(ctx, Workspace{Call: call, Dir: dir, With: ws.With})
		}, Discard: ws.Discard}
	}
	if st.Writes != nil || st.Workspace != nil {
		// The agent is told which paths are off limits. That is a courtesy:
		// what it changed is checked afterwards, whatever it was told.
		if rules := st.Writes.Rules(); rules != "" {
			req.System = strings.TrimSpace(req.System + "\n\n" + rules)
		}
		// A step with a workspace always has limits on what it may change.
		limit := runner.WriteLimit{}
		limit.MaxFiles, limit.MaxBytes = st.Writes.Limits()
		req.Writes = &limit
	}
	return nil
}

// runFailure says how an ai step failed, given what its model call returned
// and what it was allowed to spend, or nil when the call is to be kept.
func (w *Worker) runFailure(err error, res runner.RunResult, allowed float64, limited bool, of string) *engine.Failure {
	if errors.Is(err, runner.ErrNoShell) {
		// Trying again cannot help: the server has to be set up differently.
		return &engine.Failure{Type: "shell_unavailable", Message: err.Error(), Actor: w.ID}
	}
	if errors.Is(err, runner.ErrNoBudget) {
		// The same: the provider needs prices before it can hold a step to a budget.
		return &engine.Failure{Type: "budget_unenforceable", Message: err.Error(), Actor: w.ID}
	}
	if err != nil && (errors.Is(err, runner.ErrBudget) || limited && res.Usage.CostUSD >= allowed-cent) {
		// The call was stopped at its limit, or failed having spent all it
		// was allowed. Another attempt would have nothing left to spend.
		return &engine.Failure{
			Type: "budget_exceeded",
			Message: fmt.Sprintf("the call failed after spending $%.2f of the $%.2f it was allowed by %s: %s",
				res.Usage.CostUSD, allowed, of, err),
			Actor: w.ID, CostUSD: res.Usage.CostUSD,
		}
	}
	if err != nil {
		return &engine.Failure{
			Type: "runner_failed", Message: err.Error(),
			Retryable: true, Actor: w.ID, CostUSD: res.Usage.CostUSD,
		}
	}
	if limited && res.Usage.CostUSD > allowed {
		// A runner that cannot stop itself is caught here, after the money has gone.
		return &engine.Failure{
			Type:    "budget_exceeded",
			Message: fmt.Sprintf("the call spent $%.2f, and was allowed $%.2f by %s", res.Usage.CostUSD, allowed, of),
			Actor:   w.ID, CostUSD: res.Usage.CostUSD,
		}
	}
	return nil
}

// keep completes an ai step whose model call succeeded, keeping the files its
// agent wrote. Ctx must be one that the step's own timeout does not cancel.
func (w *Worker) keep(ctx context.Context, work *engine.Work, res runner.RunResult, call engine.AICall) error {
	// What the agent wrote is kept before the step completes, and recorded as
	// part of completing it. If the step does not complete, it is dropped.
	produced := make([]engine.NewFile, 0, len(res.Files))
	paths := make([]string, 0, len(res.Files))
	for _, f := range res.Files {
		produced = append(produced, engine.NewFile{Path: f.Name, Data: f.Data, Deleted: f.Deleted})
		paths = append(paths, f.Name)
	}
	// One change to a path the step may not touch, and nothing is kept.
	if why := work.Step.Writes.Refuse(paths); why != "" {
		return w.Engine.Fail(ctx, work.Token, engine.Failure{
			Type: "path_forbidden", Message: why,
			Retryable: true, Actor: w.ID, CostUSD: res.Usage.CostUSD,
		}, call)
	}
	kept, err := w.Engine.KeepFiles(ctx, work.RunID, produced)
	if err != nil {
		return w.Engine.Fail(ctx, work.Token, engine.Failure{
			Type: "files_not_kept", Message: err.Error(),
			Retryable: true, Actor: w.ID, CostUSD: res.Usage.CostUSD,
		}, call)
	}
	err = w.Engine.Complete(ctx, work.Token, engine.Result{Output: res.Output, Actor: w.ID, Calls: []engine.AICall{call}, Files: kept})
	if err != nil {
		w.Engine.DropFiles(ctx, kept)
	}
	return err
}

// cent is the smallest amount a call can be held to: a runner is told its
// limit in dollars and cents. It is also the rounding allowed when asking
// whether a call that failed had spent all it was allowed.
const cent = 0.01

// allowance is the most one model call of this attempt may spend: what the
// step's budget has left after its earlier attempts, or what the run has
// left, whichever is less. Limited is false when neither has a budget, and
// of names the budget that set the figure, for a person to read.
func allowance(work *engine.Work) (usd float64, limited bool, of string) {
	if b := work.Step.Budget; b != nil && b.USD > 0 {
		usd, limited = b.USD-work.StepSpentUSD, true
		of = fmt.Sprintf("the step's budget of $%.2f", b.USD)
		if work.StepSpentUSD > 0 {
			of += fmt.Sprintf(" (its earlier attempts spent $%.2f)", work.StepSpentUSD)
		}
	}
	if left := work.RunLeftUSD; left != nil && (!limited || *left < usd) {
		usd, limited, of = *left, true, "the run's budget"
	}
	return usd, limited, of
}

// files gathers what one entry of a step's files gives its agent: every file
// an earlier step produced, or one document fetched from a connection.
func (w *Worker) files(ctx context.Context, work *engine.Work, ref spec.FileRef) ([]runner.File, error) {
	if ref.Step == "" {
		file, err := w.fetch(ctx, work, ref)
		return []runner.File{file}, err
	}
	produced, err := w.Engine.StepFiles(ctx, work.RunID, ref.Step)
	if err != nil {
		return nil, fmt.Errorf("files of step %s: %w", ref.Step, err)
	}
	out := make([]runner.File, 0, len(produced))
	for _, f := range produced {
		if !f.Deleted { // a later agent is given what exists, not what was removed
			out = append(out, runner.File{Name: f.Path, Data: f.Data})
		}
	}
	return out, nil
}

// call builds the audit record for one model call.
func (w *Worker) call(work *engine.Work, ref, system, prompt, response string, u runner.Usage, err error) engine.AICall {
	key, version, _ := spec.TemplateRef(ref)
	sum := sha256.Sum256([]byte(system + "\n" + prompt))
	c := engine.AICall{
		Runner: w.Runner.Name(), Provider: u.Provider, Model: u.Model, TemplateKey: key, TemplateVersion: version,
		PromptHash: hex.EncodeToString(sum[:]), TokensIn: u.TokensIn, TokensOut: u.TokensOut,
		CostUSD: u.CostUSD, CostEstimated: u.CostEstimated, Duration: u.Duration,
		Prompt: strings.TrimSpace("SYSTEM:\n" + system + "\n\nUSER:\n" + prompt), Response: response,
	}
	if c.Provider == "" {
		c.Provider = "unknown"
	}
	if c.Model == "" {
		c.Model = "unknown"
	}
	if err != nil {
		c.Error = err.Error()
	}
	return c
}

func (w *Worker) external(ctx context.Context, work *engine.Work) error {
	st := work.Step
	if st.Call == nil {
		// Nothing to call: the step only waits for an event.
		return w.Engine.Park(ctx, work.Token)
	}
	method := st.Call.Method
	if method == "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(work.Connection.URL, "/")+st.Call.Path, bytes.NewReader(work.Input))
	if err != nil {
		return w.Engine.Fail(ctx, work.Token, engine.Failure{Type: "call_invalid", Message: err.Error(), Actor: w.ID})
	}
	// Without its credential the call is not made at all. Trying again will
	// not help until someone sets the secret, so the run stops for a person.
	if err := w.Handlers.sign(req, work.Connection); err != nil {
		return w.Engine.Fail(ctx, work.Token, engine.Failure{Type: "secret_unavailable", Message: err.Error(), Actor: w.ID})
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", work.IdempotencyKey)
	if st.Resume == "callback" {
		req.Header.Set("Weir-Callback-Token", work.Token)
		req.Header.Set("Weir-Callback-URL", strings.TrimRight(w.CallbackURL, "/")+"/v1/callbacks/"+work.Token)
	}
	resp, err := w.HTTP.Do(req)
	if err != nil {
		return w.Engine.Fail(context.WithoutCancel(ctx), work.Token, engine.Failure{Type: "call_failed", Message: err.Error(), Retryable: true, Actor: w.ID})
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return w.Engine.Fail(ctx, work.Token, engine.Failure{
			Type:      "call_failed",
			Message:   fmt.Sprintf("%s %s returned %d%s", method, st.Call.Path, resp.StatusCode, reason(body)),
			Retryable: resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests, Actor: w.ID,
		})
	}

	if st.Resume == "callback" || st.Resume == spec.ResumeEvent {
		// The step now waits for the third party to return the token, or for
		// the event it names. If the token has already come back, it is stale
		// and there is nothing left to do.
		return w.Engine.Park(ctx, work.Token)
	}

	return w.poll(ctx, work, body)
}

// poll decides what becomes of an external step that polls, from the reply
// to its call: the step completes when the reply is the one it waits for,
// and is otherwise run again after its delay.
func (w *Worker) poll(ctx context.Context, work *engine.Work, body []byte) error {
	st := work.Step
	var response any
	if err := json.Unmarshal(body, &response); err != nil {
		return w.Engine.Fail(ctx, work.Token, engine.Failure{Type: "response_invalid", Message: "the reply was not JSON", Retryable: true, Actor: w.ID})
	}
	done, err := spec.EvalBool(st.Poll.Until, spec.Scope{Response: response})
	if err != nil {
		return w.Engine.Fail(ctx, work.Token, engine.Failure{Type: "expression_failed", Message: err.Error(), Actor: w.ID})
	}
	if done {
		return w.Engine.Complete(ctx, work.Token, engine.Result{Output: body, Actor: "connection:" + st.Connection})
	}
	every := w.PollEvery
	if st.Poll.Every != "" {
		if d, err := spec.ParseDuration(st.Poll.Every); err == nil {
			every = d
		}
	}
	return w.Engine.Defer(ctx, work.Token, every)
}

// maxFile is the largest document fetched for an agent.
const maxFile = 20 << 20

// fetch downloads one document an ai step lists, from the named connection.
func (w *Worker) fetch(ctx context.Context, work *engine.Work, ref spec.FileRef) (runner.File, error) {
	fill := filler(work.Input)
	name, path := fill(ref.Name), fill(ref.Path)
	to, err := w.Engine.Endpoint(ctx, work.RunID, ref.Connection)
	if err != nil {
		return runner.File{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(to.URL, "/")+path, nil)
	if err != nil {
		return runner.File{}, err
	}
	if err := w.Handlers.sign(req, to); err != nil {
		return runner.File{}, err
	}
	client := w.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return runner.File{}, fmt.Errorf("fetch %s: %w", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return runner.File{}, fmt.Errorf("fetch %s: %s returned %d", name, ref.Connection, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
	if err != nil {
		return runner.File{}, fmt.Errorf("fetch %s: %w", name, err)
	}
	if len(data) > maxFile {
		return runner.File{}, fmt.Errorf("%s is larger than %d MB", name, maxFile>>20)
	}
	return runner.File{Name: name, Data: data}, nil
}

// filler returns a function that fills {{name}} placeholders from a step's
// input. {{input}} stands for the whole input as JSON.
func filler(input json.RawMessage) func(string) string {
	values := map[string]any{}
	_ = json.Unmarshal(input, &values)
	return func(s string) string {
		s = strings.ReplaceAll(s, "{{input}}", string(input))
		for k, v := range values {
			text, ok := v.(string)
			if !ok {
				raw, _ := json.Marshal(v)
				text = string(raw)
			}
			s = strings.ReplaceAll(s, "{{"+k+"}}", text)
		}
		return s
	}
}

// render fills a template's placeholders from the step's input.
func render(t *engine.Template, input json.RawMessage) (system, prompt string) {
	if t == nil {
		return "", string(input)
	}
	fill := filler(input)
	return fill(t.System), fill(t.User)
}

// reason picks out why a third party refused a call, when its reply says, so
// that the person looking at a failed step is not left with a bare status code.
func reason(body []byte) string {
	var reply struct {
		Error   string `json:"error"`
		Detail  string `json:"detail"`
		Message string `json:"message"`
	}
	text := ""
	if json.Unmarshal(body, &reply) == nil {
		for _, candidate := range []string{reply.Error, reply.Detail, reply.Message} {
			if candidate != "" {
				text = candidate
				break
			}
		}
	}
	if text == "" {
		return ""
	}
	if len(text) > 300 {
		text = text[:300] + "…"
	}
	return ": " + text
}
