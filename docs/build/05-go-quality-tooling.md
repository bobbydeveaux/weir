# Go quality tooling: lint, vulnerability check, complexity gate and SQL lint

Plan, 2 December 2026. **Every stage is built** (#174 to #186): the files under "The files to add" are in the repository as written here, and the agent hook is wired in. The correctness and mechanical findings are fixed, the code is formatted with gofumpt and gci, no function is over either complexity limit, the longer queries are in `engine/sql/`, and every pull request is linted in full with the pulse gate on. So the files below have moved on from the text here in three ways: `new-from-rev` and `make lint-all` are gone, `make check` and the `lint` job run `make pulse`, and the weekly lint step fails. The floors of stage 7 are in `make pulse` and `scripts/pulse-floors`: 60 for maintainability and 6% for duplication on the whole, and 60 for each package but `agent`, which starts at 53. The plan is #171; building it is #172, a stage at a time.

Today CI checks that the Go is `gofmt`-formatted, that `go vet` is happy, and that every test passes against Postgres. Nothing checks naming, doc comments or error handling beyond that, whether a known vulnerability is reachable from the code, how complex a function has grown, or the SQL. Agents write much of Weir, and an agent follows a style guide more reliably when a tool tells it where it has strayed than when a prompt asks it to.

This page says exactly what to add, with every file in full, the versions and checksums each tool is pinned to, and the order to switch things on in, with the backlog measured today.

## What it adds

| Tool | Version | Checks | Run by |
| --- | --- | --- | --- |
| [golangci-lint](https://golangci-lint.run) | v2.15.0 | `.golangci.yml`: gofumpt and gci formatting; revive naming, doc comment, error and context rules; staticcheck (every check, including ST1000 to ST1023); errorlint, errname, gocyclo (15), gocognit (20), dupl, godot, misspell (UK) and nolintlint | `make lint` |
| [gofumpt](https://github.com/mvdan/gofumpt) | v0.12.0 | The formatter golangci-lint v2.15.0 uses, on its own for the agent hook | the hook |
| [govulncheck](https://go.dev/doc/security/vuln/) | v1.10.0 | Known vulnerabilities in the standard library and the modules Weir requires, failing only on those the code can reach, from the public database at vuln.go.dev | `make vuln` |
| [pulse](https://github.com/bobbydeveaux/pulse) | commit `bc853dba06fb0256b83450759ad5f91d1b725dff` | Cyclomatic complexity of 15 and cognitive complexity of 20 per function, tests left out (`.pulseignore`); later, maintainability and duplication floors | `make pulse` |
| [sqlfluff](https://sqlfluff.com) | 4.5.0, image digest pinned | New migrations, dialect `postgres`, in Weir's own layout (`.sqlfluff`) | `make sqllint` |

## Where Weir stands

Measured on 2 December 2026 on `main` at `52da8f0`, with the files below in a scratch copy (none of them committed), on Go 1.27.3 unless it says otherwise.

### golangci-lint, the whole codebase

With `new-from-rev` taken out, so every finding counts, and one finding per linter per line:

| Linter | Findings | In production code | In tests | What fixes it |
| --- | ---: | ---: | ---: | --- |
| gofumpt | 49 | 23 | 26 | `make fmt`, mechanical |
| gocognit (over 20) | 42 | 42 | (not checked) | refactoring |
| gocyclo (over 15) | 34 | 34 | (not checked) | refactoring |
| godot | 23 | 23 | 0 | `golangci-lint run --fix`, mechanical |
| errcheck | 4 | 0 | 4 | a real fix: an unchecked `Rollback`, `io.Copy` and `io.WriteString` |
| errorlint | 2 | 2 | 0 | `fmt.Errorf("%w: %v", …)` in `engine/drafts.go` and `worker/tools.go`: wrap both errors, or say why not |
| gci | 2 | 1 | 1 | mechanical |
| staticcheck | 2 | 1 | 1 | QF1001 (De Morgan) in `worker/githubchecks.go`; QF1002 (tagged switch) in a test |
| errname | 1 | 1 | 0 | `worker.notYet` becomes `notYetError` |
| revive | 1 | 0 | 1 | `context-as-argument` in a test helper |
| unused | 1 | 0 | 1 | an unused field in a test |
| dupl, misspell, revive `exported` | 0 | | | |
| **Total** | **161** | | | |

gocyclo and gocognit together flag **46 functions**: 17 in `engine`, 12 in `worker`, 6 in `spec`, 4 in `api`, 3 in `runner`, 2 in `cmd/weir`, and one each in `internal/archive` and `internal/secrets`. The largest are `worker.RegisterGitHubTools` (cyclomatic 43), `spec.Definition.Validate` and `spec.validateAI` (cognitive 52), and `cmd/weir`'s `app.serve` (cognitive 47).

Three things the configuration already accounts for, so they are not in the table:

- **misspell** found 17, every one a name that belongs to someone else: the MCP methods `initialize` and `notifications/initialized` (10), Google's `Metadata-Flavor` header (4), and HTTP's 401 `Unauthorized` (3). They are in `ignore-rules`.
- **staticcheck ST1005** found 7 error strings that start with a capital, every one a proper noun: "Weir could not be reached", "Cloud Run said 403". The Google style guide allows that; ST1005 cannot tell, so one exclusion matches exactly those two names.
- **revive `exported`** found nothing: every exported name already has a doc comment that starts with it.

With `new-from-rev: origin/main` left in, as it will be at first, a branch with no Go changes has no findings.

### pulse

| | Production code (`.pulseignore` below) | Everything |
| --- | --- | --- |
| Go files, lines of code | 59 files, 12,844 | 116 files, 23,533 |
| Average cyclomatic, cognitive | 5.9, 5.0 | 6.9, 6.0 |
| Duplication | 5.5% | 8.3% |
| Maintainability | 65.7 (B) | 60.4 (B) |
| `pulse gate --max-ccn 15 --max-cognitive 20` | **fails: 41 functions** (34 over the cyclomatic limit, 24 over the cognitive) | fails: 94 functions |

The 41 by package: `engine` 14, `worker` 11, `spec` 6, `api` 4, `cmd/weir` 2, `runner` 2, `internal/archive` 1, `internal/secrets` 1. pulse and gocyclo count slightly differently, so their lists overlap but are not the same; both limits have to be met.

Maintainability by package, production code only:

| Package | Lines | Maintainability | Duplication |
| --- | ---: | --- | ---: |
| `agent` | 176 | 53.9 (C) | 0.0% |
| `api` | 1,438 | 63.1 (B) | 3.2% |
| `blob` | 228 | 76.6 (B) | 0.0% |
| `cmd/weir` | 827 | 71.3 (B) | 7.3% |
| `engine` | 3,755 | 65.4 (B) | 6.4% |
| `internal` | 784 | 61.2 (B) | 0.0% |
| `runner` | 787 | 67.4 (B) | 4.0% |
| `spec` | 1,330 | 62.7 (B) | 0.0% |
| `worker` | 3,519 | 57.7 (C) | 6.6% |

### govulncheck

The answer depends on the Go that builds Weir, because most findings are in the standard library.

| Go | Reachable from Weir's code | Present but not reachable |
| --- | --- | --- |
| 1.26.0, what CI's `setup-go` installs today from `go 1.26.0` in `go.mod` | **38**, all in the standard library (`net/http`, `crypto/tls`, `crypto/x509`, `html/template` and others) | 10 in imported packages, 1 in a required module |
| 1.26.11, the newest 1.26 release, which the images get from `golang:1.26-bookworm` | **0** | 1 in a required module |
| 1.27.3 | 1 (GO-2026-6859, `net/http`, fixed in 1.27.4) | 1 in a required module |

The one in a required module is GO-2026-5932, `golang.org/x/crypto/openpgp`, which Weir does not import. So the images are clean, but the tests run on a Go with 38 known, reachable vulnerabilities. The CI job below runs on the newest 1.26 release, as the images do.

### SQL

- **Migrations:** 20 files. sqlfluff with its defaults reports 321 findings in 16 of them, nearly all about layout: 209 on spacing, most of them the aligned columns Weir writes on purpose, and 52 lines over its default 80 characters. With `.sqlfluff` below, which accepts Weir's layout, 42 findings remain in 10 files, mostly the indentation of continued lines. Every one is in a migration already on `main`, and those are never edited, so `.sqlfluffignore` leaves them out and only new migrations are linted.
- **Queries in Go:** about 170 string literals in 21 files, 532 lines in all, nearly all in `engine` (`transitions.go` 58, `engine.go` 25, `drafts.go` 12, `views.go` 10). Most are one or two lines. 54 are five lines or more, and the longest are the read models in `engine/views.go` (up to 26 lines). Some are put together from parts: `engine/files.go` wraps `latestFiles`, and `engine/views.go` wraps a query in `list` and `one`. sqlfluff cannot see any of them while they are Go strings.

## The tools, and how each is pinned

Every tool is run through a script in `scripts/`, as OpenSpec already is (`scripts/openspec`): the script holds the version, builds or fetches it once, and runs it. Nobody installs anything by hand, and a laptop and CI get the same answer.

| Tool | Pinned to | How it is checked |
| --- | --- | --- |
| golangci-lint | `github.com/golangci/golangci-lint/v2@v2.15.0` | `h1:w94zf8HAYI7hm3164kwKsvZRuqXvY+YxeFoTbu1OLg8=`, and `h1:/FRI304IxqDVhX2o3ZZ0qp8Vvz8egJdzCY5A4GjvmTU=` for its `go.mod` |
| gofumpt | `mvdan.cc/gofumpt@v0.12.0` | `h1:1Lbudkz2kpM9Cjz2pL4M19u7q+GaEhCTNf7N9mfpcho=`, and `h1:SmBHHrljiZu/uoypeKup3rFzP6eoC9UwCp2iH5E3jZA=` for its `go.mod` |
| govulncheck | `golang.org/x/vuln@v1.10.0` | `h1:W/Im35AGknunDiqBysVe9VoMfaeTJE7lptrD+1s//aE=`, and `h1:kNpckBWtSQiR+USd0ZgdhJCCWf/ZXOl1+n3Wybcj8eE=` for its `go.mod` |
| pulse | commit `bc853dba06fb0256b83450759ad5f91d1b725dff` of `github.com/bobbydeveaux/pulse` | the checkout must be that commit; its dependencies are checked against its `go.sum` |
| sqlfluff | `sqlfluff/sqlfluff:4.5.0@sha256:8a408e8f236e922fc128e06d634c74f4c683394970c8ffc5d44100a341e3adf0` | Docker refuses an image whose digest differs |

- **The Go tools** come from the public module proxy with `go mod download`, which already checks each module against the public checksum database. The script then compares the two `h1:` hashes with the ones written in it, which are those the checksum database publishes (`https://sum.golang.org/lookup/<module>@<version>`). So a new version cannot arrive without a change to the script, and the change shows the new hashes for review. The tool's own dependencies are checked against its `go.sum` by `go install`.
- **pulse is built from source,** from a pinned commit, because `go install github.com/bobbydeveaux/pulse/app/cmd/pulse@<commit>` does not work: `app/go.mod` names its module `github.com/bobbydeveaux/pulse`, not `.../pulse/app`.
- **sqlfluff runs in its published image,** pinned by the digest of its multi-platform index, so nobody needs Python. The repository is mounted read-only and the container gets no network.
- **govulncheck reads vuln.go.dev,** the public Go vulnerability database, directly. Nothing in between.
- **Moving a tool to a new version** is a pull request of its own that changes the version and its hashes together, with the new hashes taken from the checksum database (or `docker buildx imagetools inspect` for the image), never from the download being checked.

## The files to add

### `.golangci.yml`

At the root, beside `go.mod`.

```yaml
# golangci-lint v2 configuration for Weir (#172).
#
# Enforces the golang-style skill (.claude/skills/golang-style) with tools,
# not by prompt and review alone. Run it as `make lint`: scripts/go-tool
# builds golangci-lint v2.15.0, checked against its pinned checksum, so a
# laptop and CI run the same version.
#
# issues.new-from-rev: origin/main reports only findings on lines a branch
# changes, so a pull request cannot add any while the existing backlog is
# paid down. It is removed once the backlog is gone, as
# docs/build/05-go-quality-tooling.md says. `make lint-all` shows everything.
version: "2"

run:
  # Paths are relative to the repository, wherever the config is read from
  # (make lint-all reads a copy in bin/).
  relative-path-mode: gitroot

linters:
  # standard: errcheck, govet, ineffassign, staticcheck, unused.
  default: standard
  enable:
    - revive
    - errorlint
    - errname
    - gocyclo
    - gocognit
    - dupl
    - godot
    - misspell
    - nolintlint

  settings:
    revive:
      # Only the rules listed run. The style guide's no-Get rule has no revive
      # equivalent (get-return only checks that a Get function returns
      # something), so a Get prefix is still left to review.
      rules:
        - name: var-naming # MixedCaps, initialisms (ID, URL, HTTP)
        - name: receiver-naming # short, consistent, never self or this
        - name: exported # a doc comment on every exported name, starting with it
        - name: error-strings # lower case, no trailing punctuation
        - name: error-naming # ErrFoo for sentinels, FooError for types
        - name: error-return # error is the last result
        - name: context-as-argument # ctx context.Context first
        - name: indent-error-flow # early return, no else after return
        - name: unexported-return # exported functions do not return unexported types
        - name: get-return # the nearest revive has to no-Get; see above
        - name: blank-imports # side-effect imports only in main and tests
        - name: dot-imports
        - name: use-any # any over interface{}

    staticcheck:
      # all includes the stylecheck checks ST1000 to ST1023 (package comments,
      # receiver names, initialisms, error strings, doc comment form), several
      # of which golangci-lint leaves off by default.
      checks:
        - all

    gocyclo:
      min-complexity: 15 # the same limit as the pulse gate's --max-ccn

    gocognit:
      min-complexity: 20 # the same limit as the pulse gate's --max-cognitive

    dupl:
      threshold: 150 # tokens; golangci-lint's default

    godot:
      scope: declarations
      capital: true

    misspell:
      locale: UK
      # US spellings that are other people's names, not Weir's prose: the MCP
      # methods "initialize" and "notifications/initialized", Google's
      # Metadata-Flavor header, and HTTP's 401 Unauthorized.
      ignore-rules:
        - initialize
        - initialized
        - flavor
        - unauthorized

    nolintlint:
      require-explanation: true # //nolint:foo // why
      require-specific: true # names the linter, never a bare //nolint
      allow-unused: false

  exclusions:
    generated: lax
    presets:
      - common-false-positives
      - std-error-handling
    rules:
      # Complexity and duplication are measured on production code, as the
      # pulse gate is (.pulseignore); table tests are long by design, and
      # blob/blobtest is the shared test suite every file store runs.
      - path: (_test\.go$|blob/blobtest/)
        linters:
          - gocyclo
          - gocognit
          - dupl
      # An error that starts with a proper noun keeps its capital: "Weir could
      # not be reached", "Cloud Run said 403". ST1005 cannot tell a name from
      # a capitalised word.
      - linters:
          - staticcheck
        text: "ST1005:"
        source: '(errors\.New|fmt\.Errorf)\("(Weir|Cloud Run) '

formatters:
  enable:
    - gofumpt
    - gci
  settings:
    gofumpt:
      module-path: github.com/bobbydeveaux/weir
    gci:
      # The standard library, then third parties, then Weir itself.
      sections:
        - standard
        - default
        - prefix(github.com/bobbydeveaux/weir)

issues:
  new-from-rev: origin/main
  max-issues-per-linter: 0
  max-same-issues: 0
  # A function over both complexity limits is reported by both linters, not
  # one, so the counts are honest.
  uniq-by-line: false
```

Two settings differ from golangci-lint's usual output, on purpose. `uniq-by-line: false` reports a function over both complexity limits once for each, so the counts above are honest. `relative-path-mode: gitroot` keeps paths relative to the repository when `make lint-all` reads a copy of the file from `bin/`.

### `.pulseignore`

```text
# What the pulse gate leaves out: one glob, or a directory ending in /, per
# line. Complexity is measured on production code, as .golangci.yml measures
# it: table tests are long by design, blob/blobtest is the shared test suite
# every file store runs, and .github/ holds shell, not Go.
*_test.go
blob/blobtest/
.github/
```

pulse reads only the `.pulseignore` in the directory it is given, so this applies when the gate runs on the whole repository. See stage 7 for running it per package.

### `.sqlfluff` and `.sqlfluffignore`

```ini
# sqlfluff for Weir's SQL: the migrations, and later the queries in
# engine/sql/. Postgres, upper-case keywords, and Weir's own layout: columns
# in a CREATE TABLE line up, so the space before a type or a constraint is
# not checked.
[sqlfluff]
dialect = postgres
max_line_length = 120
# RF04: Weir's columns are called name, type, status and key, which are
# keywords somewhere in SQL and fine in Postgres.
exclude_rules = RF04

[sqlfluff:indentation]
tab_space_size = 4

[sqlfluff:layout:type:data_type]
spacing_before = any

[sqlfluff:layout:type:column_constraint_segment]
spacing_before = any

[sqlfluff:rules:capitalisation.keywords]
capitalisation_policy = upper
```

```text
# A released migration is never edited (CLAUDE.md), so it is not linted:
# these are the twenty on main when sqlfluff was added. Every migration after
# them is linted. Never add a new one here.
engine/store/migrations/0000[1-9]_*.sql
engine/store/migrations/0001[0-9]_*.sql
engine/store/migrations/00020_*.sql
```

The first migration after these, `00021_…`, is the first one sqlfluff checks. Checked against a scratch migration: lower-case keywords fail it; aligned columns pass.

### `scripts/go-tool`

```sh
#!/bin/sh
# Runs a Go quality tool at the version this repository is checked against,
# so that nobody needs it installed and everyone, CI included, gets the same
# answer: ./scripts/go-tool golangci-lint run ./...
#
# Each tool is built once into bin/tools/<tool>-<version>-<go version>/ (bin/
# is ignored by git), so a new Go builds the tools again: one built with an
# older Go cannot read a module that needs a newer one. A module is built only after `go mod download` has returned exactly
# the h1: hashes pinned here, the ones the checksum database publishes for
# that version (https://sum.golang.org/lookup/<module>@<version>); its own
# dependencies are then checked against its go.sum by `go install`. pulse is
# built from a pinned commit of its repository: `go install
# github.com/bobbydeveaux/pulse/app/cmd/pulse@<commit>` does not work,
# because app/go.mod names its module github.com/bobbydeveaux/pulse.
#
# To move a tool to a new version, change its version and both hashes
# together, in a pull request of their own.
#
# Exit 75 means the tool could not be fetched or built (no network, say), as
# distinct from whatever the tool itself exits with. A module whose hashes
# are not the pinned ones is exit 1: that is never a reason to carry on.
set -eu
[ $# -ge 1 ] || { echo "usage: $0 golangci-lint|gofumpt|govulncheck|pulse [args...]" >&2; exit 2; }
tool=$1
shift
root=$(cd "$(dirname "$0")/.." && pwd -P)

case "$tool" in
golangci-lint)
	mod=github.com/golangci/golangci-lint/v2 pkg=cmd/golangci-lint version=v2.15.0
	sum="h1:w94zf8HAYI7hm3164kwKsvZRuqXvY+YxeFoTbu1OLg8= h1:/FRI304IxqDVhX2o3ZZ0qp8Vvz8egJdzCY5A4GjvmTU="
	;;
gofumpt)
	# The formatter golangci-lint v2.15.0 uses, on its own for the agent hook.
	mod=mvdan.cc/gofumpt pkg= version=v0.12.0
	sum="h1:1Lbudkz2kpM9Cjz2pL4M19u7q+GaEhCTNf7N9mfpcho= h1:SmBHHrljiZu/uoypeKup3rFzP6eoC9UwCp2iH5E3jZA="
	;;
govulncheck)
	mod=golang.org/x/vuln pkg=cmd/govulncheck version=v1.10.0
	sum="h1:W/Im35AGknunDiqBysVe9VoMfaeTJE7lptrD+1s//aE= h1:kNpckBWtSQiR+USd0ZgdhJCCWf/ZXOl1+n3Wybcj8eE="
	;;
pulse)
	repo=https://github.com/bobbydeveaux/pulse.git version=bc853dba06fb0256b83450759ad5f91d1b725dff
	;;
*)
	echo "go-tool: no tool called $tool" >&2
	exit 2
	;;
esac

cannot() {
	echo "go-tool: $*" >&2
	exit 75
}
gover=$(cd "$root" && go env GOVERSION 2>/dev/null) || cannot "$tool cannot be built: there is no go on PATH"
dir="$root/bin/tools/$tool-$version-$gover"
bin="$dir/$tool"
if [ ! -x "$bin" ]; then
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	if [ "$tool" = pulse ]; then
		git init -q "$tmp/src"
		git -C "$tmp/src" fetch -q --depth 1 "$repo" "$version" || cannot "pulse could not be fetched from $repo; not built"
		git -C "$tmp/src" checkout -q FETCH_HEAD
		got=$(git -C "$tmp/src" rev-parse HEAD)
		[ "$got" = "$version" ] || { echo "go-tool: pulse checkout is $got, pinned $version; not built" >&2; exit 1; }
		mkdir -p "$dir"
		(cd "$tmp/src/app" && go build -trimpath -o "$bin" ./cmd/pulse) || cannot "pulse could not be built"
	else
		# The download on its own first, so that one that fails is not
		# reported as a module with the wrong hashes.
		json=$(cd "$tmp" && go mod download -json "$mod@$version") || {
			printf '%s\n' "$json" >&2
			cannot "$mod@$version could not be downloaded; not installed"
		}
		got=$(printf '%s\n' "$json" | awk -F'"' '$2 == "Sum" || $2 == "GoModSum" { printf "%s%s", sep, $4; sep = " " }')
		[ "$got" = "$sum" ] || { echo "go-tool: $mod@$version hashes to '$got', pinned '$sum'; not installed" >&2; exit 1; }
		mkdir -p "$dir"
		(cd "$tmp" && GOBIN="$dir" go install "$mod${pkg:+/$pkg}@$version") || cannot "$mod@$version could not be built; not installed"
	fi
	rm -rf "$tmp"
	trap - EXIT
fi
exec "$bin" "$@"
```

Tried on 2 December 2026: each tool built and ran, and a hash changed by one character stopped the install with `hashes to '…', pinned '…'; not installed` (exit 1). With the module proxy unreachable it said the download failed and exited 75, which the agent hook takes as "not checked", not as a finding.

### `scripts/sqlfluff`

```sh
#!/bin/sh
# Runs sqlfluff at the version this repository is checked against: its
# published image, pinned by digest, so that nobody needs Python and everyone,
# CI included, gets the same answer. The repository is mounted read-only and
# the container has no network: ./scripts/sqlfluff lint
#
# To move to a new version, change the tag and the digest together (the
# digest of the multi-platform index, from `docker buildx imagetools inspect
# sqlfluff/sqlfluff:<tag>`), in a pull request of its own.
set -eu
image=sqlfluff/sqlfluff:4.5.0@sha256:8a408e8f236e922fc128e06d634c74f4c683394970c8ffc5d44100a341e3adf0
root=$(cd "$(dirname "$0")/.." && pwd -P)
exec docker run --rm --network none -v "$root:/sql:ro" -w /sql "$image" "$@"
```

### `Makefile`

New variables and targets, and `check` runs three of them. The rest of the file is unchanged.

```make
PULSE_MAX_CCN ?= 15
PULSE_MAX_COGNITIVE ?= 20

.PHONY: help up down run migrate build test test-db fmt vet lint lint-all vuln pulse sqllint check spec hooks

lint: ## Lint the Go: new code only, until the backlog is gone (git fetch first)
	./scripts/go-tool golangci-lint run ./...

lint-all: ## Lint the Go: every finding, not only those in new code
	@mkdir -p bin
	@sed '/new-from-rev/d' .golangci.yml > bin/golangci-all.yml
	./scripts/go-tool golangci-lint run -c bin/golangci-all.yml ./...

vuln: ## Known vulnerabilities reachable from the code (govulncheck, vuln.go.dev)
	./scripts/go-tool govulncheck ./...

pulse: ## Complexity per function: cyclomatic 15, cognitive 20, tests left out
	./scripts/go-tool pulse gate . --no-color --skip console \
		--max-ccn $(PULSE_MAX_CCN) --max-cognitive $(PULSE_MAX_COGNITIVE)

sqllint: ## Lint the SQL of new migrations (sqlfluff, in Docker)
	./scripts/sqlfluff lint engine/store/migrations

check: ## What CI runs: formatting, vet, lint, vulnerabilities, the SQL and every test
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed on:"; gofmt -l .; exit 1; }
	go vet ./...
	$(MAKE) lint vuln sqllint
	$(MAKE) test-db
```

- `make check` gains `lint`, `vuln` and `sqllint` in stage 1, and `pulse` in stage 6, once the gate passes. Until then `make pulse` is there to run by hand.
- `make fmt` stayed `gofmt -w .` until stage 3. It is now `./scripts/go-tool golangci-lint fmt ./...` (gofumpt and gci), and the formatting line in `check` is `./scripts/go-tool golangci-lint fmt --diff ./...`. In CI the formatting check moved from the `check` job to the `lint` job, which has the tool built.
- `make vuln` uses the Go on your `PATH`, so on a laptop it reports for the Go you have. CI uses the newest 1.26 release.
- The first run of each target builds its tool into `bin/tools/` (about a minute for golangci-lint); after that it starts at once.

### `.github/workflows/ci.yml`

A new `lint` job, beside `check`, `spec` and `console`, so that lint findings and test failures show separately. Each step runs even if an earlier one failed, so one run reports everything.

```yaml
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          # Full history, so that new-from-rev can compare with origin/main.
          fetch-depth: 0
          persist-credentials: false
      - id: go
        uses: actions/setup-go@v5
        with:
          # The newest 1.26 release, which the images build with
          # (golang:1.26-bookworm), so govulncheck judges the standard
          # library Weir ships. go.mod's "go 1.26.0" stays the minimum.
          go-version: "1.26"
          check-latest: true
      - name: Tools (built once per version, see scripts/go-tool)
        uses: actions/cache@v4
        with:
          path: bin/tools
          key: go-tools-${{ runner.os }}-${{ steps.go.outputs.go-version }}-${{ hashFiles('scripts/go-tool') }}
      - name: golangci-lint (new code only)
        run: make lint
      - name: govulncheck (reachable vulnerabilities)
        if: ${{ !cancelled() }}
        run: make vuln
      - name: sqlfluff (new migrations)
        if: ${{ !cancelled() }}
        run: make sqllint
      - name: pulse (a report until stage 6, then make pulse)
        if: ${{ !cancelled() }}
        run: ./scripts/go-tool pulse check . --no-color --skip console
```

The `check` job's `setup-go` changes the same way (`go-version: "1.26"`, `check-latest: true`), so the tests run on the Go the images ship rather than 1.26.0. The cache key includes the Go version, because a golangci-lint built with an older Go cannot lint a module that needs a newer one. A pull request can read the cache `main` wrote but cannot write to it.

Once the `lint` job is green on `main`, add it to the checks `main` requires.

### `.github/workflows/quality.yml`

A weekly run. It matters most for govulncheck: a new advisory can name code that has not changed, and nothing else would notice until the next pull request.

```yaml
name: Quality

# Once a week, and on demand: govulncheck, since a new advisory can name code
# that has not changed; and every lint finding and pulse's full report, not
# only what a pull request changed. The plan is in
# docs/build/05-go-quality-tooling.md.
on:
  schedule:
    - cron: "0 6 * * 1"
  workflow_dispatch:

permissions:
  contents: read

jobs:
  report:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          persist-credentials: false
      - uses: actions/setup-go@v5
        with:
          go-version: "1.26"
          check-latest: true
      - name: govulncheck (fails the run)
        run: make vuln
      - name: Every lint finding (a report, until stage 6)
        if: ${{ !cancelled() }}
        run: |
          status=0
          make lint-all > "$RUNNER_TEMP/lint.txt" 2>&1 || status=$?
          {
            echo "## golangci-lint, the whole codebase (exit $status)"
            echo '```'
            tail -40 "$RUNNER_TEMP/lint.txt"
            echo '```'
          } >> "$GITHUB_STEP_SUMMARY"
      - name: pulse (a report)
        if: ${{ !cancelled() }}
        run: |
          {
            echo '## pulse'
            echo '```'
            ./scripts/go-tool pulse check . --no-color --skip console
            echo '```'
          } >> "$GITHUB_STEP_SUMMARY"
```

The lint step reports and does not fail until stage 6; the exit status is in the summary's heading, so a failure is never hidden. From stage 6 it runs `make lint-all` plainly and fails like the rest.

### The agent hook

Wired in by stage 1. `.claude/hooks/go-style.sh`:

```bash
#!/usr/bin/env bash
# PostToolUse hook (Write|Edit): keeps the Go an agent writes in line with
# .golangci.yml as it goes, not only in CI. See
# docs/build/05-go-quality-tooling.md.
#
# For a .go file in this repository: `gofumpt -w` on the file, then
# `golangci-lint run --fast-only` on its package, both through
# scripts/go-tool at the pinned versions. A finding goes back to the agent
# (stderr and exit 2, which Claude Code shows to the model after the edit).
# Anything else (not Go, another repository, no .golangci.yml, no Go or jq
# on this machine) exits 0 silently, so it never gets in the way.
#
# "This repository" is the one the session was started in
# ($CLAUDE_PROJECT_DIR) and its worktrees, not whichever repository the
# edited file is in: the hook runs that checkout's scripts/go-tool, and a
# clone of somebody else's code must never have its script run by an edit.
#
# A tool that cannot be built (no network, a proxy in the way) is not a
# fault in the code, so the hook says so in one line and exits 0.
#
# The fast linters are those that need no type information: gocyclo,
# gocognit, dupl, godot, misspell, nolintlint, ineffassign, and the gofumpt
# and gci formatters. revive, staticcheck, errorlint and errname need the
# whole program and run in `make lint` and CI. The config's new-from-rev
# applies here too, so only what the branch changed is reported.
set -u

command -v jq >/dev/null 2>&1 || exit 0
command -v go >/dev/null 2>&1 || exit 0
file="$(jq -r '.tool_response.filePath // .tool_input.file_path // empty' 2>/dev/null)" || exit 0
case "$file" in
*.go) ;;
*) exit 0 ;;
esac
[ -f "$file" ] || exit 0

