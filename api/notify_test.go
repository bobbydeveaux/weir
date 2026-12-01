package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bobbydeveaux/weir/api"
	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/internal/secrets"
	"github.com/bobbydeveaux/weir/internal/testdb"
	"github.com/bobbydeveaux/weir/runner"
	"github.com/bobbydeveaux/weir/worker"
)

// botToken is the stand-in Slack's bot token. It must never be stored or
// shown anywhere Weir writes.
const botToken = "xoxb-stand-in-token-0000"

// slackPost is one message the stand-in Slack was sent.
type slackPost struct {
	Path, Auth, Channel, Text string
}

// standInSlack answers chat.postMessage as Slack does: 200 with ok true, or
// with ok false and the reason. answer, when it returns a status, overrides
// that for one post.
type standInSlack struct {
	mu     sync.Mutex
	posts  []slackPost
	answer func(n int) (status int, body string)
	srv    *httptest.Server
}

func newStandInSlack(t *testing.T) *standInSlack {
	s := &standInSlack{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Channel, Text string }
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
		s.mu.Lock()
		n := len(s.posts)
		s.posts = append(s.posts, slackPost{Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Channel: in.Channel, Text: in.Text})
		answer := s.answer
		s.mu.Unlock()
		status, body := http.StatusOK, `{"ok": true, "channel": "C0000000001", "ts": "1700000000.000100"}`
		if r.Header.Get("Authorization") != "Bearer "+botToken {
			body = `{"ok": false, "error": "invalid_auth"}`
		} else if answer != nil {
			if st, b := answer(n); st != 0 {
				status, body = st, b
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// to returns the texts posted to one channel, in order.
func (s *standInSlack) to(channel string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, p := range s.posts {
		if p.Channel == channel {
			out = append(out, p.Text)
		}
	}
	return out
}

type notifyBench struct {
	t     *testing.T
	ctx   context.Context
	srv   *httptest.Server
	w     *worker.Worker
	slack *standInSlack
}

func newNotifyBench(t *testing.T, ctx context.Context) (*notifyBench, *worker.Registry, *engine.Engine) {
	pool := testdb.New(ctx, t)
	eng, err := engine.New(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	reg := worker.NewRegistry()
	reg.Secrets = secrets.FromEnv(func(name string) string {
		if name == "WEIR_SECRET__DEFAULT__SLACK_BOT_TOKEN" {
			return botToken
		}
		return ""
	})
	eng.HandlerExists = reg.Exists
	b := &notifyBench{t: t, ctx: ctx, slack: newStandInSlack(t)}
	b.srv = httptest.NewServer(api.New(eng, reg))
	t.Cleanup(b.srv.Close)
	b.w = &worker.Worker{Engine: eng, Runner: &runner.Fake{}, Handlers: reg, ConsoleURL: "https://weir.example.com/"}
	return b, reg, eng
}

func (b *notifyBench) settle() {
	b.t.Helper()
	for idle := 0; idle < 6; {
		if found, err := b.w.RunOnce(b.ctx); err != nil {
			b.t.Fatalf("worker: %v", err)
		} else if found {
			idle = 0
		} else {
			idle++
		}
	}
}

func (b *notifyBench) slackConnection() {
	b.t.Helper()
	var out map[string]any
	code := call(b.t, b.srv.URL, "PUT", "/v1/connections/chat", "",
		`{"kind": "slack", "base_url": "`+b.slack.srv.URL+`", "auth": {"kind": "bearer", "secret": "env:SLACK_BOT_TOKEN"}}`, &out)
	if code != http.StatusOK || out["kind"] != "slack" || out["secret_found"] != true {
		b.t.Fatalf("making the Slack connection = %d %v", code, out)
	}
}

// record is the part of a run's record that lists its notifications.
type notified struct {
	Notifications []struct {
		Type, Step, Connection, Channel, Error string
		Attempts                               int
		DeliveredAt                            *time.Time `json:"delivered_at"`
		FailedAt                               *time.Time `json:"failed_at"`
	}
}

func (b *notifyBench) record(runID string) notified {
	b.t.Helper()
	var rec notified
	if code := call(b.t, b.srv.URL, "GET", "/v1/runs/"+runID+"/record", "", "", &rec); code != http.StatusOK {
		b.t.Fatalf("record = %d", code)
	}
	return rec
}

const releaseFlow = `
weir: "0.1"
namespace: platform
name: release
notify:
  - connection: chat
    channel: "#platform-deploys"
    on: [run.started, task.waiting, run.succeeded]
steps:
  - id: approve
    kind: human
    assign: { role: release_manager }
    outcomes: [approved, rejected]
    input:
      question: '"Ship <!channel> " + input.version + " to production?"'
  - id: ship
    kind: deterministic
    handler: core.noop
`

const scanFlow = `
weir: "0.1"
namespace: security
name: scan
notify:
  - connection: chat
    channel: "#security-alerts"
    on: [run.failed]
steps:
  - id: scan
    kind: deterministic
    handler: test.scan
    on_failure: cancel
`

func TestEachWorkflowPostsToItsOwnSlackChannel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, reg, _ := newNotifyBench(t, ctx)
	reg.Register("test.scan", func(context.Context, worker.Call) (json.RawMessage, error) {
		return nil, worker.Permanent(errors.New("the scanner found 3 critical findings"))
	})

	// A target is checked when the workflow is published.
	publish := func(src string) int {
		return call(t, b.srv.URL, "POST", "/v1/definitions", "", src, nil)
	}
	if code := publish(releaseFlow); code == http.StatusCreated {
		t.Fatal("a workflow that notifies through a connection that does not exist was published")
	}
	call(t, b.srv.URL, "PUT", "/v1/connections/chat", "", `{"base_url": "`+b.slack.srv.URL+`"}`, nil)
	if code := publish(releaseFlow); code == http.StatusCreated {
		t.Fatal("a workflow that notifies through a connection that is not a Slack one was published")
	}
	if code := call(t, b.srv.URL, "PUT", "/v1/connections/chat", "", `{"kind": "slack", "auth": {"kind": "header", "header": "X-Token", "secret": "env:SLACK_BOT_TOKEN"}}`, nil); code != http.StatusBadRequest {
		t.Errorf("a Slack connection with no bot token = %d, want 400", code)
	}
	b.slackConnection()
	for what, src := range map[string]string{
		"an event Weir does not post about": strings.Replace(releaseFlow, "task.waiting", "run.exploded", 1),
		"no channel":                        strings.Replace(releaseFlow, `channel: "#platform-deploys"`, `channel: ""`, 1),
		"a channel that is not one":         strings.Replace(releaseFlow, `"#platform-deploys"`, `"platform deploys"`, 1),
		"nothing to post about":             strings.Replace(releaseFlow, "on: [run.started, task.waiting, run.succeeded]", "on: []", 1),
	} {
		if code := publish(src); code == http.StatusCreated {
			t.Errorf("a workflow with %s was published", what)
		}
	}
	for _, src := range []string{releaseFlow, scanFlow} {
		if code := publish(src); code != http.StatusCreated {
			t.Fatalf("publish = %d", code)
		}
	}
	// The example is published as it is written, through a connection of the name it uses.
	example, err := os.ReadFile("../examples/release-approval/workflow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	call(t, b.srv.URL, "PUT", "/v1/connections/slack", "", `{"kind": "slack", "auth": {"kind": "bearer", "secret": "env:SLACK_BOT_TOKEN"}}`, nil)
	if code := publish(string(example)); code != http.StatusCreated {
		t.Errorf("publishing examples/release-approval = %d", code)
	}

	// Another workspace cannot post through this workspace's connection.
	call(t, b.srv.URL, "POST", "/v1/workspaces", "", `{"slug": "rival"}`, nil)
	silent := releaseFlow[:strings.Index(releaseFlow, "notify:")] + releaseFlow[strings.Index(releaseFlow, "steps:"):]
	if code := call(t, b.srv.URL, "POST", "/v1/definitions", "rival", silent, nil); code != http.StatusCreated {
		t.Fatalf("the second workspace publishing the workflow without notify: = %d", code)
	}
	if code := call(t, b.srv.URL, "POST", "/v1/definitions", "rival", releaseFlow, nil); code == http.StatusCreated {
		t.Error("a second workspace published a workflow that posts through the first workspace's Slack connection")
	}

	// The connection is listed as Slack, with the token's reference only.
	var conns []map[string]any
	call(t, b.srv.URL, "GET", "/v1/connections", "", "", &conns)
	if len(conns) != 2 || conns[0]["kind"] != "slack" || conns[1]["kind"] != "slack" || conns[1]["base_url"] != engine.SlackAPI {
		t.Fatalf("connections = %v", conns)
	}

	var release, scan struct{ ID string }
	call(t, b.srv.URL, "POST", "/v1/runs", "", `{"namespace": "platform", "name": "release", "input": {"version": "v1.2"}}`, &release)
	call(t, b.srv.URL, "POST", "/v1/runs", "", `{"namespace": "security", "name": "scan", "input": {}}`, &scan)
	b.settle()
	if n, err := b.w.DeliverNotifications(ctx); err != nil || n != 3 {
		t.Fatalf("posted %d (%v), want the release's start and task, and the scan's failure", n, err)
	}

	deploys, alerts := b.slack.to("#platform-deploys"), b.slack.to("#security-alerts")
	if len(deploys) != 2 || len(alerts) != 1 {
		t.Fatalf("#platform-deploys has %q and #security-alerts has %q", deploys, alerts)
	}
	link := "<https://weir.example.com/runs/" + release.ID + "|" + release.ID[:8] + ">"
	if want := "*platform/release* v1: run " + link + " started by ops."; deploys[0] != want {
		t.Errorf("the start says %q, want %q", deploys[0], want)
	}
	for _, want := range []string{"is waiting for a person at step *approve*", "the role release_manager", "Outcomes: approved, rejected",
		"<https://weir.example.com/tasks|Open the task>", "Ship &lt;!channel&gt; v1.2 to production?", link} {
		if !strings.Contains(deploys[1], want) {
			t.Errorf("the task message does not say %q:\n%s", want, deploys[1])
		}
	}
	if !strings.Contains(alerts[0], "*security/scan* v1: run") || !strings.Contains(alerts[0], "failed: the scanner found 3 critical findings.") {
		t.Errorf("the failure says %q", alerts[0])
	}
	b.slack.mu.Lock()
	for _, p := range b.slack.posts {
		if p.Path != "/chat.postMessage" || p.Auth != "Bearer "+botToken {
			t.Errorf("a post went to %s with %q", p.Path, p.Auth)
		}
	}
	b.slack.mu.Unlock()

	// The person decides, and the release's channel hears that it succeeded.
	var tasks []map[string]any
	call(t, b.srv.URL, "GET", "/v1/tasks", "", "", &tasks)
	call(t, b.srv.URL, "POST", "/v1/tasks/"+tasks[0]["id"].(string)+"/decision", "", `{"outcome": "approved"}`, nil)
	b.settle()
	if n, _ := b.w.DeliverNotifications(ctx); n != 1 {
		t.Fatalf("posted %d after the decision, want 1", n)
	}
	if deploys = b.slack.to("#platform-deploys"); len(deploys) != 3 || deploys[2] != "*platform/release* v1: run "+link+" succeeded." {
		t.Errorf("#platform-deploys has %q", deploys)
	}
	if alerts = b.slack.to("#security-alerts"); len(alerts) != 1 {
		t.Errorf("#security-alerts heard about the release: %q", alerts)
	}

	if code := call(t, b.srv.URL, "GET", "/v1/runs/"+release.ID+"/record", "rival", "", nil); code != http.StatusNotFound {
		t.Errorf("a second workspace reading the run's notifications = %d, want 404", code)
	}
	rec := b.record(release.ID)
	if len(rec.Notifications) != 3 {
		t.Fatalf("the release's record lists %d notifications, want 3", len(rec.Notifications))
	}
	for i, want := range []string{"run.started", "task.waiting", "run.succeeded"} {
		n := rec.Notifications[i]
		if n.Type != want || n.Channel != "#platform-deploys" || n.Connection != "chat" || n.Attempts != 1 || n.DeliveredAt == nil {
			t.Errorf("notification %d = %+v, want %s posted once to #platform-deploys", i, n, want)
		}
	}
	if rec.Notifications[1].Step != "approve" {
		t.Errorf("the task's notification names step %q", rec.Notifications[1].Step)
	}
}

const quietFlow = `
weir: "0.1"
namespace: platform
name: tidy
notify:
  - connection: chat
    channel: "#platform-deploys"
    on: [run.started, run.succeeded]
steps:
  - id: tidy
    kind: deterministic
    handler: core.noop
`

func TestASlackPostThatFailsIsRetriedAndNeverHoldsUpTheRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, _, eng := newNotifyBench(t, ctx)
	pool := eng.Pool()
	b.slackConnection()
	if code := call(t, b.srv.URL, "POST", "/v1/definitions", "", quietFlow, nil); code != http.StatusCreated {
		t.Fatalf("publish = %d", code)
	}

	// Slack refuses the first post as Slack does, with 200 and ok false, and
	// fails the second outright.
	var refusing atomic.Bool
	refusing.Store(true)
	b.slack.answer = func(n int) (int, string) {
		switch {
		case n == 0:
			return http.StatusOK, `{"ok": false, "error": "not_in_channel"}`
		case n == 1:
			return http.StatusInternalServerError, `{}`
		case refusing.Load():
			return http.StatusServiceUnavailable, `{}`
		}
		return 0, ""
	}
	var run struct{ ID string }
	call(t, b.srv.URL, "POST", "/v1/runs", "", `{"namespace": "platform", "name": "tidy", "input": {}}`, &run)
	b.settle()
	if n, err := b.w.DeliverNotifications(ctx); err != nil || n != 0 {
		t.Fatalf("posted %d (%v), want nothing through", n, err)
	}
	var status struct{ Status string }
	call(t, b.srv.URL, "GET", "/v1/runs/"+run.ID, "", "", &status)
	if status.Status != "succeeded" {
		t.Fatalf("the run is %s with its notifications refused, want succeeded", status.Status)
	}

	rec := b.record(run.ID)
	if len(rec.Notifications) != 2 {
		t.Fatalf("the record lists %d notifications", len(rec.Notifications))
	}
	if n := rec.Notifications[0]; n.Attempts != 1 || n.DeliveredAt != nil || !strings.Contains(n.Error, "not_in_channel") || !strings.Contains(n.Error, "invite the app to #platform-deploys") {
		t.Errorf("the refused start = %+v", n)
	}
	if n := rec.Notifications[1]; n.Attempts != 1 || n.Error != "Slack returned 500" {
		t.Errorf("the failed success = %+v", n)
	}

	// Bring the retries forward, as time would: both go through.
	refusing.Store(false)
	if _, err := pool.Exec(ctx, `UPDATE outbox SET next_at = now() WHERE kind = 'notify' AND delivered_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	if n, _ := b.w.DeliverNotifications(ctx); n != 2 {
		t.Fatalf("posted %d on the retry, want 2", n)
	}
	for _, n := range b.record(run.ID).Notifications {
		if n.Attempts != 2 || n.DeliveredAt == nil || n.Error != "" {
			t.Errorf("after the retry %s = %+v", n.Type, n)
		}
	}

	// A post that never goes through is given up on, and the run is untouched.
	refusing.Store(true)
	var second struct{ ID string }
	call(t, b.srv.URL, "POST", "/v1/runs", "", `{"namespace": "platform", "name": "tidy", "input": {}}`, &second)
	b.settle()
	if _, err := pool.Exec(ctx, `UPDATE outbox SET attempts = 7 WHERE kind = 'notify' AND run_id = $1::uuid`, second.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := b.w.DeliverNotifications(ctx); n != 0 {
		t.Fatalf("posted %d while Slack refuses", n)
	}
	for _, n := range b.record(second.ID).Notifications {
		if n.Attempts != 8 || n.FailedAt == nil || n.Error != "Slack returned 503" {
			t.Errorf("the last try at %s = %+v, want it given up on", n.Type, n)
		}
	}
	call(t, b.srv.URL, "GET", "/v1/runs/"+second.ID, "", "", &status)
	if status.Status != "succeeded" {
		t.Errorf("the run is %s after its notifications were given up on", status.Status)
	}

	// The token is nowhere Weir writes.
	var leaked int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM outbox WHERE payload::text LIKE '%' || $1 || '%' OR last_error LIKE '%' || $1 || '%')
			+ (SELECT count(*) FROM connections WHERE row_to_json(connections)::text LIKE '%' || $1 || '%')
			+ (SELECT count(*) FROM events WHERE data::text LIKE '%' || $1 || '%')`, botToken).Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Errorf("the bot token was written to the database %d times", leaked)
	}
	var conns json.RawMessage
	call(t, b.srv.URL, "GET", "/v1/connections", "", "", &conns)
	if strings.Contains(string(conns), botToken) {
		t.Error("the bot token is in the list of connections")
	}
}
