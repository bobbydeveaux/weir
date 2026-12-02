package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/runner"
)

// commitInput is what "github.commit" reads from its step's input.
type commitInput struct {
	// Connection is the connection to use. Empty means "github".
	Connection string `json:"connection"`
	// Repo is the repository, as "owner/name". Not needed if the connection
	// is for one repository.
	Repo string `json:"repo"`
	// From is the step whose files are committed.
	From string `json:"from"`
	// Branch is the new branch to push.
	Branch string `json:"branch"`
	// Base is the branch to start from and merge into. Empty means the
	// repository's default branch.
	Base string `json:"base"`
	// Title and Body are the pull request's. Message is the commit's, and
	// defaults to the title.
	Title   string `json:"title"`
	Body    string `json:"body"`
	Message string `json:"message"`
	// Update says that a branch which already exists is to be given a further
	// commit, when the files change something on it. Without it, a branch
	// that exists is left as it is.
	Update bool `json:"update"`
	// Author is who the commit is by. Empty means "weir".
	Author struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"author"`
}

// RegisterGitHubCommit adds "github.commit", a deterministic handler that
// turns the files a step changed into a branch and a pull request.
//
// It clones the repository afresh, so nothing an agent left behind is used or
// run, applies the files, commits, pushes a new branch and opens a pull
// request. The token that can write is asked for only now. Running it twice
// is safe: a branch that is already there is not pushed again, and a pull
// request that is already open is returned.
//
// With "update", a branch that is already there is given a further commit,
// when the files change something on it. That is still safe to run twice: the
// second time the files change nothing. A push is never forced.
func RegisterGitHubCommit(reg *Registry, eng *engine.Engine, client *http.Client) {
	h := githubHandlers{reg: reg, eng: eng, client: githubClient(client)}
	reg.Register("github.commit", h.commit)
}

// check says what is wrong with the input of "github.commit", before
// anything is asked of GitHub.
func (in *commitInput) check() error {
	switch {
	case in.From == "":
		return errors.New(`say which step's files to commit, as "from"`)
	case !githubBranch.MatchString(in.Branch):
		return fmt.Errorf("branch %q is not a branch name", in.Branch)
	case in.Base != "" && !githubBranch.MatchString(in.Base):
		return fmt.Errorf("base %q is not a branch name", in.Base)
	case strings.TrimSpace(in.Title) == "":
		return errors.New("a pull request needs a title")
	}
	return nil
}

// commit is the handler "github.commit".
func (h githubHandlers) commit(ctx context.Context, call Call) (json.RawMessage, error) {
	var in commitInput
	if err := json.Unmarshal(call.Input, &in); err != nil {
		return nil, Permanent(fmt.Errorf("the step's input could not be read: %w", err))
	}
	if err := in.check(); err != nil {
		return nil, Permanent(err)
	}
	g, err := githubFor(ctx, h.reg, h.eng, h.client, call.RunID, in.Connection, in.Repo)
	if err != nil {
		return nil, err
	}
	files, err := h.eng.StepFiles(ctx, call.RunID, in.From)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		// Nothing was changed, so there is nothing to propose.
		return json.Marshal(map[string]any{"changed": false, "reason": "step " + in.From + " changed no files"})
	}
	base := in.Base
	if base == "" {
		if base, err = g.defaultBranch(ctx); err != nil {
			return nil, err
		}
	}
	if in.Branch == base {
		return nil, Permanent(fmt.Errorf("the changes must go on a new branch, not on %s", base))
	}
	out := map[string]any{"changed": true, "branch": in.Branch, "base": base, "files": len(files)}

	same, err := h.push(ctx, g, &in, base, files, out)
	if err != nil {
		return nil, err
	}
	if same {
		return json.Marshal(map[string]any{"changed": false, "reason": "the files are the same as on " + base})
	}

	number, link, opened, err := g.openPull(ctx, in.Branch, base, in.Title, in.Body)
	if err != nil {
		return nil, err
	}
	out["pull_request"] = map[string]any{"number": number, "url": link, "opened": opened}
	return json.Marshal(out)
}

// push sees that the branch holds the files, and notes in out whether it
// pushed a commit. Same is true when the branch is new and the files are no
// different from the base, so that there is nothing to propose.
func (h githubHandlers) push(ctx context.Context, g *github, in *commitInput, base string, files []engine.NewFile, out map[string]any) (same bool, err error) {
	// A branch that is already there was pushed by an earlier try at this
	// step. It is left as it is, and only the pull request is seen to.
	status, err := g.do(ctx, http.MethodGet, "/git/ref/heads/"+in.Branch, nil, nil)
	exists := err == nil
	switch {
	case exists && !in.Update:
		out["pushed"] = false
	case exists || status == http.StatusNotFound:
		// A branch that exists is built on; a new one starts from the base.
		from := base
		if exists {
			from = in.Branch
		}
		sha, changed, err := h.commitFrom(ctx, g, in, from, files)
		if err != nil {
			return false, err
		}
		switch {
		case changed:
			out["pushed"], out["commit"] = true, sha
		case exists:
			out["pushed"] = false
		default:
			return true, nil
		}
	default:
		return false, err
	}
	return false, nil
}

