package conversation

import (
	"context"
	"strings"
	"testing"

	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

type toolArtifactCaptureRepository struct {
	repository.ConversationRepository
	toolCalls []model.ToolCall
	artifacts []model.ContextArtifact
}

func (r *toolArtifactCaptureRepository) CreateConversationToolCalls(_ context.Context, items []model.ToolCall) error {
	r.toolCalls = append(r.toolCalls, items...)
	return nil
}

func (r *toolArtifactCaptureRepository) CreateContextArtifacts(_ context.Context, items []model.ContextArtifact) error {
	r.artifacts = append(r.artifacts, items...)
	return nil
}

func TestPersistMessageToolCallsAnchorsEvidenceToAssistantMessage(t *testing.T) {
	repo := &toolArtifactCaptureRepository{}
	service := &Service{repo: repo}

	err := service.persistMessageToolCalls(context.Background(), persistMessageToolCallsInput{
		SendInput:          SendMessageInput{ConversationID: 7, UserID: 11},
		AssistantMessageID: 22,
		RunID:              "run_tool",
		Rows: []model.ToolCall{{
			ToolCallID: "call_1",
			ToolType:   "mcp",
			ToolName:   "lookup",
			Status:     "completed",
			OutputJSON: `{"result":"ok"}`,
		}},
	})
	if err != nil {
		t.Fatalf("persistMessageToolCalls() error = %v", err)
	}
	if len(repo.toolCalls) != 1 || repo.toolCalls[0].MessageID != 22 {
		t.Fatalf("expected tool call on assistant message, got %#v", repo.toolCalls)
	}
	if len(repo.artifacts) != 1 || repo.artifacts[0].MessageID != 22 {
		t.Fatalf("expected tool evidence on assistant message, got %#v", repo.artifacts)
	}
}

func TestApplyContextArtifactRetentionSetsExpiresAt(t *testing.T) {
	svc := &Service{cfg: config.NewRuntime(config.Config{ContextArtifactRetentionDays: 7})}
	items := []model.ContextArtifact{{Content: "evidence"}}

	svc.applyContextArtifactRetention(items)

	if items[0].ExpiresAt == nil {
		t.Fatal("expected expires_at to be set")
	}
	if !items[0].ExpiresAt.After(items[0].CreatedAt) {
		t.Fatalf("expected future expires_at, got %#v", items[0].ExpiresAt)
	}
}

func TestApplyContextArtifactRetentionCanBeDisabled(t *testing.T) {
	svc := &Service{cfg: config.NewRuntime(config.Config{ContextArtifactRetentionDays: 0})}
	items := []model.ContextArtifact{{Content: "evidence"}}

	svc.applyContextArtifactRetention(items)

	if items[0].ExpiresAt != nil {
		t.Fatalf("expected no expires_at, got %#v", items[0].ExpiresAt)
	}
}

func TestBuildToolContextArtifactsRecordsLocalAndNativeTools(t *testing.T) {
	items := buildToolContextArtifacts(toolContextArtifactInput{
		ConversationID: 7,
		UserID:         11,
		MessageID:      13,
		RunID:          "run_1",
		Rows: []model.ToolCall{
			{
				ToolCallID: "call_local",
				ToolType:   "function",
				ToolName:   "search_web",
				Status:     "success",
				InputJSON:  `{"query":"DEEIX Chat"}`,
				OutputJSON: `{"answer":"result"}`,
			},
			{
				ToolCallID: "call_native",
				ToolType:   "web_search_call",
				ToolName:   "web_search",
				Status:     "success",
				OutputJSON: `{"url":"https://example.com"}`,
			},
		},
	})
	if len(items) != 2 {
		t.Fatalf("expected two tool artifacts, got %#v", items)
	}
	if items[0].Kind != model.ContextArtifactToolResult || items[0].SourceID != "call_local" {
		t.Fatalf("expected local tool artifact, got %#v", items[0])
	}
	if items[1].Kind != model.ContextArtifactNativeTool || items[1].SourceID != "call_native" {
		t.Fatalf("expected native tool artifact, got %#v", items[1])
	}
}

func TestBuildToolContextArtifactsKeepsHeadAndTailForLargeResults(t *testing.T) {
	items := buildToolContextArtifacts(toolContextArtifactInput{
		ConversationID: 7,
		UserID:         11,
		MessageID:      13,
		RunID:          "run_1",
		Rows: []model.ToolCall{{
			ToolCallID: "call_large",
			ToolType:   "function",
			ToolName:   "fetch_large",
			Status:     "success",
			OutputJSON: "HEAD-" + strings.Repeat("x", contextArtifactExcerptChars+256) + "-TAIL",
		}},
	})
	if len(items) != 1 {
		t.Fatalf("expected one tool artifact, got %#v", items)
	}
	if !strings.Contains(items[0].Content, "HEAD-") || !strings.Contains(items[0].Content, "-TAIL") {
		t.Fatalf("expected large artifact content to preserve head and tail, got %q", items[0].Content)
	}
	if !strings.Contains(items[0].MetadataJSON, `"truncated":true`) {
		t.Fatalf("expected truncated metadata, got %q", items[0].MetadataJSON)
	}
}

func TestBuildSnapshotContextArtifactRecordsSummary(t *testing.T) {
	item := buildSnapshotContextArtifact(snapshotContextArtifactInput{
		ConversationID: 7,
		UserID:         11,
		MessageID:      14,
		RunID:          "run_1",
		Snapshot: &model.ContextSnapshot{
			ID:            3,
			RunID:         "run_1",
			FromTurn:      1,
			ToTurn:        6,
			SourceTokens:  1000,
			SummaryTokens: 120,
			SummaryText:   "压缩摘要内容",
			Strategy:      "token_cap",
		},
	})
	if item == nil {
		t.Fatal("expected snapshot artifact")
	}
	if item.Kind != model.ContextArtifactSummary || item.SourceID != "3" || item.MessageID != 14 {
		t.Fatalf("unexpected snapshot artifact: %#v", item)
	}
	if item.TokenEstimate != 120 || item.ContentHash == "" || item.MetadataJSON == "" {
		t.Fatalf("snapshot artifact missing fields: %#v", item)
	}
}

func TestSelectHistoricalContextArtifactsUsesFollowUpAndDeduplicatesCurrentEvidence(t *testing.T) {
	items := selectHistoricalContextArtifacts(historicalContextArtifactInput{
		CurrentMessageID: 9,
		Query:            "把刚才这个文件总结短一点",
		CurrentRAGChunks: []model.RAGChunk{{
			Content: "当前轮已经命中的重复证据",
		}},
		Candidates: []model.ContextArtifact{
			{
				MessageID:     8,
				Kind:          model.ContextArtifactFileRAGChunk,
				SourceTitle:   "A.md",
				Content:       "当前轮已经命中的重复证据",
				TokenEstimate: 10,
			},
			{
				MessageID:     7,
				Kind:          model.ContextArtifactFileRAGChunk,
				SourceTitle:   "B.md",
				Content:       "旧轮文件证据，说明系统分层和测试要求。",
				TokenEstimate: 10,
			},
			{
				MessageID:     9,
				Kind:          model.ContextArtifactFileRAGChunk,
				SourceTitle:   "current.md",
				Content:       "当前消息自己的证据不应被召回。",
				TokenEstimate: 10,
			},
		},
	})

	if len(items) != 1 {
		t.Fatalf("expected one historical artifact, got %#v", items)
	}
	if items[0].SourceTitle != "B.md" {
		t.Fatalf("expected B.md artifact, got %#v", items[0])
	}
}

func TestSelectHistoricalContextArtifactsSkipsSummaryWhenCurrentSnapshotExists(t *testing.T) {
	items := selectHistoricalContextArtifacts(historicalContextArtifactInput{
		CurrentMessageID:   9,
		HasCurrentSnapshot: true,
		Query:              "继续总结刚才的内容",
		Candidates: []model.ContextArtifact{
			{
				MessageID:     7,
				Kind:          model.ContextArtifactSummary,
				SourceTitle:   "summary",
				Content:       "旧摘要内容",
				TokenEstimate: 10,
				Score:         1,
			},
			{
				MessageID:     8,
				Kind:          model.ContextArtifactToolResult,
				SourceTitle:   "tool",
				Content:       "工具返回的部署结果",
				TokenEstimate: 10,
				Score:         1,
			},
		},
	})

	if len(items) != 1 {
		t.Fatalf("expected one non-summary artifact, got %#v", items)
	}
	if items[0].Kind != model.ContextArtifactToolResult {
		t.Fatalf("expected tool artifact to remain, got %#v", items[0])
	}
}

func TestSelectHistoricalContextArtifactsRequiresRelevanceWithoutFollowUp(t *testing.T) {
	items := selectHistoricalContextArtifacts(historicalContextArtifactInput{
		Query: "部署 测试",
		Candidates: []model.ContextArtifact{
			{
				MessageID:     1,
				Kind:          model.ContextArtifactFileRAGChunk,
				SourceTitle:   "ops.md",
				Content:       "上线部署前必须先跑测试。",
				TokenEstimate: 10,
			},
			{
				MessageID:     2,
				Kind:          model.ContextArtifactFileRAGChunk,
				SourceTitle:   "music.md",
				Content:       "歌单统计结果。",
				TokenEstimate: 10,
			},
		},
	})

	if len(items) != 1 {
		t.Fatalf("expected one relevant artifact, got %#v", items)
	}
	if items[0].SourceTitle != "ops.md" {
		t.Fatalf("expected ops.md artifact, got %#v", items[0])
	}
}