# Physical paths throughout: golangci-lint matches new-from-rev's git diff to
# its findings by path, and a symlinked directory (macOS /tmp) would make
# them disagree. This works in any worktree.
dir="$(cd -P "$(dirname "$file")" 2>/dev/null && pwd -P)" || exit 0
root="$(git -C "$dir" rev-parse --show-toplevel 2>/dev/null)" || exit 0
root="$(cd -P "$root" && pwd -P)" || exit 0
# The file's repository must be the session's own: the same git directory,
# which every worktree of a repository shares.
common() { git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null; }
[ -n "${CLAUDE_PROJECT_DIR:-}" ] || exit 0
own="$(common "$CLAUDE_PROJECT_DIR")" || exit 0
[ -n "$own" ] && [ "$(common "$root")" = "$own" ] || exit 0
[ -f "$root/.golangci.yml" ] && [ -x "$root/scripts/go-tool" ] || exit 0
file="$dir/$(basename "$file")"

# scripts/go-tool exits 75 when it could not build the tool.
unbuilt() {
	[ "$1" -eq 75 ] || return 1
	printf 'go-style: not checked, because the tool could not be built:\n%s\n' "$2" >&2
	exit 0
}

out="$("$root/scripts/go-tool" gofumpt -w "$file" 2>&1)"
status=$?
if [ "$status" -ne 0 ]; then
	unbuilt "$status" "$out"
	printf 'gofumpt -w %s failed:\n%s\n' "$file" "$out" >&2
	exit 2
