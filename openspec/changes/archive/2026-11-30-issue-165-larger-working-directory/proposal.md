## Why

A step whose agent runs in its own container fails when its working directory packs to more than 30 MB. A repository with a few dozen images in it is over that, so an ordinary step, one that clones a repository and asks an agent to change it, cannot run. The limit is a constant, the file store refuses a file over 32 MB whatever the constant says, and the worker builds the whole archive in memory before it is kept.

Closes issue 165.

## What Changes

- `WEIR_AGENT_MAX_ARCHIVE_MB` sets the most a working directory may pack to. Unset, it is 1024 MB when files are kept in a bucket and 30 MB when they are kept in Postgres.
- With files in Postgres the setting may be at most 256 MB, and a server set higher does not start: Postgres holds each file in memory whole.
- A working directory is given that room in the file store, in place of the store's limit of 32 MB for a file a step writes. That limit does not change.
- The worker packs the directory as it is sent to the store, so its size is not held in the worker's memory.
- A directory over the limit fails the step with an error that names the setting.

Out of scope: leaving paths out of what is sent, and the 30 MB limit on the result an agent sends back.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `isolated-agents`: the limit on a working directory is a setting, and the directory is sent without being held in memory.
- `file-store`: a store can be told, for one file, how large it may be.

## Impact

- **Code:** `worker/isolated.go` (packing as it sends), `engine/agentjobs.go` (the limit, and the room asked of the store), `blob` (a store takes one file with a limit of its own), `agent/agent.go` (the most an agent will take), `cmd/weir/main.go` (the setting).
- **Dependencies:** none.
- **Rules that must not be weakened:** the credential used to prepare the directory still never reaches the container. The limits on what an agent sends back are checked as before. A file a step writes is still at most 32 MB.
- **Who is affected:** a server with a bucket sends directories of up to 1024 MB where it refused them over 30 MB. A server without one behaves as before unless it is set otherwise. A worker needs disk for the clone, as it always did, and no longer needs memory for the archive.
