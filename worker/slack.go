package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/spec"
)

// maxSlackInput is how much of a task's input a message shows. A channel is
// for telling people a task is there; the console shows the whole of it.
const maxSlackInput = 1500

// DeliverNotifications posts every notification that is due to Slack, and
// returns how many were posted.
func (w *Worker) DeliverNotifications(ctx context.Context) (int, error) {
	w.defaults()
	return w.Engine.DeliverNotifications(ctx, w.postSlack)
}

// postSlack posts one notification with chat.postMessage. Slack answers 200
// to most refusals, with ok false and the reason, so the body is read before
// the post counts as done.
func (w *Worker) postSlack(ctx context.Context, n engine.Notification) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	body, err := json.Marshal(map[string]any{
		"channel": n.Channel, "text": SlackText(n, w.ConsoleURL), "unfurl_links": false, "unfurl_media": false,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(n.To.URL, "/")+"/chat.postMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if err := w.Handlers.sign(req, n.To); err != nil {
		return err // not sent; tried again later, once the token is there
	}
	resp, err := w.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("Slack is limiting how often Weir may post, and asked it to wait %s seconds", resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("Slack returned %d", resp.StatusCode)
	}
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return fmt.Errorf("Slack's answer could not be read: %w", err)
	}
	if !out.OK {
		switch out.Error {
		case "not_in_channel", "channel_not_found":
			return fmt.Errorf("Slack refused the message (%s): invite the app to %s, or check the channel's name", out.Error, n.Channel)
		case "invalid_auth", "not_authed", "token_revoked", "account_inactive":
			return fmt.Errorf("Slack refused the message (%s): check the bot token connection %s names", out.Error, n.Connection)
		case "missing_scope":
			return fmt.Errorf("Slack refused the message (missing_scope): the app needs the chat:write scope")
		}
		return fmt.Errorf("Slack refused the message (%s)", out.Error)
	}
	return nil
}

// SlackText writes what a notification says, in Slack's markup. console is
// where people open the console; when it is empty the message has no links.
func SlackText(n engine.Notification, console string) string {
	console = strings.TrimSuffix(console, "/")
	short := n.RunID
	if len(short) > 8 {
		short = short[:8]
	}
	run := "run " + short
	if console != "" {
		run = "run <" + console + "/runs/" + n.RunID + "|" + short + ">"
	}
	workflow := fmt.Sprintf("*%s/%s* v%d", slackEscape(n.Workflow.Namespace), slackEscape(n.Workflow.Name), n.Workflow.Version)
	step := "*" + slackEscape(n.Step) + "*"
	var why struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(n.Data, &why)
	reason := slackEscape(why.Message)
	if reason == "" {
		reason = slackEscape(why.Type)
	}
	by := ""
	if n.Actor != "" && n.Actor != "engine" {
		by = " by " + slackEscape(n.Actor)
	}

	var b strings.Builder
	switch n.Type {
	case "run.started":
		fmt.Fprintf(&b, "%s: %s started%s.", workflow, run, by)
	case "run.succeeded":
		fmt.Fprintf(&b, "%s: %s succeeded.", workflow, run)
	case "run.failed":
		fmt.Fprintf(&b, "%s: %s failed", workflow, run)
		if reason != "" {
			fmt.Fprintf(&b, ": %s", reason)
		}
		b.WriteString(".")
	case "run.cancelled":
		fmt.Fprintf(&b, "%s: %s was cancelled%s", workflow, run, by)
		if why.Message != "" {
			fmt.Fprintf(&b, ": %s", slackEscape(why.Message))
		}
		b.WriteString(".")
	case "run.blocked":
		fmt.Fprintf(&b, "%s: %s is blocked", workflow, run)
		if reason != "" {
			fmt.Fprintf(&b, ": %s", reason)
		}
		b.WriteString(". It can be resumed once the cause is fixed.")
	case "run.resumed":
		fmt.Fprintf(&b, "%s: %s was resumed%s.", workflow, run, by)
	case "step.failed":
		fmt.Fprintf(&b, "%s: step %s of %s failed", workflow, step, run)
		if reason != "" {
			fmt.Fprintf(&b, ": %s", reason)
		}
		b.WriteString(".")
	case spec.TaskWaiting:
		fmt.Fprintf(&b, "%s: %s is waiting for a person at step %s.", workflow, run, step)
		slackTask(&b, n.Task, console)
	case "task.escalated":
		fmt.Fprintf(&b, "%s: the task at step %s of %s was escalated.", workflow, step, run)
		slackTask(&b, n.Task, console)
	default:
		fmt.Fprintf(&b, "%s: %s: %s.", workflow, run, slackEscape(n.Type))
	}
	return b.String()
}

// slackTask says who is asked, what they can answer, and what about.
func slackTask(b *strings.Builder, t *engine.NotifiedTask, console string) {
	if t == nil {
		return
	}
	switch {
	case t.User != "":
		fmt.Fprintf(b, "\nAsked: %s", slackEscape(t.User))
	case t.Role != "":
		fmt.Fprintf(b, "\nAsked: anyone with the role %s", slackEscape(t.Role))
	}
	if len(t.Outcomes) > 0 {
		fmt.Fprintf(b, "\nOutcomes: %s", slackEscape(strings.Join(t.Outcomes, ", ")))
	}
	if console != "" {
		fmt.Fprintf(b, "\n<%s/tasks|Open the task>", console)
	}
	var compact bytes.Buffer
	if json.Compact(&compact, t.Input) == nil && compact.Len() > 0 && compact.String() != "{}" && compact.String() != "null" {
		in := compact.String()
		if len(in) > maxSlackInput {
			in = strings.ToValidUTF8(in[:maxSlackInput], "") + "…"
		}
		// Three backticks in the input would end the block early.
		in = strings.ReplaceAll(in, "```", "'''")
		fmt.Fprintf(b, "\n```%s```", slackEscape(in))
	}
}

// slackEscape escapes the three characters Slack's markup gives a meaning to,
// so that text from a run cannot make a link or mention everyone.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
