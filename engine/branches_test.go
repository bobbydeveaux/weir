package engine_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bobbydeveaux/weir/engine"
)

// The tests here each reach one way out of a function that nothing else
// reaches: a hook given up on, a step whose connection has gone, a rule that
// cannot be worked out, a worker lost once too often, and a schedule whose
// run cannot start.

func TestAHookIsGivenUpOnAfterItsLastTry(t *testing.T) {
	h := newHarness(t)
	if err := h.eng.PutConnection(h.ctx, "app", "http://app.test", engine.Auth{}); err != nil {
		t.Fatal(err)
	}
	h.publish(`
weir: "0.1"
namespace: test
name: hooked
hooks:
  - on: [run.started]
    connection: app
    path: /hooks
steps:
  - id: wait
    kind: human
    assign: { role: lead }
`)
	h.start("hooked", "alice", `{}`)

	// The hook has failed seven times already, and is due again.
	tag, err := h.pool.Exec(h.ctx, `UPDATE outbox SET attempts = 7, next_at = now()`)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("outbox rows = %d, %v; want the one hook", tag.RowsAffected(), err)
	}
	sends := 0
	delivered, err := h.eng.DeliverHooks(h.ctx, func(context.Context, engine.HookDelivery) error {
		sends++
		return errors.New("the application is down")
	})
	if err != nil || delivered != 0 || sends != 1 {
		t.Fatalf("DeliverHooks = %d, %v after %d sends; want none delivered after one send", delivered, err, sends)
	}

	var failed bool
	var attempts int
	var lastError string
	if err := h.pool.QueryRow(h.ctx, `SELECT failed_at IS NOT NULL, attempts, COALESCE(last_error, '') FROM outbox`).
		Scan(&failed, &attempts, &lastError); err != nil {
		t.Fatal(err)
	}
	if !failed || attempts != 8 || lastError != "the application is down" {
		t.Errorf("the hook: failed = %t, attempts = %d, last error = %q; want it given up on at 8 with the send's error",
			failed, attempts, lastError)
	}

	// It is not tried again.
	if _, err := h.pool.Exec(h.ctx, `UPDATE outbox SET next_at = now()`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.eng.DeliverHooks(h.ctx, func(context.Context, engine.HookDelivery) error {
		sends++
		return nil
	}); err != nil || sends != 1 {
		t.Errorf("a hook that was given up on was sent again (%d sends, %v)", sends, err)
	}
}

func TestAStepWhoseConnectionHasGoneFailsWithoutAnAttempt(t *testing.T) {
	h := newHarness(t)
	if err := h.eng.PutConnection(h.ctx, "detector", "http://detector.test", engine.Auth{}); err != nil {
		t.Fatal(err)
	}
	h.publish(`
weir: "0.1"
namespace: test
name: calls
steps:
  - id: verify
    kind: external
    connection: detector
    call: { path: /verify }
    resume: callback
    timeout: 1h
`)
	if _, err := h.pool.Exec(h.ctx, `DELETE FROM connections WHERE name = 'detector'`); err != nil {
		t.Fatal(err)
	}
	id := h.start("calls", "alice", `{}`)

	work, err := h.eng.Claim(h.ctx, []string{"external"}, "test-worker", time.Second)
	if err != nil || work != nil {
		t.Fatalf("Claim = %+v, %v; want no work and no error", work, err)
	}
	s := step(h.run(id), "verify")
	if s == nil || s.Status != "failed" || errorType(s.Error) != "reference_missing" || s.Attempts != 0 {
		t.Fatalf("verify = %+v, want it failed with reference_missing and no attempt", s)
	}
	var attempts int
	if err := h.pool.QueryRow(h.ctx, `SELECT COUNT(*) FROM attempts`).Scan(&attempts); err != nil || attempts != 0 {
		t.Errorf("attempts = %d, %v; want none", attempts, err)
	}
}

