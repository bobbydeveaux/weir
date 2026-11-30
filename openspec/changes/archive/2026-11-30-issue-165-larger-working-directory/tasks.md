## 1. The limit

- [x] 1.1 `WEIR_AGENT_MAX_ARCHIVE_MB`, with its defaults for a bucket and for Postgres, and the most each may be set to
- [x] 1.2 A store can be told how large one file may be, and the working directory is kept with the server's limit
- [x] 1.3 An agent takes an archive of up to the most any server can be set to send

## 2. Sending

- [x] 2.1 The worker packs the directory as it is sent, and waits for packing to end before the directory is removed
- [x] 2.2 A directory over the limit fails the step with an error that names the setting

## 3. Tests

- [x] 3.1 The setting: defaults, bounds, and the refusal without a bucket
- [x] 3.2 Each store takes one file over its own limit, and refuses one over the room it was given
- [x] 3.3 A directory over the store's limit and within the server's reaches the agent; one over the server's fails the step

## 4. Finish

- [x] 4.1 README and `docs/build/02-epics.md`
- [x] 4.2 Archive the change, then the tests and `make spec`
