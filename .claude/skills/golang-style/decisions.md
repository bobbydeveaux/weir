# Go Style Decisions

The normative specifics behind [SKILL.md](SKILL.md). Distilled from
<https://google.github.io/styleguide/go/decisions>. Normative but non-canonical:
these resolve concrete choices; the principles in SKILL.md govern anything not
listed.

## Naming

**Underscores.** Go identifiers use `MixedCaps`/`mixedCaps`, never underscores.
The only exceptions are generated code, `_test.go` file/function names
(`TestFoo_Bar`), and low-level OS/cgo interop.

**Package names.** Short, all-lowercase, single unbroken word, no underscores or
mixedCaps: `tabwriter`, `strconv`. Pick something that reads well as a qualifier
at every call site (`bytes.Buffer`). Avoid `util`, `helpers`, `common`,
`models`, `api`: they say nothing.

**Receiver names.** One or two characters, an abbreviation of the type, used
**identically across all of the type's methods**. `func (s *Server)`,
`func (b Buffer)`. Never `self`, `this`, or `me`.

**Constant names.** MixedCaps like any other identifier, named for *role* not
*value* (`MaxPacketSize`, not `SixtyFourK`). No `ALL_CAPS`, no `k`-prefix
(`kMaxUsers`).

**Initialisms.** A run of initials shares one case: `URL`, `ID`, `HTTP`, `API`,
`gRPC`. So `urlPony` or `URLPony`, never `UrlPony`; `appID`, never `appId`;
`ServeHTTP`, `xmlHTTPRequest`. Two adjacent initialisms each keep their own
casing (`gRPCAPI`).

**Getters.** Don't prefix `Get`. The accessor for field `count` is `Count()`.
Use a verb only when real work is done: `ComputeStats()`, `FetchUser(ctx)`.
Setters, when needed, are `SetCount(n)`.

**Variable names.** Length proportional to scope and distance from declaration.
A loop index is `i`; a value used across a long function needs a real name.
Shorter is better *when still clear*; clarity always wins over brevity.

**Single-letter variables.** Fine for loop/index vars, receivers, and
type-conventional readers/writers (`r io.Reader`, `w io.Writer`). Avoid them for
anything that outlives a few lines or whose meaning isn't obvious from type.

**Repetition.** Eliminate redundancy across: package + symbol (`http.Server`,
not `http.HTTPServer`); variable + type (`var users []*User`, not
`var userSlice`); variable + surrounding scope; method + arguments
(`db.Load(id)`, not `db.LoadFromDB(id)`).

## Commentary

**Comment line length.** No hard limit, but wrap prose around 80–100 columns so
it stays readable in narrow views and side-by-side diffs.

**Doc comments.** Every exported (top-level) name has one. It begins with the
name and is a complete, punctuated sentence: `// Decode reads ...`. This makes
godoc read correctly.

**Comment sentences.** Full comments are capitalized and end with a period.
Short end-of-line annotations on a field/case may be sentence fragments.

**Examples.** Prefer runnable `Example` functions in `_test.go` (they appear in
godoc and are compiled/run); fall back to a commented snippet only when a
runnable example isn't feasible.

**Named result parameters.** Name results only when they clarify intent (e.g.
disambiguating two `int` returns) or when documentation needs to refer to them.
Don't name them just to repeat the type, and avoid them as an excuse for naked
returns in long functions.

**Package comments.** Exactly one per package, directly above the `package`
clause with no intervening blank line. For multi-file packages, put it on one
file (conventionally `doc.go` or the primary file).

## Imports

**Import renaming.** Rename only to avoid a name collision or to remove an
underscore from a generated package. Otherwise keep the natural name and keep it
consistent across the codebase.

**Import grouping.** Standard library first, then everything else, blank-line
separated; further subgroup project / protobuf / side-effect imports. Let
`goimports` order and group them.

**Blank imports.** `import _ "pkg"` (for side effects like driver registration)
belongs only in `main` packages and tests, never in a library, where it would
silently impose the dependency on all importers.

**Dot imports.** `import . "pkg"` is forbidden: it makes symbol origins
invisible and breaks tooling.

## Errors

**Returning errors.** Use `error` as the final return; `nil` is success.
Return inspectable errors (sentinels via `errors.New`/custom types) so callers
use `errors.Is`/`errors.As` instead of matching strings.

**Error strings.** Lowercase, no trailing punctuation (they get embedded). Begin
uppercase only if the first token is an exported identifier, proper noun, or
acronym.

**Handling errors.** Make a deliberate choice for each error: handle it, return
it (usually wrapped with context), or, at a true program boundary, log-fatal.
Don't drop errors with `_` except in documented, genuinely safe cases.

**In-band errors.** Don't overload a normal return to signal failure (`-1`,
`""`, `nil`). Return a second `error`/`bool` value (comma-ok) so the caller is
forced to consider failure.

**Indenting error flow.** Handle the error in the `if` and return/continue/break;
keep the normal path at the outer indentation rather than inside `else`. Minimal
scope for the `err` variable.

## Language

**Literal formatting.** Use composite literals. Include field names for structs
from other packages (and generally prefer them); they may be omitted for tiny
local structs where order is obvious.

