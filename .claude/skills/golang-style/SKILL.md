---
name: golang-style
description: Google Go Style Guide conventions for writing, reviewing, and refactoring Go, covering the five principles, gofmt, MixedCaps and initialism naming, no-Get getters, error strings and early-return error flow, idiomatic API design (accept interfaces, context first, value vs pointer receivers), doc comments, import grouping, and code-review terminology (got/want, cmp.Diff). Apply whenever authoring or reviewing Go source, or giving Go code-review feedback.
---

# Go Style

Encodes Google's [Go Style Guide](https://google.github.io/styleguide/go/). The
guide has three tiers of authority: the **Style Guide** (canonical, normative,
principles below), **Style Decisions** (normative specifics, see
[decisions.md](decisions.md)), and **Best Practices** (encouraged, not
mandatory, see [best-practices.md](best-practices.md)). When this document is
silent, consult those two; for anything not covered, apply the principles.

`gofmt` settles all whitespace/layout questions mechanically; never argue
formatting that `gofmt` already decides. Everything here is about the choices
`gofmt` *can't* make for you.

## Principles

Listed in priority order. They usually agree; when they conflict, the earlier
one wins, **except** that consistency frequently breaks ties on otherwise
even choices.

1. **Clarity**: the code's purpose and rationale are clear to the reader. Say
   both *what* it does and *why*. The reader's time matters more than the
   writer's.
2. **Simplicity**: accomplish the goal the simplest way. No needless
   abstraction or cleverness; when complexity is unavoidable, make it
   deliberate and documented.
3. **Concision**: high signal-to-noise. Cut repetition, boilerplate syntax,
   opaque names, and abstraction that doesn't earn its keep.
4. **Maintainability**: a future engineer can change it correctly: clear APIs,
   documented assumptions, no needless coupling, good tests.
5. **Consistency**: match the surrounding codebase. Much of style is
   subjective, but, exactly as with `gofmt`, uniformity itself has real
   value, so prefer the local convention over a personal preference.

## Formatting

- **`gofmt` is mandatory** on every source file, generated code included. Tabs
  indent; `gofmt` decides alignment and spacing.
- **No fixed line length.** Don't add line breaks to hit a column count.
  Refactor a too-long line (factor out a variable) rather than wrapping it;
  don't split long strings across lines just to shorten them.
- **Keep signatures and control statements on one line.** If an `if`/`for`/
  `switch` condition or a function signature is getting long, extract operands
  into named variables instead of breaking the line; the names also document
  intent.

```go
// Bad: broken condition is hard to scan.
if user != nil && user.Active && user.Plan == PlanPro &&
    time.Since(user.LastSeen) < 30*24*time.Hour {

// Good: named the predicate.
isEngagedPro := user != nil && user.Active && user.Plan == PlanPro
if isEngagedPro && time.Since(user.LastSeen) < 30*24*time.Hour {
```

## Naming

- **`MixedCaps` / `mixedCaps`, never underscores.** Exported identifiers
  capitalize the first letter; unexported don't. (Underscores only in generated
  code, `_test` files, and low-level OS-interop packages.)
- **Initialisms keep uniform case:** `URL`, `url`, `ID`, `userID`, `HTTP`,
  never `Url`, `Id`, `Http`. An exported name starting with an initialism
  capitalizes the whole run: `ServeHTTP`, `HTTPClient`.
- **No `Get` prefix on getters.** A getter for `owner` is `Owner()`, not
  `GetOwner()`. Reserve verbs like `Fetch`/`Compute` for work that actually
  happens (I/O, calculation).
- **Receiver names are 1–2 letters**, an abbreviation of the type, and
  **consistent across every method** of that type. Never `self`/`this`/`me`.
- **Constants use MixedCaps**, named for their role, not their value. No
  `ALL_CAPS`, no `kMaxRetries`. `MaxRetries`, not `MAX_RETRIES`.
- **Name length scales with scope.** Single letters are fine for tiny scopes
  (`i` index, `r io.Reader`, the receiver); widely-visible identifiers need
  descriptive names.
- **Avoid stutter and repetition.** Package context is part of the name:
  `http.Server`, not `http.HTTPServer`; `r.Read`, not `r.ReadFromReader`. Drop
  type info that the type already carries (`users []*User`, not
  `userSlice []*User`).
- **Package names** are short, lowercase, single-word, unbroken (`tabwriter`,
  not `tab_writer` or `tabWriter`). Never name a package `util`, `helper`,
  `common`, or `base`: name it for what it provides.

## Errors

- **`error` is the last return value;** `nil` means success. Return concrete,
  inspectable error values, sentinels (`var ErrNotFound = errors.New(...)`) or
  custom types, so callers test with `errors.Is`/`errors.As` rather than
  string-matching.
- **Error strings: lowercase, no trailing punctuation** (they get wrapped into
  larger messages). Exception: start with an exported name, proper noun, or
  acronym if that's the real first word.

