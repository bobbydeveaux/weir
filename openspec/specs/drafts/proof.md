# Proof: drafts

Which test proves each requirement. `make spec` checks that every requirement is listed here and that every test named exists.

| Requirement | Proven by |
| --- | --- |
| A draft is a workflow saved for a person to review | `api/drafts_test.go:TestADraftIsSavedForAPersonToReview` |
| A draft that would not publish is not saved | `api/drafts_test.go:TestADraftThatWouldNotPublishIsNotSaved` |
| A draft names its new prompts at the versions they will get | `api/drafts_test.go:TestADraftNamesItsNewPromptsAtTheVersionsTheyWillGet` |
| A saved draft never changes | `api/drafts_test.go:TestASavedDraftNeverChanges` |
| A person publishes a draft | `api/drafts_test.go:TestAPersonPublishesADraft` |
| A stale draft is not published | `api/drafts_test.go:TestAStaleDraftIsNotPublished`, `api/drafts_test.go:TestADraftPublishedAtTheSameMomentAsSomethingElseIsStale` |
| Drafts are listed, read and discarded | `api/drafts_test.go:TestDraftsAreListedReadAndDiscarded` |
| A draft says what its workflow names | `api/drafts_test.go:TestADraftSaysWhatItsWorkflowNames`, `spec/contract_test.go:TestUsesListsEverythingADefinitionReaches` |
