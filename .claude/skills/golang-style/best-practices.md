# Go Best Practices

Encouraged patterns that have evolved at Google to solve recurring problems.
Distilled from <https://google.github.io/styleguide/go/best-practices>. **Neither
canonical nor strictly normative**: these are strong defaults, not rules; apply
judgment and favor [the principles and decisions](SKILL.md) where they conflict.

## Naming

**Function and method names.** Avoid repeating information already conveyed by
the receiver, the arguments, or the return type. `db.Load(id)` not
`db.LoadFromDatabase(id)`; on a `users` package, `users.Active()` not
`users.ActiveUsers()`.

**Naming conventions.** Functions that return something read like nouns/noun
phrases (`Owner()`, `ParsedConfig()`); functions that do something read like
verbs (`Write()`, `Refresh()`). A boolean reads like a predicate (`IsValid`,
`HasNext`).

**Test double and helper packages.** Put mocks/stubs/fakes for package `foo` in
a `footest` package (the `test` suffix), keeping test scaffolding out of the
production package.

**Shadowing.** Be deliberate with `:=`. *Stomping* (reassigning an existing
variable with `=`) and *shadowing* (declaring a new same-named variable in an
inner scope with `:=`) are different; accidental shadowing of `err` or a return
value is a common bug. `go vet`/linters help; keep `:=` scopes tight.

**Util packages.** Don't create `util`, `helpers`, `common`, `misc`. Name the
package for what it does (`prettyprint`, `ratelimit`); split grab-bags into
purposeful packages.

## Package size

There's no fixed limit; judge by cohesion. Group code that changes together and
shares a clear responsibility; split when a package accretes unrelated concerns
or its name stops describing it. Prefer a few well-named files over one giant
file or a sprawl of one-function files.

## Imports

**Protobuf / gRPC stubs.** Import generated proto packages with a `pb` suffix
and a descriptive prefix (`foopb "path/to/foo_go_proto"`); gRPC stubs with a
`grpc` suffix (`foogrpc`). Keeps generated symbols unambiguous at call sites.

**Import ordering.** Follow the grouping in [decisions.md](decisions.md)
(stdlib / project / proto / side-effect, blank-line separated); `goimports`
enforces it.

## Error handling

**Error structure.** Expose structured errors, exported sentinel values
(`var ErrNotFound = errors.New(...)`) or custom types implementing `error`, so
callers branch with `errors.Is`/`errors.As`, never by matching message text.

**Adding information to errors.** When wrapping, add what the inner error
*doesn't* already know (the operation, the key, the path). Don't restate
information the wrapped error already carries.

**Placement of `%w`.** Put `%w` at the end of the format string so the chain
reads newest-cause to oldest: `fmt.Errorf("load %q: %w", name, err)`.

**Logging errors.** Either return an error or log it, not both, to avoid
duplicate log lines as it propagates. Be mindful of cost and of leaking
sensitive data into logs. Generally the top of the call stack logs once.

**Program initialization.** Initialization failures should return an error up to
`main`, with an actionable message, rather than `log.Fatal` deep in a library.
`main` is the right place to exit.

**Program checks and panics.** Use `log.Fatal` for unrecoverable invariant
violations at startup. A `panic` should not normally cross a package boundary;
when a design intentionally uses panic/recover internally, recover at the
boundary.

**When to panic.** Panic on clear API misuse (as parts of the stdlib do) or as a
package-internal control mechanism with matching `recover` at the boundary.
Never panic as ordinary error handling.

## Documentation

**Conventions.** Document error-prone or non-obvious parameters and fields;
write to the audience that will call the API. Skip the obvious.

**Contexts.** Document any non-standard context behavior; don't document the
obvious (that cancellation aborts, that a cancelled ctx yields an error).

**Concurrency.** State whether a type/function is safe for concurrent use.
Read-only operations may be assumed safe unless noted; anything else must say so.

**Cleanup.** Spell out any cleanup the caller must perform ("the caller must
call Close", "cancel the returned func to release resources").

**Errors.** Document the significant error values or types a function can return,
and whether sentinel errors are values or pointers.

**Preview.** Render docs with a godoc server before/in review to confirm they
read as intended.

**Godoc formatting.** Mind the markup rules: blank line for paragraphs, indent
for verbatim/code blocks, `Example` functions for runnable examples, single-line
headings.

**Signal boosting.** Add a short comment to flag a non-obvious but intentional
construct, e.g. an `if err == nil` (note: *nil*) check, so reviewers don't read
it as a typo.

## Variable declarations

**Initialization.** Prefer `:=` when initializing with a non-zero value
(`count := 3`); reserve `var` for zero-value declarations.

**Zero values.** Use `var x T` when you want the zero value and will fill it
later, especially as the target of `json.Unmarshal` or for an accumulator.

**Composite literals.** Use a composite literal when you know the initial
elements; use zero-value declaration (`var s []T`) for an empty/not-yet-known
collection rather than `[]T{}`.

**Size hints.** Preallocate (`make([]T, 0, n)`, `make(map[K]V, n)`) only when
profiling shows it matters; don't add capacity hints speculatively.

**Channel direction.** Constrain channel direction in signatures where possible
(`<-chan T` receive-only, `chan<- T` send-only); it documents ownership and
catches misuse at compile time.

## Function argument lists

Long parameter lists hurt readability and are error-prone (especially adjacent
same-typed args). Two remedies:

**Option struct.** Gather related arguments into a struct passed as the final
parameter, self-documenting at the call site and extensible without breaking
signatures.

**Variadic options.** For many optional settings with validation, use functional
options: `func New(req Req, opts ...Option)`, each `Option` a function applied to
internal config. Heavier than a struct; use when configurability is genuinely
large.

## Complex command-line interfaces

For multi-command CLIs, use an established library (`subcommands`, `cobra`)
rather than hand-rolling subcommand dispatch; they handle flags, help, and
context plumbing consistently.

## Tests

**Leave testing to the Test function.** Keep assertions and failure reporting in
the `Test*` function (or `t.Helper()` helpers that call `t.Error`/`t.Fatal`),
not in a separate assertion DSL.

**Designing extensible validation APIs.** For reusable acceptance checks, write
blackbox validators that *return an error* rather than taking `*testing.T`, so
they compose and can be used outside tests.

**Use real transports.** For component/integration tests, prefer a real client
talking to a test double (an in-process fake server) over a hand-written mock of
the client: it exercises real serialization and wiring.

**`t.Error` vs `t.Fatal`.** `t.Fatal` for setup that makes the rest pointless;
`t.Error` (then `continue`) inside a table loop so other cases still run, or
`t.Fatal` inside a subtest where only that entry should stop.

**Error handling in test helpers.** A helper that hits a fatal setup error
should call `t.Fatal` (after `t.Helper()`), with a message describing what setup
failed.

**Don't call `t.Fatal` from separate goroutines.** `Fatal`/`FailNow`/`Skip` only
stop the goroutine that calls them; from a spawned goroutine use `t.Error` and
`return`.

**Use field names in struct literals.** Table-driven test cases name their
fields (`{name: "...", input: ..., want: ...}`) for clarity and to survive field
reordering.
