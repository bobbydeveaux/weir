package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/bobbydeveaux/weir/agent"
	"github.com/bobbydeveaux/weir/blob"
	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/internal/archive"
	"github.com/bobbydeveaux/weir/runner"
)

// Launcher starts an agent in a container of its own and waits for it to end.
// The container is given Weir's address and the one-time token of one
// attempt, and must be given nothing else of Weir's.
type Launcher interface {
	// Launch returns when the container has ended. An error means it could
	// not be started or ended badly; whether the agent did its work is
	// decided by the result it sent, not by this.
	Launch(ctx context.Context, start AgentStart) error
	// Describe says where agents run, for the server's start-up message.
	Describe() string
}

// AgentStart is what a container needs to do one job.
type AgentStart struct {
	// URL is Weir's address as the container reaches it.
	URL string
	// Token is the one-time token of the attempt.
	Token string
}

// isolated runs an ai step's agent through the launcher: it prepares the
// directory the agent starts from, records the job, starts the container,
// and reads back the result. Everything the result holds is treated as the
// agent's word, and checked.
func (w *Worker) isolated(ctx context.Context, work *engine.Work, req runner.RunRequest) (runner.RunResult, error) {
	job := agent.Job{
		Step: req.Step, System: req.System, Prompt: req.Prompt, Schema: req.Schema, BudgetUSD: req.BudgetUSD,
		Tools: req.Tools, Writes: req.Writes, Model: req.Model, Effort: req.Effort,
	}
	if w.Model != nil {
		job.Model = w.Model(req.Tier, req.Model)
	}
	dir := ""
	if req.Workspace != nil || len(req.Files) > 0 {
		var err error
		if dir, err = os.MkdirTemp("", "weir-agent-"); err != nil {
			return runner.RunResult{}, err
		}
		defer os.RemoveAll(dir)
		if err := stage(ctx, req, &job, dir); err != nil {
			return runner.RunResult{}, err
		}
	}
	raw, err := json.Marshal(job)
	if err != nil {
		return runner.RunResult{}, err
	}
	if err := w.sendJob(ctx, work.Token, raw, dir); err != nil {
		return runner.RunResult{}, err
	}

	launchErr := w.Launcher.Launch(ctx, AgentStart{URL: strings.TrimRight(w.agentURL(), "/"), Token: work.Token})
	sent, found, err := w.Engine.TakeAgentResult(context.WithoutCancel(ctx), work.Token)
	if err != nil {
		return runner.RunResult{}, err
	}
	if !found {
		if launchErr != nil {
			return runner.RunResult{}, fmt.Errorf("the agent's container ended without sending a result: %w", launchErr)
		}
		return runner.RunResult{}, errors.New("the agent's container ended without sending a result")
	}
	return agentResult(sent, req.Writes)
}

