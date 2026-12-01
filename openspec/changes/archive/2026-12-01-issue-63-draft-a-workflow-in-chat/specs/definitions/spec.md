## ADDED Requirements

### Requirement: A definition can be checked without being published
`POST /v1/definitions/check` SHALL apply every rule of publishing to the YAML in its body and store nothing. It SHALL answer 200 with `ok`, a `problems` list, a `warnings` list and a `not_yet_enforced` list, for a definition that would be refused as for one that would be accepted. Any role MAY call it. A body that is not YAML is answered 400.

#### Scenario: A definition that would be published
- **WHEN** a valid definition is posted to `/v1/definitions/check`
- **THEN** the reply is 200 with `ok` true and no problems
- **AND** `GET /v1/definitions` does not list it

#### Scenario: A definition with two faults
- **WHEN** a definition whose `ai` step has neither an output schema nor a budget is checked
- **THEN** the reply is 200 with `ok` false
- **AND** `problems` holds one entry for each fault, naming the step and the field

#### Scenario: A reader checks a definition
- **WHEN** a key with the role `reader` posts a definition to `/v1/definitions/check`
- **THEN** the reply is 200

#### Scenario: Another workspace's connection
- **WHEN** a definition that names a connection only another workspace has is checked
- **THEN** `problems` says the connection does not exist
