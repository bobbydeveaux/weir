package engine

import (
	"context"
	_ "embed" // for the queries in sql/
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// This file holds the read side of the engine: what a console or an
// application needs to show workflows, runs and usage. Each method returns
// JSON built by Postgres, so the shapes are defined by the queries below.

// list runs a query and returns its rows as a JSON array.
func (e *Engine) list(ctx context.Context, query string, args ...any) (json.RawMessage, error) {
	var out string
	err := e.pool.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(q)), '[]'::jsonb)::text FROM (`+query+`) q`, args...).Scan(&out)
	return json.RawMessage(out), err
}

// one runs a query that returns a single row and returns it as a JSON object.
func (e *Engine) one(ctx context.Context, what, query string, args ...any) (json.RawMessage, error) {
	var out string
	err := e.pool.QueryRow(ctx, `SELECT to_jsonb(q)::text FROM (`+query+`) q`, args...).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%s: %w", what, ErrNotFound)
	}
	return json.RawMessage(out), err
}

//go:embed sql/definitions.sql
var definitionsSQL string

// Definitions lists every workflow with its live version and how it has been used.
func (e *Engine) Definitions(ctx context.Context) (json.RawMessage, error) {
	return e.list(ctx, definitionsSQL, e.workspace)
}

//go:embed sql/definition.sql
var definitionSQL string

// Definition returns one workflow: its versions, its aliases, and the source
// and parsed form of one version. Version 0 means the live one.
func (e *Engine) Definition(ctx context.Context, namespace, name string, version int) (json.RawMessage, error) {
	return e.one(ctx, "workflow "+namespace+"/"+name, definitionSQL, e.workspace, namespace, name, version)
}

// RunFilter narrows a list of runs. Empty fields match everything.
type RunFilter struct {
	Namespace, Name, Status, Requester string
	// Limit is the most runs to return. Zero means 50; the most is 200.
	Limit int
}

//go:embed sql/runs.sql
var runsSQL string

// Runs lists runs, newest first.
func (e *Engine) Runs(ctx context.Context, f RunFilter) (json.RawMessage, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	if f.Limit > 200 {
		f.Limit = 200
	}
	return e.list(ctx, runsSQL, e.workspace, f.Namespace, f.Name, f.Status, f.Requester, f.Limit)
}

//go:embed sql/run_record.sql
var runRecordSQL string

// RunRecord returns what a run's steps did beyond their outputs: every model
// call and every tool call, each tied to its step.
func (e *Engine) RunRecord(ctx context.Context, runID string) (json.RawMessage, error) {
	return e.one(ctx, "run "+runID, runRecordSQL, runID, e.workspace)
}

//go:embed sql/templates.sql
var templatesSQL string

// Templates lists every template with its latest version.
func (e *Engine) Templates(ctx context.Context) (json.RawMessage, error) {
	return e.list(ctx, templatesSQL, e.workspace)
}

//go:embed sql/template_versions.sql
var templateVersionsSQL string

// TemplateVersions returns every version of one template, newest first.
func (e *Engine) TemplateVersions(ctx context.Context, key string) (json.RawMessage, error) {
	return e.one(ctx, "template "+key, templateVersionsSQL, e.workspace, key)
}

//go:embed sql/connections.sql
var connectionsSQL string

// Connections lists the named third parties. Secrets are never returned.
func (e *Engine) Connections(ctx context.Context) (json.RawMessage, error) {
	return e.list(ctx, connectionsSQL, e.workspace)
}

// The usage summary counts the same runs, and the same model calls, in
// several places. Each is written once, as a part, and put in wherever
// usage.sql names it.
var (
	//go:embed sql/usage.sql
	usageTemplateSQL string
	//go:embed sql/usage_runs.part.sql
	usageRunsSQL string
	//go:embed sql/usage_calls.part.sql
	usageCallsSQL string

	usageSQL = strings.NewReplacer(
		"{{runs}}", strings.TrimSpace(usageRunsSQL),
		"{{calls}}", strings.TrimSpace(usageCallsSQL),
	).Replace(usageTemplateSQL)
)

// Usage sums what has been run and spent over the last days days, for one
// namespace or, when namespace is empty, for everything.
func (e *Engine) Usage(ctx context.Context, namespace string, days int) (json.RawMessage, error) {
	if days <= 0 {
		days = 30
	}
	if days > 366 {
		days = 366
	}
	return e.one(ctx, "usage", usageSQL, e.workspace, namespace, days)
}
