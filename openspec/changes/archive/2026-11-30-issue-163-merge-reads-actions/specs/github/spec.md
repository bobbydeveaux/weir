## MODIFIED Requirements

### Requirement: A token is minted for one repository with the least permission the call needs
For a call through a GitHub App connection, Weir SHALL ask GitHub for a token limited to the one repository being worked on and to the least permission that call needs. A token SHALL be held in memory only, reused for the same repository and the same need for ten minutes, and MUST NOT be given to an agent. A repository the App is not installed on, or a permission the App does not have, SHALL give an error that names it.

#### Scenario: Reading a file
- **WHEN** a file of `acme/app` is read through a GitHub App connection
- **THEN** GitHub is asked for a token for the repository `app` alone, with `contents: read` and `metadata: read`

#### Scenario: What each call needs
- **WHEN** calls are made to read a file or clone, to read a pull request, to create a branch or write a file, and to open a pull request or comment
- **THEN** they ask, in that order, to read contents, to read pull requests, to write contents, and to write pull requests

#### Scenario: Reading checks and merging
- **WHEN** `github.checks`, then `github.merge_pull_request` or `github.enable_auto_merge`, run
- **THEN** the first asks to read pull requests, checks, statuses and actions, and nothing it can write with
- **AND** the second asks to read all that the first reads, actions included, since it reads the pull request the same way
- **AND** the second asks also to write contents and pull requests, and nothing else

#### Scenario: A read, a second read, then a write
- **WHEN** two reads of one repository are followed by a commit to it
- **THEN** the second read asks GitHub for no new token
- **AND** the commit asks for a new one, with its own permissions

#### Scenario: The App lacks a permission
- **WHEN** `github.checks` runs through an App that may not read checks
- **THEN** the step fails with an error that names `checks: read`