fi

pkg=".${dir#"$root"}"
[ "$dir" = "$root" ] && pkg="."
out="$(cd "$root" && ./scripts/go-tool golangci-lint run --fast-only --allow-parallel-runners "$pkg" 2>&1)"
status=$?
if [ "$status" -ne 0 ]; then
	unbuilt "$status" "$out"
	printf 'golangci-lint run --fast-only %s (.golangci.yml, new code only) found this; fix it before carrying on:\n%s\n' "$pkg" "$out" >&2
	exit 2
fi
exit 0
```

`.claude/settings.json`:

```json
{
  "hooks": {
    "PostToolUse": [
      {
        "matcher": "Write|Edit",
        "hooks": [
          {
            "type": "command",
            "command": "\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/go-style.sh",
            "timeout": 180,
            "statusMessage": "gofumpt and golangci-lint (fast) on the edited Go file"
          }
        ]
      }
    ]
  }
}
```

Tried on 2 December 2026 with a scratch file: the hook reformatted it with gofumpt and sent back a godot finding, and an edit to a file that is not Go was left alone.

**What wiring it in means.** `.claude/settings.json` is a project settings file, so the hook runs on the machine of everyone who opens the repository in Claude Code, after each edit an agent makes to a Go file. It formats that file with gofumpt, which before stage 3 can change lines the agent did not touch. It was not part of the plan's own change because it depends on `.golangci.yml` and `scripts/go-tool`, which arrived with it in stage 1.

## The stages

Each stage is its own pull request, merged in order, closing an issue of its own that is listed under #172. None changes what Weir does, so none needs an OpenSpec change; the branches are `chore/` (or `fix/` for a real bug found on the way). Every stage keeps `make check` green.

| Stage | What | Backlog measured on 2 December 2026 |
| --- | --- | --- |
| 0. Measure | This page | |
| 1. The tools, new code only (**built**, #174) | `.golangci.yml` with `new-from-rev: origin/main`, `.pulseignore`, `.sqlfluff`, `.sqlfluffignore`, `scripts/go-tool`, `scripts/sqlfluff`, the `make` targets, the `lint` job and the weekly run, `setup-go` on the newest 1.26, and the agent hook. From here a pull request cannot add a lint finding, a reachable vulnerability or a badly laid-out migration. pulse reports only | govulncheck: 0 on 1.26.11; sqlfluff: 0 on new migrations |
| 2. Correctness | Real fixes, each read and understood, no blanket `//nolint`: errcheck, errorlint, errname, staticcheck, unused, revive. A `//nolint` names its linter and says why, or it fails nolintlint | 11 findings: errcheck 4, errorlint 2, staticcheck 2, errname 1, revive 1, unused 1 |
| 3. Mechanical | `golangci-lint fmt` and `run --fix`: formatting and full stops only, in one change with nothing else in it, so it is quick to review. `make fmt` and the formatting check switch to gofumpt and gci | 74 findings: gofumpt 49, godot 23, gci 2 |
| 4. Complexity | Split the functions over cyclomatic 15 or cognitive 20, one package to a pull request, largest first: `engine`, `worker`, `spec`, then `api`, `runner`, `cmd/weir`, `internal`. Behaviour stays the same and the existing tests prove it; where a function has no test, write one first | 46 functions by golangci-lint (76 findings), 41 by pulse |
| 5. Queries in `.sql` files | See below. sqlfluff then covers `engine/sql/` as well | 54 queries of five lines or more |
| 6. The whole codebase | Remove `new-from-rev`, so every pull request is linted in full; `make pulse` joins `make check` and the `lint` job; the weekly lint step fails rather than reports | 0 |
| 7. Floors | `--min-maintainability 60` and `--max-duplication 6` on the whole repository (65.7 and 5.5% today), then a floor per package so that a B stays a B. `agent` (53.9) and `worker` (57.7) start at their own score, rounded down, and rise to 60 as stage 4 lands | |