// commitFrom commits the files on the step's branch, starting at from, and
// pushes it. It returns the commit, or changed false when the files made no
// difference.
func (h githubHandlers) commitFrom(ctx context.Context, g *github, in *commitInput, from string, files []engine.NewFile) (sha string, changed bool, err error) {
	remote, err := h.reg.remote(g.api, g.repo)
	if err != nil {
		return "", false, err
	}
	// The token that can write is asked for here and no earlier:
	// after the agent has exited, for this one repository.
	token, err := h.reg.gitToken(ctx, h.client, g.to, g.repo, GitHubCommit)
	if err != nil {
		return "", false, err
	}
	message := in.Message
	if strings.TrimSpace(message) == "" {
		message = in.Title
	}
	sha, changed, err = commit(ctx, token, remote, from, in.Branch, message, in.Author.Name, in.Author.Email, files)
	if err != nil {
		return "", false, fmt.Errorf("commit to %s: %w", g.repo, err)
	}
	return sha, changed, nil
}

// commit clones remote at from into a new directory, applies files, commits
// them on branch and pushes it. From is the base for a new branch, or the
// branch itself when it is being added to. It returns the commit, or changed
// false when the files made no difference.
//
// Git is run only in the clone made here. It never touches a directory an
// agent has been in.
func commit(ctx context.Context, token, remote, from, branch, message, name, email string, files []engine.NewFile) (sha string, changed bool, err error) {
	dir, err := os.MkdirTemp("", "weir-commit-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(dir)
	if _, err := git(ctx, token, remote, dir, "clone", "--quiet", "--depth", "1", "--no-recurse-submodules", "--branch", from, "--", remote, "."); err != nil {
		return "", false, err
	}
	if from != branch {
		if _, err := git(ctx, "", remote, dir, "checkout", "--quiet", "-b", branch); err != nil {
			return "", false, err
		}
	}
	for _, f := range files {
		if err := applyFile(dir, f); err != nil {
			return "", false, err
		}
	}
	if _, err := git(ctx, "", remote, dir, "add", "--all"); err != nil {
		return "", false, err
	}
	status, err := git(ctx, "", remote, dir, "status", "--porcelain")
	if err != nil {
		return "", false, err
	}
	if strings.TrimSpace(status) == "" {
		return "", false, nil
	}
	if _, err := git(ctx, "", remote, dir, append(identity(name, email), "commit", "--quiet", "--message", message)...); err != nil {
		return "", false, err
	}
	head, err := git(ctx, "", remote, dir, "rev-parse", "HEAD")
	if err != nil {
		return "", false, err
	}
	if _, err := git(ctx, token, remote, dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+branch); err != nil {
		return "", false, err
	}
	return strings.TrimSpace(head), true, nil
}

// identity is the arguments that tell git who a commit is by. Nobody named
// means Weir itself.
func identity(name, email string) []string {
	if name == "" {
		name = "weir"
	}
	if email == "" {
		email = "weir@users.noreply.github.com"
	}
	return []string{"-c", "user.name=" + name, "-c", "user.email=" + email, "-c", "commit.gpgsign=false"}
}

// applyFile makes one change a step produced in the clone at dir: it writes
// the file, or removes it.
func applyFile(dir string, f engine.NewFile) error {
	clean, err := runner.CleanPath(f.Path)
	if err != nil {
		return err
	}
	// A repository's own records are never written from a file an agent
	// produced, whatever rules its step had.
	for _, part := range strings.Split(clean, "/") {
		if part == ".git" {
			return fmt.Errorf("%s is inside a repository's own records and cannot be committed", clean)
		}
	}
	target := filepath.Join(dir, filepath.FromSlash(clean))
	if f.Deleted {
		return removeFile(dir, clean, target)
	}
	// A link in the way would send the write somewhere else.
	if err := noLinks(dir, clean); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, f.Data, 0o644)
}

// removeFile removes the file at clean from the clone at dir. It is no error
// for the file not to be there.
func removeFile(dir, clean, target string) error {
	// The file itself may be a link, and removing one is harmless.
	// A link on the way to it is not.
	if parent := path.Dir(clean); parent != "." {
		if err := noLinks(dir, parent); err != nil {
			return err
		}
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// noLinks refuses a path if any directory on the way to it, or the path
// itself, is a link in the clone.
func noLinks(root, clean string) error {
	at := root
	for _, part := range strings.Split(clean, "/") {
		at = filepath.Join(at, part)
		info, err := os.Lstat(at)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s goes through a link in the repository and cannot be written", clean)
		}
	}
	return nil
}
