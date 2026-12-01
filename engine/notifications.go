package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bobbydeveaux/weir/spec"
)

// Notification is one message to post about a run, to one channel.
type Notification struct {
	// ID identifies the notification, and is the same on every attempt at it.
	ID string `json:"-"`
	// To is the Slack connection to post through. It is read when the
	// notification is sent, so the token is never kept with it.
	To         Endpoint `json:"-"`
	Connection string   `json:"connection"`
	Channel    string   `json:"channel"`
	// Type is what happened, as spec.NotifyEvents names it.
	Type     string           `json:"type"`
	RunID    string           `json:"run_id"`
	Workflow NotifiedWorkflow `json:"workflow"`
	// Step is the step the event is about, if any.
	Step  string `json:"step,omitempty"`
	Actor string `json:"actor"`
	// Data is the event's own data: a failure's type and message, say.
	Data json.RawMessage `json:"data"`
	// Task is the person's task, when a step waits for a person or its task
	// is escalated.
	Task *NotifiedTask `json:"task,omitempty"`
	At   time.Time     `json:"at"`
}

// NotifiedWorkflow says which workflow, and which version of it, a run is of.
type NotifiedWorkflow struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Version   int    `json:"version"`
}

// NotifiedTask is what a person is being asked.
type NotifiedTask struct {
	ID       string   `json:"id"`
	Role     string   `json:"role,omitempty"`
	User     string   `json:"user,omitempty"`
	Outcomes []string `json:"outcomes"`
	// Input is what the step was given: what the person is asked about.
	Input json.RawMessage `json:"input"`
}

// notifyName says what a notification calls an event, or "" when no
// notification can be about it. A step that waits for a person is
// task.waiting; one that waits for a callback or an event is not posted.
func notifyName(typ string, data []byte) string {
	if typ == "step.waiting" {
		var d struct {
			For string `json:"for"`
		}
		if json.Unmarshal(data, &d) == nil && d.For == "person" {
			return spec.TaskWaiting
		}
		return ""
	}
	for _, n := range spec.NotifyEvents {
		if n == typ {
			return typ
		}
	}
	return ""
}

// enqueueNotifications puts a notification in the outbox for every target in
// the run's workflow that wants to hear about this event. Like a hook it runs
// in the transaction that wrote the event, so a message is queued if and only
// if the thing it reports happened. Each target gets its own row, so that a
// channel that cannot be posted to holds back no other.
func (e *Engine) enqueueNotifications(ctx context.Context, tx pgx.Tx, run *runRow, stepID, attemptID *string, seq int, typ, actor string, data []byte) error {
	if run.def == nil || len(run.def.Notify) == 0 {
		return nil
	}
	name := notifyName(typ, data)
	if name == "" {
		return nil
	}
	var n *Notification
	for _, target := range run.def.Notify {
		if !target.Wants(name) {
			continue
		}
		if n == nil {
			var err error
			if n, err = e.notification(ctx, tx, run, stepID, attemptID, name, actor, data); err != nil {
				return err
			}
		}
		n.Connection, n.Channel = target.Connection, target.Channel
		payload, err := json.Marshal(n)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO outbox (kind, run_id, payload) VALUES ('notify', $1::uuid, $2::jsonb)`, run.id, string(payload)); err != nil {
			return err
		}
	}
	return nil
}

// notification gathers what a message needs to say, once for every target.
func (e *Engine) notification(ctx context.Context, tx pgx.Tx, run *runRow, stepID, attemptID *string, name, actor string, data []byte) (*Notification, error) {
	n := &Notification{Type: name, RunID: run.id, Actor: actor, Data: json.RawMessage(data), At: time.Now().UTC(),
		Workflow: NotifiedWorkflow{Namespace: run.def.Namespace, Name: run.def.Name, Version: run.def.Version}}
	if stepID != nil {
		if err := tx.QueryRow(ctx, `SELECT step_key FROM steps WHERE id = $1::uuid`, *stepID).Scan(&n.Step); err != nil {
			return nil, err
		}
	}
	if (name == spec.TaskWaiting || name == "task.escalated") && attemptID != nil {
		t := &NotifiedTask{}
		var input string
		err := tx.QueryRow(ctx, `
			SELECT t.id::text, COALESCE(t.assignee_role, ''), COALESCE(t.assignee_user, ''), t.outcomes, COALESCE(s.input::text, '{}')
			FROM human_tasks t JOIN steps s ON s.id = t.step_id WHERE t.attempt_id = $1::uuid`, *attemptID).
			Scan(&t.ID, &t.Role, &t.User, &t.Outcomes, &input)
		if err != nil {
			return nil, fmt.Errorf("read the task to notify about: %w", err)
		}
		t.Input = json.RawMessage(input)
		n.Task = t
	}
	if name == "run.failed" && string(data) == "{}" {
		// A run that fails after undoing its steps records why on the run.
		var reason *string
		if err := tx.QueryRow(ctx, `SELECT error::text FROM runs WHERE id = $1::uuid`, run.id).Scan(&reason); err != nil {
			return nil, err
		}
		if reason != nil {
			n.Data = json.RawMessage(*reason)
		}
	}
	return n, nil
}

// DeliverNotifications posts every notification that is due, one at a time,
// using send. A notification that fails is tried again later, waiting longer
// each time, exactly as a hook is, and is given up on after the same number of
// tries. It never touches the run it is about. It returns how many were
// posted, and is safe to run from several places at once.
func (e *Engine) DeliverNotifications(ctx context.Context, send func(context.Context, Notification) error) (int, error) {
	return e.deliverDue(ctx, "notify", func(ctx context.Context, tx pgx.Tx, id int64, workspace, payload string) error {
		var n Notification
		if err := json.Unmarshal([]byte(payload), &n); err != nil {
			return err
		}
		to, err := e.endpoint(ctx, tx, workspace, n.Connection)
		if err != nil {
			return err
		}
		if to.Kind != "slack" {
			return fmt.Errorf("connection %q is no longer a Slack connection", n.Connection)
		}
		n.ID, n.To = fmt.Sprintf("notify-%d", id), to
		return send(ctx, n)
	})
}