Stage 7 has one gap: pulse reads `.pulseignore` only from the directory it is given, so `pulse gate engine` would count the tests. Either pulse learns to take the ignore file from the repository's root (a small change upstream, then a new pinned commit), or the floors are checked by a script that runs each package from a copy with the ignore file in place. The first is better. The second is what was built (`scripts/pulse-floors`), because it needed no change to pulse; the first is still worth doing.

## Queries in `.sql` files

Weir's queries are Go string literals. Moving the longer ones into files makes them readable and diffable on their own, lets sqlfluff check them, and leaves the Go files holding only their logic.

- **What moves:** every query of five lines or more (54 today), and every query that others are built from (`latestFiles` in `engine/files.go`, the `runs` and `calls` parts of the run summary in `engine/views.go`). One- and two-line statements, such as `UPDATE steps SET status = 'running' …` inside a transition, stay where they are: they read better beside the code that runs them, and a file each would scatter one transaction across many.
- **Where:** `engine/sql/<name>.sql`, named after what the query does (`definitions.sql`, `run_summary.sql`), each loaded with `//go:embed` into a string variable beside the function that runs it:

  ```go
  //go:embed sql/definitions.sql
  var definitionsSQL string
  ```

- **The same bytes:** each file holds exactly the text of the literal it replaces, so Postgres is sent what it was sent before. Queries built from parts are built from the same parts, in the same way. A comment about a query (why it is shaped so, an issue number) stays in Go beside its variable, because a comment in the file would be sent to Postgres too.
- **Proof:** the tests that run each query against Postgres stay as they are. A table test pins the sha256 of each query that is assembled from parts, for the arguments the code passes, so a change to a part fails it.
- **Scope rule unchanged:** every query that reads a tenant's data is still scoped by workspace. Moving the text does not change that, and a reviewer can now read the scoping in one place.
- **Order:** `views.go` and `files.go` first (the longest and the composed ones), then `engine.go`, `drafts.go`, `events.go` and the rest. `transitions.go` last: it has the most queries but most are one line.

