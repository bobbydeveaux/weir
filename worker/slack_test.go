package worker_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/worker"
)

func TestASlackMessageSaysWhatHappenedAndCannotBeTurnedIntoMarkup(t *testing.T) {
	base := engine.Notification{RunID: "0a1b2c3d-0000-4000-8000-000000000000", Actor: "engine",
		Workflow: engine.NotifiedWorkflow{Namespace: "platform", Name: "release", Version: 4}}
	with := func(typ, step, data string, task *engine.NotifiedTask) engine.Notification {
		n := base
		n.Type, n.Step, n.Data, n.Task = typ, step, json.RawMessage(data), task
		return n
	}
	cases := []struct {
		n    engine.Notification
		want string
	}{
		{with("run.succeeded", "", `{}`, nil), "*platform/release* v4: run 0a1b2c3d succeeded."},
		{with("run.failed", "", `{"type": "handler_failed", "message": "disk <full> & stuck"}`, nil),
			"*platform/release* v4: run 0a1b2c3d failed: disk &lt;full&gt; &amp; stuck."},
		{with("run.blocked", "", `{"type": "budget_exceeded"}`, nil),
			"*platform/release* v4: run 0a1b2c3d is blocked: budget_exceeded. It can be resumed once the cause is fixed."},
		{with("step.failed", "deploy", `{"message": "timed out"}`, nil), "*platform/release* v4: step *deploy* of run 0a1b2c3d failed: timed out."},
		{with("run.cancelled", "", `{"type": "cancelled"}`, nil), "*platform/release* v4: run 0a1b2c3d was cancelled."},
	}
	for _, c := range cases {
		if got := worker.SlackText(c.n, ""); got != c.want {
			t.Errorf("%s says %q, want %q", c.n.Type, got, c.want)
		}
	}

	// A task: who is asked, the outcomes, and its input, cut short and kept
	// inside its block. With no console there are no links.
	long := strings.Repeat("x", 2000)
	task := &engine.NotifiedTask{ID: "t1", User: "<@U123>", Outcomes: []string{"approved", "rejected"},
		Input: json.RawMessage(`{"note": "` + "```" + `<!here>", "rest": "` + long + `"}`)}
	got := worker.SlackText(with("task.waiting", "approve", `{"for": "person"}`, task), "")
	for _, want := range []string{"is waiting for a person at step *approve*", "Asked: &lt;@U123&gt;", "Outcomes: approved, rejected",
		"'''&lt;!here&gt;", "…```"} {
		if !strings.Contains(got, want) {
			t.Errorf("the task message does not say %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<") || strings.Count(got, "```") != 2 || len(got) > 1800 {
		t.Errorf("the task message has a link, a broken block or all of its input:\n%s", got)
	}
}