**Matching braces.** On a multi-line literal, the closing brace sits at the same
indentation as the line that opened it, and every element (including the last)
ends with a trailing comma.

**Cuddled braces.** Only place a value on the same line as braces when the
indentation matches and the inner content is a literal or builder, not an
arbitrary variable.

**Repeated type names.** In slice/map literals of a single type, omit the
per-element type name (`[]T{{...}, {...}}`, not `[]T{T{...}, T{...}}`). Restore
it only when distance/complexity hurts clarity.

**Zero-value fields.** Omit struct fields left at their zero value when the
result is still clear, common in options structs and table-driven test cases.

**Nil slices.** Prefer a `nil` slice over `[]T{}` for an empty local; they
behave identically for `len`, `append`, and ranging. Don't design APIs that make
callers distinguish nil from empty.

**Indentation confusion.** Don't break a line so its continuation aligns with an
indented block below it; keep visual separation between a wrapped expression and
the body it precedes.

**Function formatting.** Keep a signature on one line; if it's too long, factor
arguments/results into named types rather than wrapping the signature.

**Conditionals and loops.** Keep `if`/`for`/`switch` headers on one line; lift
complex boolean operands into named variables instead of multi-line conditions.

**Copying.** Don't copy a value whose type (or an embedded field) is unsafe to
copy: anything containing a `sync.Mutex`, or types documented as
non-copyable. Pass a pointer instead. `go vet` catches lock copies.

**Don't panic.** Use `error` for ordinary failures. `panic` is for
programmer-error/invariant violations surfaced in review, not control flow.

**Must functions.** A `MustXxx` that panics on error is acceptable only at
package init or in test helpers (paired with `t.Fatal`-style intent), where a
failure means the program can't sensibly continue. Not in normal runtime paths.

**Goroutine lifetimes.** Every goroutine's exit must be obvious. Provide
cancellation (`context.Context`) and/or join (`sync.WaitGroup`); never start one
whose termination condition is unclear (leak risk).

**Interfaces.** Keep them small and behavior-focused. Define an interface in the
package that *consumes* it, sized to that consumer's needs; don't pre-publish a
broad interface from the implementing package.

**Generics.** Use type parameters only where a real, demonstrated need for
polymorphism exists. Don't reach for them to build clever DSLs or speculative
abstraction.

**Pass values.** Don't take a pointer purely to "avoid copying a few bytes."
Pointers are for mutation of the callee's argument or for genuinely large
structs; small values pass by value.

**Receiver type.** Pointer receiver when the method mutates the receiver, the
struct is large, or it contains a `sync.Mutex`/other non-copyable; value
receiver for small immutable types. Keep the choice uniform across a type's
methods.

**Switch and break.** No `break` at the end of a `case`: Go doesn't fall
through. Use `fallthrough` explicitly on the rare occasion you want it.

**Synchronous functions.** Prefer returning results directly over taking a
callback or returning a channel; callers can wrap with their own goroutine.
Easier to test, no lifetime questions.

**Type aliases.** `type T1 T2` defines a *new* type; `type T1 = T2` is an
*alias* (same type). Use aliases only as a migration aid during a refactor, not
as general API design.

**Use `%q`.** For quoting strings in output/errors, `%q` is clearer and safer
than manual quotes: it escapes and visibly delimits empty/whitespace/control
values.

**Use `any`.** In new code prefer `any` to the equivalent `interface{}`.

## Common libraries

**Flags.** Flag *names* use snake_case; the Go variables holding them use
camelCase. Define flags only in `main` (or `main`-adjacent setup), never as a
package-level side effect in a library.

**Logging.** With a leveled logger, `log.Info(v)` is preferred to
`log.Infof("%v", v)` when there's no actual formatting. Match the codebase's
logger.

**Contexts.** `context.Context` is the first argument (`ctx context.Context`),
passed explicitly, never stored in a struct. Exceptions: HTTP handlers get it
from `req.Context()`; some streaming-RPC server methods; tests.

**Custom contexts.** Never define your own context type or wrap `Context` in a
new interface: it breaks interoperability. Carry request-scoped values via
`context.WithValue` (sparingly) instead.

**crypto/rand.** Never use `math/rand` for keys, tokens, or anything that must
be unpredictable; use `crypto/rand`. `math/rand` is only for non-security
randomness.

## Useful test failures

**Assertion libraries.** Don't build or import one. Use the stdlib `testing`
API plus `cmp` (comparison/diff) and `fmt`.

**Identify the function.** Failure messages name the function under test and the
inputs: `YourFunc(%v) = %v, want %v`.

**Got before want.** Always report the actual value first, then the expected,
using the words "got" and "want" consistently.

**Full structure comparisons.** Compare whole structs/values with a deep
comparison rather than checking fields one at a time.

**Compare stable results.** Assert on semantically stable data, not on formatted
output or string representations that may shift with library/version changes.

**Keep going.** Prefer `t.Error` so one run surfaces several failures; reserve
`t.Fatal` for when later assertions can't meaningfully run.

**Equality comparison and diffs.** Use `cmp.Equal` for equality and `cmp.Diff`
for human-readable differences. Avoid `reflect.DeepEqual` in tests.

**Level of detail.** Scale message detail to the test's complexity: a simple
check needs only got/want; a complex interaction warrants a fuller description
of what failed and why.
