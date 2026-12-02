package conversation

import (
	"testing"

	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
)

func TestPromptScopeHistoricalMessageScopeUsesFullBranchWithoutSnapshot(t *testing.T) {
	messages := promptScopeMessages()

	historicalScope := historicalMessageScope(messages, 7, 11, 4)
	if !historicalScope.Valid() || historicalScope.ExcludeThroughMessageID != 0 {
		t.Fatalf("unexpected historical scope: %#v", historicalScope)
	}
}

func TestPromptScopeHistoricalMessageScopeFailsClosedOnFirstTurn(t *testing.T) {
	messages := []model.Message{{ID: 9, Role: "user"}}

	if historicalScope := historicalMessageScope(messages, 7, 11, 9); historicalScope.Valid() {
		t.Fatalf("expected no historical scope, got %#v", historicalScope)
	}
}

func TestHistoryMessagesFromDomainPassesBackAssistantReasoningWhenEnabled(t *testing.T) {
	messages := []model.Message{
		{Role: "user", Content: "question", ReasoningContent: "ignored"},
		{Role: "assistant", Content: "answer", ReasoningContent: "thinking"},
	}

	got := historyMessagesFromDomain(messages, historyMessageOptions{ReasoningContentPassback: true})

	if len(got) != 2 {
		t.Fatalf("expected 2 history messages, got %d", len(got))
	}
	if got[0].ReasoningContent != "" {
		t.Fatalf("expected user reasoning to be ignored, got %q", got[0].ReasoningContent)
	}
	if got[1].ReasoningContent != "thinking" {
		t.Fatalf("expected assistant reasoning passback, got %q", got[1].ReasoningContent)
	}
}

func TestHistoryMessagesFromDomainOmitsAssistantReasoningWhenDisabled(t *testing.T) {
	messages := []model.Message{
		{Role: "assistant", Content: "answer", ReasoningContent: "thinking"},
	}

	got := historyMessagesFromDomain(messages, historyMessageOptions{ReasoningContentPassback: false})

	if len(got) != 1 {
		t.Fatalf("expected 1 history message, got %d", len(got))
	}
	if got[0].ReasoningContent != "" {
		t.Fatalf("expected reasoning content to be omitted, got %q", got[0].ReasoningContent)
	}
}

func promptScopeMessages() []model.Message {
	firstID := uint(1)
	secondID := uint(2)
	thirdID := uint(3)
	return []model.Message{
		{ID: firstID, PublicID: "m1", Role: "user", Content: "one"},
		{ID: secondID, PublicID: "m2", ParentMessageID: &firstID, Role: "assistant", Content: "two"},
		{ID: thirdID, PublicID: "m3", ParentMessageID: &secondID, Role: "user", Content: "three"},
		{ID: 4, PublicID: "m4", ParentMessageID: &thirdID, Role: "assistant", Content: "four"},
	}
}