```go
// Bad
return fmt.Errorf("Failed to open config file.")
// Good
return fmt.Errorf("open config %q: %w", path, err)
```

- **Wrap with `%w` at the end of the string** to preserve the chain
  newest-to-oldest. **Add context the underlying error lacks; don't duplicate
  what it already says.**
- **Check errors immediately and return early.** Keep the happy path
  unindented; don't bury it in an `else`.

```go
// Bad
if err == nil {
    // ... long happy path nested here ...
} else {
    return err
}

// Good
if err != nil {
    return fmt.Errorf("load partner: %w", err)
}
// ... happy path at top indent ...
```

- **Never silently discard an error with `_`** unless you genuinely don't care
  and a comment says why.
- **No in-band errors.** Don't signal failure with `-1`, `""`, or `nil`;
  return an extra `error` or `bool` (the comma-ok idiom) so callers must handle
  it.
- **Let the caller decide whether to log.** Either return the error or log it,
  not both: double-logging is noise. Library code propagates; `main` decides.

## Idiomatic API design

- **Accept interfaces, return concrete types.** Define interfaces where they're
  *consumed*, kept small (one or two methods). Don't ship a big interface from
  the producer side "in case someone needs it."
- **Synchronous by default.** Return results directly; let the caller add a
  goroutine if they want concurrency. Synchronous functions are easier to test
  and reason about.
- **`context.Context` is the first parameter, named `ctx`.** Never store a
  context in a struct; never define a custom context type. (Exceptions: HTTP
  handlers use `req.Context()`; some streaming-RPC methods.)
- **Receiver type:** use a pointer receiver when the method mutates the
  receiver or the struct holds a `sync.Mutex` or other non-copyable field; a
  value receiver for small immutable values. Be consistent across a type's
  method set. **Never copy a struct that contains a `sync.Mutex`.**
- **Prefer `any` over `interface{}`** in new code. Use the **`%q`** verb for
  quoted strings in messages: it handles empty and control characters cleanly.
- **Reserve `panic` and `MustXxx` for init-time and bugs.** Normal failure
  paths return `error`. `MustParse`-style helpers belong in package
  initialization or test helpers, not request handling.
- **Tame long argument lists** with an options struct (passed last) or
  functional options; don't grow a signature to six positional params.

## Documentation

- **Every exported name gets a doc comment**, written as full sentences and
  **starting with the name** it documents: `// Server handles ...`,
  `// Parse returns ...`.
- **One package comment per package**, directly above a `package` clause with
  no blank line between.
- **Document the non-obvious:** whether a type/method is safe for concurrent
  use, any cleanup the caller must perform (e.g. "caller must Close"), and
  significant error values or types returned.

## Imports

- **Group and blank-line-separate** in order: standard library, then
  project/third-party, then protobuf, then side-effect (`_`) imports. `goimports`
  handles this.
- **No dot imports** (`import . "fmt"`); they hide where symbols come from.
- **Blank (side-effect) imports only in `main` packages and tests**: never in
  a library, where they'd force the dependency on every importer.
- **Rename imports only** to resolve a collision or strip an underscore from a
  generated package name.

## Testing

The `golang:testing` skill is the authoritative source for *this repo's* test
conventions: the `-short` integration guard, `t.Parallel()` placement, the
`newTestServer`/`humaReq` handler harness, and cross-tenant tests. Follow it
first. The points below are the Go style guide's general testing decisions; they
align with `golang:testing` and apply everywhere.

- **No assertion libraries** (`testify`, `gomega`). Use the stdlib plus
  `cmp` for comparisons and `fmt` for messages.
- **Failure messages identify the function and inputs, and report got before
  want:**

```go
got := Normalise(tc.input)
if got != tc.want {
    t.Errorf("Normalise(%q) = %q, want %q", tc.input, got, tc.want)
}
```

- **Compare with `cmp.Equal` / `cmp.Diff`, not `reflect.DeepEqual`.** For
  structs, diff the whole value rather than hand-checking fields; print the diff:

```go
if diff := cmp.Diff(want, got); diff != "" {
    t.Errorf("Build() mismatch (-want +got):\n%s", diff)
}
```

- **Prefer `t.Error` to keep going** and report multiple failures in one run;
  use `t.Fatal` only when continuing is pointless (failed setup, or a nil that
  the next lines would dereference).
- **Never call `t.Fatal` (or `FailNow`/`Skip`) from a goroutine other than the
  test's own**: it only stops the calling goroutine. Use `t.Error` and
  `return` instead.
- **Use field names in table-test struct literals** for clarity and
  resilience to field reordering.

## References

- [decisions.md](decisions.md): the full **Style Decisions** reference
  (normative specifics, topic by topic).
- [best-practices.md](best-practices.md): the full **Best Practices**
  reference (encouraged patterns).
- Upstream: https://google.github.io/styleguide/go/
