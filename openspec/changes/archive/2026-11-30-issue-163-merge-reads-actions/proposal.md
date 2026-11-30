## Why

`github.merge_pull_request` and `github.enable_auto_merge` fail through a GitHub App connection with "Resource not accessible by integration". They read the pull request with the same query as `github.checks`, which asks for each check's workflow run and so needs `actions: read`. The token for merging is minted without it, and GitHub refuses the query.

Closes issue 163.

## What Changes

- The token for merging asks for everything the token for reading checks asks for, and to write contents and pull requests.
- A test holds the two together, so that a permission added to one is not forgotten in the other.

Out of scope: changing the query, or what a GitHub App must be given. The README already lists `actions: read` among the permissions an App needs for these handlers.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `github`: the scenario for reading checks and merging says outright that merging asks to read what reading checks reads.

## Impact

- **Code:** `worker/githubapp.go` (the permissions for merging).
- **Dependencies:** none.
- **Rules that must not be weakened:** a token is still for one repository and the least the call needs. Merging needs to read actions because the query it shares with `github.checks` does; it gains nothing it can write with.
- **Who is affected:** anyone merging through a GitHub App connection, for whom the handlers now work. An App that was not given `actions: read` gets the error that names it, in place of GitHub's.