### As built (#184)

Three things came out differently from the plan above, and this is what is true now.

- **How many:** 34 literals, not 54. Counting SQL literals that span five source lines or more gives 34, all in `engine`: 31 whole queries, and the usage summary's three pieces. Four lines or more gives 60. The 34 moved.
- **Not the same bytes, the same text.** Each file holds its literal with the Go indentation taken off and one newline at the end, so that it reads as SQL. The script that moved them refused any file that differed from its literal once whitespace is collapsed, and any query holding a quoted string that spans a line. Postgres is sent the same statement.
- **The usage summary is put together by name, not by `+`.** `usage.sql` names its parts as `{{runs}}` and `{{calls}}`, and `usage_runs.part.sql` and `usage_calls.part.sql` are put in when the package starts. The assembled text was checked against the old one the same way. The four queries built round `latest_files.sql` are still built in Go, as before.
- **sqlfluff on `engine/sql/`** has its own `.sqlfluff` there: it checks that each query parses as Postgres and that keywords are upper case. The layout rules are off, because the queries keep their hand layout. Left out, each with its reason in `.sqlfluffignore`: the three usage files, which do not parse on their own, and two queries that end `FOR UPDATE SKIP LOCKED LIMIT 1`, which Postgres takes and sqlfluff's grammar does not.
- **Proof:** `engine/sql_test.go` pins the sha256 of the assembled usage summary, its two parts and `latest_files.sql`.

## What this plan leaves out

- **No golangci-lint GitHub Action.** It downloads a release binary; building from the module proxy with pinned hashes is one way of pinning every Go tool, the same on a laptop as in CI.
- **No Python.** sqlfluff runs in its pinned image, as Postgres already runs in Docker for the tests.
- **No go:embed for one-line queries,** for the reason above.
- **Editing released migrations to satisfy sqlfluff.** They are never edited.
- **The no-Get rule** (no `GetFoo` getters) has no linter; revive's `get-return` only checks that a `Get` function returns something. It stays a matter for review.
- **The console.** It has its own checks (`npm run check`); this page is about the Go and the SQL.
