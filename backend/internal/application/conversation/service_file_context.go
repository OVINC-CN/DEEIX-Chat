package conversation

import (
	"encoding/json"
	"strings"

	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
)

const (
	fileContextModeDirectImage = "direct_image"
	fileContextModeFull        = "full_context"
	fileContextModeRAG         = "rag"
	fileContextModeRAGFallback = "rag_fallback_full_context"
	fileContextModeSkipped     = "skipped"
	// 以下两种只用于处理过程展示，表示与路由相关的最终决定，文件规划本身不会产生它们。
	fileContextModeNativeDocument = "native_document"
	fileContextModeUnsupported    = "unsupported"
)

type attachmentSnapshotRef struct {
	FileID       string `json:"file_id"`
	Kind         string `json:"kind"`
	MimeType     string `json:"mime_type"`
	DetectedMIME string `json:"detected_mime"`
}

type conversationFileContextPlan struct {
	Attachments     []AttachmentInput
	FullAttachments []AttachmentInput
	Skipped         []AttachmentInput
}

func collectConversationFileIDs(messages []model.Message, currentFileIDs []string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0, len(currentFileIDs))
	add := func(raw string) {
		fileID := strings.TrimSpace(raw)
		if fileID == "" {
			return
		}
		if _, ok := seen[fileID]; ok {
			return
		}
		seen[fileID] = struct{}{}
		result = append(result, fileID)
	}

	for _, item := range messages {
		if !strings.EqualFold(strings.TrimSpace(item.Status), "success") {
			continue
		}
		for _, fileID := range parseAttachmentSnapshotFileIDs(item.Attachments) {
			add(fileID)
		}
	}
	for _, fileID := range currentFileIDs {
		add(fileID)
	}
	return result
}

func parseAttachmentSnapshotFileIDs(raw string) []string {
	items := parseAttachmentSnapshotRefs(raw)
	result := make([]string, 0, len(items))
	for _, item := range items {
		if fileID := strings.TrimSpace(item.FileID); fileID != "" {
			result = append(result, fileID)
		}
	}
	return result
}

func parseAttachmentSnapshotRefs(raw string) []attachmentSnapshotRef {
	payload := strings.TrimSpace(raw)
	if payload == "" || payload == "[]" {
		return nil
	}
	var items []attachmentSnapshotRef
	if err := json.Unmarshal([]byte(payload), &items); err != nil {
		return nil
	}
	return items
}

func filterCurrentAttachments(items []AttachmentInput) []AttachmentInput {
	result := make([]AttachmentInput, 0)
	for _, item := range items {
		if item.Current {
			result = append(result, item)
		}
	}
	return result
}

func bindAttachmentMessageRoles(items []AttachmentInput, messages []model.Message) []AttachmentInput {
	if len(items) == 0 || len(messages) == 0 {
		return items
	}
	roles := make(map[string]string)
	for _, message := range messages {
		role := strings.ToLower(strings.TrimSpace(message.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		for _, fileID := range parseAttachmentSnapshotFileIDs(message.Attachments) {
			if role == "user" || roles[fileID] == "" {
				roles[fileID] = role
			}
		}
	}
	result := append([]AttachmentInput(nil), items...)
	for index := range result {
		result[index].MessageRole = roles[strings.TrimSpace(result[index].FileID)]
	}
	return result
}

func isStableTextAttachment(item AttachmentInput) bool {
	if strings.EqualFold(strings.TrimSpace(item.ContextMode), fileContextModeDirectImage) {
		return false
	}
	return strings.TrimSpace(item.ExtractedText) != ""
}

func shouldShowAttachmentProcessTrace(items []AttachmentInput) bool {
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item.ContextMode), fileContextModeDirectImage) && !item.Current {
			continue
		}
		if item.Current {
			return true
		}
		if !strings.EqualFold(strings.TrimSpace(item.ContextMode), fileContextModeSkipped) {
			return true
		}
	}
	return false
}

func attachmentProcessTraceItems(items []AttachmentInput) []AttachmentInput {
	result := make([]AttachmentInput, 0, len(items))
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item.ContextMode), fileContextModeDirectImage) && !item.Current {
			continue
		}
		result = append(result, item)
	}
	return result
}

func buildConversationFileContextPlan(
	attachments []AttachmentInput,
	cfg config.Config,
) conversationFileContextPlan {
	plan := conversationFileContextPlan{
		Attachments: make([]AttachmentInput, 0, len(attachments)),
	}
	for _, item := range attachments {
		kind := normalizeAttachmentKind(item.Kind, item.DetectedMIME)
		if kind == "image" && (item.Current || strings.EqualFold(strings.TrimSpace(item.MessageRole), "user")) {
			item.ContextMode = fileContextModeDirectImage
			plan.Attachments = append(plan.Attachments, item)
			plan.FullAttachments = append(plan.FullAttachments, item)
			continue
		}

		if !canUseAttachmentFullContext(item, cfg) {
			item.ContextMode = fileContextModeSkipped
			plan.Attachments = append(plan.Attachments, item)
			plan.Skipped = append(plan.Skipped, item)
			continue
		}
		item.ContextMode = fileContextModeFull
		plan.Attachments = append(plan.Attachments, item)
		plan.FullAttachments = append(plan.FullAttachments, item)
	}
	return plan
}

// 附件检索状态
//
// 每个文件在所属轮次都有固定说明（全文、按问题检索、无法读取，见 placeTurnDocuments）。
// 按问题检索的文件在某一轮可能一无所获：检索失败、未命中，或多文件中只有部分命中且无法回退全文。
// 这时模型只看到「会按问题检索」，容易误以为已读过文件，因此在本轮动态上下文中补充检索结果。
//
// 报告范围按信号强弱区分，避免长对话中每轮重复噪声：
//   - 检索系统故障（失败、超时、不可用）：报告全部未拿到内容的用户附件，无论哪一轮上传；
//   - 相关性未命中（无结果、低于阈值、部分命中）：只报告本轮上传的附件，历史文件与本轮问题无关很正常。
// 只处理用户提交的附件；助手生成的文件不是附件，不报告。

const ()

// unretrievedAttachment 是本轮按问题检索但没有提供任何内容的附件。
type unretrievedAttachment struct {
	Attachment AttachmentInput
	Reason     string
}
