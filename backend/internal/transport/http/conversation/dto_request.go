package conversation

// CreateConversationRequest 创建会话请求。
type CreateConversationRequest struct {
	Title string `json:"title,omitempty" binding:"max=255"`
	Model string `json:"model,omitempty" binding:"max=128"`
}

// RenameConversationRequest 重命名会话请求。
type RenameConversationRequest struct {
	Title string `json:"title" binding:"required,max=255"`
}

// UpdateConversationLabelsRequest 更新会话标签请求。
type UpdateConversationLabelsRequest struct {
	Labels *[]string `json:"labels" binding:"required,max=6,dive,max=24" maxLength:"24"`
}

// SetConversationStarRequest 设置星标请求。
type SetConversationStarRequest struct {
	Starred *bool `json:"starred" binding:"required"`
}

// SetConversationArchiveRequest 设置归档状态请求。
type SetConversationArchiveRequest struct {
	Archived *bool `json:"archived" binding:"required"`
}

// CreateConversationShareRequest 创建会话公开分享请求。
type CreateConversationShareRequest struct {
	DefaultMessagePublicIDs []string `json:"defaultMessagePublicIDs,omitempty" binding:"max=1000"`
}

// RevokeConversationSharesRequest 批量关闭会话公开分享请求。
type RevokeConversationSharesRequest struct {
	ConversationPublicIDs []string `json:"conversationPublicIDs,omitempty" binding:"max=1000"`
}

// RenameFileRequest 文件重命名请求。
type RenameFileRequest struct {
	FileName string `json:"fileName" binding:"required,max=255"`
}

// UpdateFileRequest 文件更新请求，file_name 和 rag_opt_out 至少填一个。
type UpdateFileRequest struct {
	FileName *string `json:"fileName,omitempty"`
}

// GetFileProcessingStatusesRequest 批量文件处理状态查询请求。
type GetFileProcessingStatusesRequest struct {
	FileIDs []string `json:"fileIDs" binding:"required,min=1,max=100,dive,required,max=64"`
}

// SubmitFileEmbeddingsRequest 批量提交文件向量化请求。
type SubmitFileEmbeddingsRequest struct {
	FileIDs []string `json:"fileIDs" binding:"required,min=1,max=100,dive,required,max=64"`
}

// GetConversationRunStatusesRequest 批量运行状态查询请求。
type GetConversationRunStatusesRequest struct {
	RunIDs []string `json:"runIDs" binding:"required,min=1,max=100,dive,required,max=64"`
}

// SendMessageRequest 发送消息请求。
type SendMessageRequest struct {
	ContentType string `json:"contentType" binding:"required,oneof=text markdown image file mixed"`
	Content     string `json:"content" binding:"required"`
	Model       string `json:"model,omitempty" binding:"omitempty,max=128"`
	// Options 为高级参数 JSON：仅管理员生效；普通用户只保留原生工具选择（tools）。
	Options map[string]any `json:"options,omitempty"`
	// Controls 为模型控件选择 {控件 id: 取值}，取值为字符串、布尔或数值；未知控件与无效取值被忽略。
	Controls                map[string]any `json:"controls,omitempty"`
	ClientRunID             string         `json:"clientRunID,omitempty" binding:"omitempty,max=64"`
	FileIDs                 []string       `json:"fileIDs,omitempty" binding:"max=20"`
	HTMLVisualPromptEnabled bool           `json:"htmlVisualPrompt,omitempty"`
	ParentMessagePublicID   string         `json:"parentMessagePublicID,omitempty" binding:"omitempty,max=32"`
	SourceMessagePublicID   string         `json:"sourceMessagePublicID,omitempty" binding:"omitempty,max=32"`
	BranchReason            string         `json:"branchReason,omitempty" binding:"omitempty,oneof=default retry edit"`

	// 条数与字段长度超过这里声明的上限时按请求体不合法拒绝；除此之外，不在当前分支上的消息、
	// 状态内容不合法或超出注入预算的条目只是被忽略，不会让发送失败。
}

