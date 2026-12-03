package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

// Image edit APIs share a single prompt and an ordered list of reference images.
// Number the references so every turn can identify its inputs and outputs, even
// when the same file is referenced more than once.
type imageEditTurn struct {
	Role      string   `json:"role"`
	Text      string   `json:"text"`
	Images    []int    `json:"images,omitempty"`
	Documents []string `json:"documents,omitempty"`
}

func imageEditHistory(branch *messageBranchState) []model.Message {
	history := recoverAssistantRetryUserStates(branch.ExistingMessages)
	if branch.ReuseUserMessage != nil && len(history) > 0 && history[len(history)-1].ID == branch.ReuseUserMessage.ID {
		// The retry already supplies this user's prompt and attachments as the current turn.
		history = history[:len(history)-1]
	}
	return filterDefaultBranchContextMessages(history, 0)
}

func (s *Service) prepareImageEdit(ctx context.Context, input MediaImageInput, branch *messageBranchState, route *channel.ResolvedRoute) ([]AttachmentInput, llm.Message, error) {
	if err := s.loadMessageBranchContext(ctx, input.ConversationID, branch); err != nil {
		return nil, llm.Message{}, err
	}
	history := imageEditHistory(branch)
	// Current references come first so an explicit mask still applies to its source image.
	ids := append([]string(nil), input.FileIDs...)
	for _, message := range history {
		ids = append(ids, parseAttachmentSnapshotFileIDs(message.Attachments)...)
	}
	files, err := s.resolveAttachments(ctx, input.UserID, ids)
	if err != nil {
		return nil, llm.Message{}, err
	}
	currentIDs := make(map[string]bool, len(input.FileIDs))
	for _, id := range input.FileIDs {
		currentIDs[strings.TrimSpace(id)] = true
	}
	var current, documents, images []AttachmentInput
	for _, file := range files {
		file.Current = currentIDs[file.FileID]
		isImage := normalizeAttachmentKind(file.Kind, file.DetectedMIME) == "image"
		if file.Current {
			if !isImage {
				return nil, llm.Message{}, ErrMediaImageEditInputInvalid
			}
			current = append(current, file)
		}
		if isImage {
			images = append(images, file)
		} else {
			documents = append(documents, file)
		}
	}
	if len(images) == 0 {
		return nil, llm.Message{}, ErrMediaImageEditInputRequired
	}
	if len(images) > maxMediaImageEditInputImages || (llm.NormalizeAdapter(route.Protocol) == llm.AdapterXAIImageEdits && len(images) > 3) {
		return nil, llm.Message{}, ErrMediaImageEditTooManyInputs
	}
	documents, err = s.hydrateAttachmentsForSend(ctx, input.UserID, documents, nil)
	if err != nil {
		return nil, llm.Message{}, err
	}
	cfg := s.cfg.Snapshot()
	documentText := make(map[string]string, len(documents))
	for _, doc := range buildConversationFileContextPlan(documents, cfg).Attachments {
		if rendered, ok := newTurnDocument(doc, false, turnDocumentOptions{}); ok {
			documentText[doc.FileID] = renderTurnDocuments([]turnDocument{rendered})
		}
	}
	index := make(map[string]int, len(images))
	parts := []llm.ContentPart{{Kind: llm.ContentPartText}}
	historyBytes := 0
	for _, image := range images {
		part, err := s.readMediaImageEditFile(ctx, input.UserID, image.FileID)
		if err != nil {
			return nil, llm.Message{}, err
		}
		if !image.Current {
			historyBytes += len(part.Data)
			if historyBytes > maxConversationImageContextBytes {
				return nil, llm.Message{}, ErrFileTooLarge
			}
		}
		index[image.FileID] = len(parts)
		parts = append(parts, part)
	}
	parts[0].Text = imageEditPrompt(history, input.Prompt, current, index, documentText)
	message := llm.Message{Role: "user", Parts: parts}
	if len(history) > 0 && cfg.ContextTokenBudgetEnabled {
		_, fit := fitGenerateInputToModelBudget(llm.GenerateInput{Messages: []llm.Message{message}}, route.UpstreamModel, route.ModelCapabilitiesJSON, cfg.ContextWindowFallbackTokens, true)
		if fit.Exceeded {
			return nil, llm.Message{}, ErrFileTooLargeForFullContext
		}
	}
	return current, message, nil
}

func imageEditPrompt(history []model.Message, prompt string, current []AttachmentInput, imageIndex map[string]int, documents map[string]string) string {
	prompt = strings.TrimSpace(prompt)
	if len(history) == 0 {
		return prompt
	}
	turns := make([]imageEditTurn, 0, len(history)+1)
	for _, message := range history {
		turn := imageEditTurn{Role: message.Role, Text: message.Content}
		for _, id := range parseAttachmentSnapshotFileIDs(message.Attachments) {
			if index := imageIndex[id]; index > 0 {
				turn.Images = append(turn.Images, index)
			} else if document := documents[id]; document != "" {
				turn.Documents = append(turn.Documents, document)
			}
		}
		turns = append(turns, turn)
	}
	latest := imageEditTurn{Role: "user", Text: prompt}
	for _, file := range current {
		latest.Images = append(latest.Images, imageIndex[file.FileID])
	}
	data, _ := json.Marshal(append(turns, latest))
	return fmt.Sprintf("Continue this image editing conversation. Images are numbered from 1 in the order supplied. Apply the final user request to the most recent relevant image, using the preceding turns as context.\n%s", data)
}