// stage fills dir, the directory an agent starts from, and says in the job
// what it holds: the step's working directory when it has one, and otherwise
// the files the step gives its agent.
func stage(ctx context.Context, req runner.RunRequest, job *agent.Job, dir string) error {
	if req.Workspace != nil {
		// The directory is prepared here, by trusted code with whatever
		// credential that takes. The agent's container gets the files
		// and never the credential.
		prepared, err := req.Workspace.Prepare(ctx, dir)
		if err != nil {
			return fmt.Errorf("prepare the working directory: %w", err)
		}
		job.Archive, job.Ignore, job.Discard = agent.Workspace, prepared.Ignore, req.Workspace.Discard
		return nil
	}
	job.Archive = agent.Files
	for _, f := range req.Files {
		name, err := runner.CleanPath(f.Name)
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, f.Data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// agentResult reads the result an agent's container sent. Limit is what the
// step lets its agent write, or nil when it may write nothing.
func agentResult(sent []byte, limit *runner.WriteLimit) (runner.RunResult, error) {
	var result agent.Result
	if err := json.Unmarshal(sent, &result); err != nil {
		return runner.RunResult{}, fmt.Errorf("the agent's result could not be read: %w", err)
	}
	res := runner.RunResult{Output: result.Output, Transcript: result.Transcript, Usage: result.Usage}
	if result.Error != "" {
		return res, errors.New(result.Error)
	}
	// The limits were applied in the container, by a program the agent could
	// have interfered with. Apply them again here.
	var total int64
	for _, f := range result.Files {
		name, err := runner.CleanPath(f.Path)
		if err != nil {
			return res, err
		}
		total += int64(len(f.Data))
		res.Files = append(res.Files, runner.File{Name: name, Data: f.Data, Deleted: f.Deleted})
	}
	if err := withinLimit(len(res.Files), total, limit); err != nil {
		return res, err
	}
	if len(res.Output) == 0 {
		return res, errors.New("the agent sent back no output")
	}
	return res, nil
}

// withinLimit refuses the files an agent sent back when they are more, or
// larger, than its step lets it write.
func withinLimit(files int, size int64, limit *runner.WriteLimit) error {
	if limit == nil {
		if files > 0 {
			return errors.New("the agent sent back files, and its step does not let it write any")
		}
		return nil
	}
	if limit.MaxFiles > 0 && files > limit.MaxFiles {
		return fmt.Errorf("the agent sent back more than %d files", limit.MaxFiles)
	}
	if limit.MaxBytes > 0 && size > limit.MaxBytes {
		return fmt.Errorf("the agent sent back more than %d MB of files", limit.MaxBytes>>20)
	}
	return nil
}

// sendJob records an agent's job and, when dir is given, the directory it
// starts from. The directory is packed as it is sent, so that its size is
// never held in memory: a repository can be far larger than a worker's memory
// has room for twice.
func (w *Worker) sendJob(ctx context.Context, token string, job json.RawMessage, dir string) error {
	if dir == "" {
		// A typed nil would not be nil as an io.Reader.
		return w.Engine.PutAgentJob(ctx, token, job, nil)
	}
	limit := w.Engine.ArchiveLimit()
	read, write := io.Pipe()
	packed := make(chan error, 1)
	go func() {
		err := archive.Pack(dir, write, limit)
		write.CloseWithError(err)
		packed <- err
	}()
	err := w.Engine.PutAgentJob(ctx, token, job, read)
	// Packing stops here if it has not ended, and is waited for: the
	// directory is removed once this returns.
	read.CloseWithError(errors.New("the working directory was not kept"))
	if packErr := <-packed; err == nil {
		err = packErr
	}
	if errors.Is(err, archive.ErrTooLarge) || errors.Is(err, blob.ErrTooLarge) {
		return fmt.Errorf("the working directory packs to more than %d MB, the most this server sends to an agent (WEIR_AGENT_MAX_ARCHIVE_MB)", limit>>20)
	}
	return err
}

// agentURL is Weir's address as an agent's container reaches it.
func (w *Worker) agentURL() string {
	if w.AgentURL != "" {
		return w.AgentURL
	}
	return w.toolURL()
}

// Docker starts an agent's container with Docker on this machine. It is how
// the isolated path is run on a laptop, and proven.
type Docker struct {
	// Image holds the weir program and the agent's command line.
	Image string
	// Env names the variables passed to the container: the model's
	// credential, and anything that points the command line at a cloud. They
	// are passed by name, so no value is in a process listing.
	Env []string
	// Args are extra arguments for "docker run", such as a network or limits.
	Args []string
	// Command is the docker program. Empty means "docker".
	Command string
}

// Describe implements Launcher.
func (d *Docker) Describe() string { return "a Docker container each, from the image " + d.Image }

// Launch implements Launcher.
func (d *Docker) Launch(ctx context.Context, start AgentStart) error {
	command := d.Command
	if command == "" {
		command = "docker"
	}
	args := []string{
		"run", "--rm", "--init",
		"--add-host", "host.docker.internal:host-gateway", // so a container can reach a Weir on this machine
		"--env", "WEIR_URL", "--env", "WEIR_AGENT_TOKEN",
	}
	env := append(os.Environ(), "WEIR_URL="+start.URL, "WEIR_AGENT_TOKEN="+start.Token)
	for _, name := range d.Env {
		if _, ok := os.LookupEnv(name); ok {
			args = append(args, "--env", name)
		}
	}
	args = append(append(args, d.Args...), d.Image, "weir", "agent")
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		text := strings.ReplaceAll(strings.TrimSpace(out.String()), start.Token, "[token]")
		if len(text) > 600 {
			text = text[len(text)-600:]
		}
		if errors.Is(err, exec.ErrNotFound) {
			return errors.New("docker is not installed on this worker")
		}
		return fmt.Errorf("%w: %s", err, text)
	}
	return nil
}