// TemporaryChatMessageRequest 是仅在当前页面内维护的临时对话请求。
// 历史正文和请求级附件由浏览器逐轮提交，服务端不创建会话、消息或文件记录。
type TemporaryChatMessageRequest struct {
	SessionID        string                        `json:"sessionID" binding:"required,max=64"`
	ClientRunID      string                        `json:"clientRunID" binding:"required,max=64"`
	Model            string                        `json:"model" binding:"required,max=128"`
	Options          map[string]any                `json:"options,omitempty"`
	Controls         map[string]any                `json:"controls,omitempty"`
	HTMLVisualPrompt bool                          `json:"htmlVisualPrompt,omitempty"`
	Messages         []TemporaryChatHistoryMessage `json:"messages" binding:"required,min=1,max=100,dive"`
}

// TemporaryChatHistoryMessage 是临时对话可提交的消息。
type TemporaryChatHistoryMessage struct {
	Role    string `json:"role" binding:"required,oneof=user assistant"`
	Content string `json:"content" binding:"max=200000"`
}

// MediaImageRequest 图片生成/编辑请求。
type MediaImageRequest struct {
	Prompt                string         `json:"prompt" binding:"required"`
	Model                 string         `json:"model,omitempty" binding:"omitempty,max=128"`
	Options               map[string]any `json:"options,omitempty"`
	ClientRunID           string         `json:"clientRunID,omitempty" binding:"omitempty,max=64"`
	FileIDs               []string       `json:"fileIDs,omitempty" binding:"max=20"`
	MaskFileID            string         `json:"maskFileID,omitempty" binding:"omitempty,max=128"`
	ParentMessagePublicID string         `json:"parentMessagePublicID,omitempty" binding:"omitempty,max=32"`
	SourceMessagePublicID string         `json:"sourceMessagePublicID,omitempty" binding:"omitempty,max=32"`
	BranchReason          string         `json:"branchReason,omitempty" binding:"omitempty,oneof=default retry edit"`
}

// MediaVideoRequest 视频生成请求。
type MediaVideoRequest struct {
	Prompt                string         `json:"prompt" binding:"required"`
	Model                 string         `json:"model,omitempty" binding:"omitempty,max=128"`
	Options               map[string]any `json:"options,omitempty"`
	ClientRunID           string         `json:"clientRunID,omitempty" binding:"omitempty,max=64"`
	FileIDs               []string       `json:"fileIDs,omitempty" binding:"max=1"`
	ParentMessagePublicID string         `json:"parentMessagePublicID,omitempty" binding:"omitempty,max=32"`
	SourceMessagePublicID string         `json:"sourceMessagePublicID,omitempty" binding:"omitempty,max=32"`
	BranchReason          string         `json:"branchReason,omitempty" binding:"omitempty,oneof=default retry edit"`
}

// MediaVideoExtensionRequest 视频扩展请求。
type MediaVideoExtensionRequest struct {
	Prompt                string         `json:"prompt" binding:"required"`
	Model                 string         `json:"model,omitempty" binding:"omitempty,max=128"`
	Options               map[string]any `json:"options,omitempty"`
	ClientRunID           string         `json:"clientRunID,omitempty" binding:"omitempty,max=64"`
	SourceVideoFileID     string         `json:"sourceVideoFileID" binding:"required,max=128"`
	ParentMessagePublicID string         `json:"parentMessagePublicID,omitempty" binding:"omitempty,max=32"`
	SourceMessagePublicID string         `json:"sourceMessagePublicID,omitempty" binding:"omitempty,max=32"`
	BranchReason          string         `json:"branchReason,omitempty" binding:"omitempty,oneof=default retry edit"`
}

// SetMessageFeedbackRequest 设置消息反馈请求。
type SetMessageFeedbackRequest struct {
	Feedback string `json:"feedback,omitempty" binding:"omitempty,oneof=up down"`
}

// UpdateMessageRequest 更新消息内容请求。
type UpdateMessageRequest struct {
	Content string `json:"content" binding:"required"`
}