func TestAnEventWhoseRuleCannotBeWorkedOutLeavesTheStepWaiting(t *testing.T) {
	h := newHarness(t)
	h.publish(`
weir: "0.1"
namespace: test
name: strict
steps:
  - id: merged
    kind: external
    resume: event
    event: github.pull_request
    when: event.data.pull.number == input.number
    timeout: 1h
`)
	id := h.start("strict", "alice", `{"number": 1}`)
	h.settle()
	wantStatus(t, h.run(id), "waiting")

	// The event has no "pull", so the rule cannot be true or false.
	out := h.emit("github.pull_request", "d-1", pullRequest("closed", 1, true))
	if len(out.Resumed) != 1 || out.Resumed[0].RunID != id || out.Resumed[0].Step != "merged" ||
		!strings.HasPrefix(out.Resumed[0].Error, "when: ") {
		t.Fatalf("resumed = %+v, want run %s's merged step with an error that starts \"when: \"", out.Resumed, id)
	}
	v := h.run(id)
	wantStatus(t, v, "waiting")
	if s := step(v, "merged"); s == nil || s.Status != "waiting" {
		t.Errorf("merged = %+v, want it still waiting", s)
	}
	var waiting int
	if err := h.pool.QueryRow(h.ctx, `SELECT COUNT(*) FROM attempts WHERE status = 'waiting'`).Scan(&waiting); err != nil || waiting != 1 {
		t.Errorf("waiting attempts = %d, %v; want the one", waiting, err)
	}
}

func TestAStepWhoseWorkerIsLostTooOftenFails(t *testing.T) {
	h := newHarness(t)
	h.eng.MaxAbandoned = 0
	h.publish(`
weir: "0.1"
namespace: test
name: lost
steps:
  - id: work
    kind: deterministic
    handler: core.echo
`)
	id := h.start("lost", "alice", `{}`)

	if work, err := h.eng.Claim(h.ctx, []string{"deterministic"}, "doomed", 5*time.Millisecond); err != nil || work == nil {
		t.Fatalf("Claim = %v, %v; want work", work, err)
	}
	time.Sleep(40 * time.Millisecond)
	if swept, err := h.eng.Sweep(h.ctx); err != nil || swept.ExpiredLeases != 1 {
		t.Fatalf("Sweep = %+v, %v; want one expired lease", swept, err)
	}

	v := h.run(id)
	s := step(v, "work")
	if s == nil || s.Status != "failed" || errorType(s.Error) != "worker_lost" {
		t.Fatalf("work = %+v, want it failed with worker_lost", s)
	}
	if slices.Contains(eventTypes(v), "step.requeued") {
		t.Errorf("events = %v, want the step not put back in the queue", eventTypes(v))
	}
	if again, err := h.eng.Claim(h.ctx, []string{"deterministic"}, "other", time.Second); err != nil || again != nil {
		t.Errorf("Claim after the step failed = %v, %v; want nothing to do", again, err)
	}
}

func TestAScheduleWhoseRunCannotStartSaysWhyAndMovesOn(t *testing.T) {
	h := newHarness(t)
	h.publish(`
weir: "0.1"
namespace: test
name: nightly
input:
  schema:
    type: object
    required: [customer]
triggers:
  - schedule: "0 7 * * *"
    input: { due: event.data.at }
steps:
  - id: note
    kind: deterministic
    handler: core.echo
`)
	if _, err := h.pool.Exec(h.ctx, `UPDATE schedules SET next_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	swept, err := h.eng.Sweep(h.ctx)
	if err != nil || swept.Scheduled != 1 {
		t.Fatalf("Sweep = %+v, %v; want one schedule to have come due", swept, err)
	}

	var lastError string
	var later bool
	if err := h.pool.QueryRow(h.ctx, `SELECT COALESCE(last_error, ''), next_at > now() FROM schedules`).Scan(&lastError, &later); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(lastError, "run input: ") || !later {
		t.Errorf("the schedule: last error = %q, next time in the future = %t; want \"run input: …\" and true", lastError, later)
	}
	var runs int
	if err := h.pool.QueryRow(h.ctx, `SELECT COUNT(*) FROM runs`).Scan(&runs); err != nil || runs != 0 {
		t.Errorf("runs = %d, %v; want none started", runs, err)
	}
}
