# Proof: mcp-server

Which test proves each requirement. `make spec` checks that every requirement is listed here and that every test named exists.

| Requirement | Proven by |
| --- | --- |
| Weir answers the Model Context Protocol at /mcp | `api/mcpserver_test.go:TestWeirAnswersTheModelContextProtocol`, `api/mcpserver_test.go:TestAServerCanTakeDraftsOnlyOrSwitchMCPOff`, `cmd/weir/main_test.go:TestWhatAChatAssistantMayDoIsOnDraftsOrOff` (the setting's check is tested as a function; a server refusing to start is not; the API's prefix is not asserted for `/mcp`). Also run by hand with Claude Code on 1 December 2026 |
| /mcp takes the API's keys and stays in the key's workspace | `api/mcpserver_test.go:TestMCPTakesTheAPIsKeysAndStaysInTheKeysWorkspace` (the sign-in proxy's header is not asserted for `/mcp`) |
| /mcp does not answer a web page that is not the console | `api/mcpserver_test.go:TestWeirDoesNotAnswerAPageThatIsNotItsConsole` |
| A tool says when its arguments cannot be read | `api/mcpserver_test.go:TestAToolSaysWhenItsArgumentsAreNotWhatItAsksFor` |
| The tools write workflows and do nothing else | `api/mcpserver_test.go:TestWeirAnswersTheModelContextProtocol` |
| A tool does what the caller's role allows over the API | `api/mcpserver_test.go:TestAToolDoesWhatTheCallersRoleAllowsOverTheAPI` |
| Publishing from chat publishes a saved draft, by its id | `api/mcpserver_test.go:TestPublishingFromChatPublishesASavedDraftByItsID`, `api/mcpserver_test.go:TestAServerCanTakeDraftsOnlyOrSwitchMCPOff` |
| The contract is written out from what publishing checks | `spec/contract_test.go:TestTheContractDescribesEverythingTheCheckerKnows`, `spec/contract_test.go:TestTheContractsExampleIsValid`, `api/mcpserver_test.go:TestTheContractAndTheCatalogue` |
| The catalogue says what the workspace has to build with | `api/mcpserver_test.go:TestTheContractAndTheCatalogue` (a workspace's MCP tools are not asserted to be kept from another's catalogue here; `api/mcp_test.go` asserts that for the registry) |
| A draft is checked and saved through the tools | `api/mcpserver_test.go:TestTheContractAndTheCatalogue`, `api/mcpserver_test.go:TestMCPTakesTheAPIsKeysAndStaysInTheKeysWorkspace` |
