package repository

import (
	"context"
	"time"

	domainconversation "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	domainuser "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/user"
)

// ListFileObjectsInput 定义用户文件列表的分页、筛选与排序条件。
type ListFileObjectsInput struct {
	UserID      uint
	Offset      int
	Limit       int
	SearchQuery string
	FilterKind  string
	SortBy      string
}

// FileListingRepository 封装文件列表查询能力。
type FileListingRepository interface {
	ListFileObjectsByUserWithFilter(ctx context.Context, input ListFileObjectsInput) ([]domainconversation.FileObject, int64, error)
}

// FileLookupRepository 封装单文件读取与维护能力。
type FileLookupRepository interface {
	GetActiveFileObjectByID(ctx context.Context, userID uint, fileID string) (*domainconversation.FileObject, error)
	RenameFileObjectByID(ctx context.Context, userID uint, fileID string, fileName string) (*domainconversation.FileObject, error)
	TouchFileObjectLastAccessedAt(ctx context.Context, userID uint, fileID string, accessedAt time.Time) error
}

// FileBatchRepository 封装批量读取文件能力。
type FileBatchRepository interface {
	GetActiveFileObjectsByIDs(ctx context.Context, userID uint, fileIDs []string) ([]domainconversation.FileObject, error)
}

// DeleteFileObjectOptions 定义文件对象删除的仓储约束。
type DeleteFileObjectOptions struct {
	RequireUnreferenced bool
}

// UploadRepository 封装上传、去重和配额能力。
type UploadRepository interface {
	FileListingRepository
	FileLookupRepository
	GetUserByID(ctx context.Context, userID uint) (*domainuser.User, error)
	GetLatestActiveFileObjectBySHA(ctx context.Context, userID uint, sha256 string, sizeBytes int64) (*domainconversation.FileObject, error)
	CreateFileObjectAndConsumeQuota(ctx context.Context, item *domainconversation.FileObject, quotaLimit int64) (*domainconversation.StorageQuota, error)
	DeleteFileObjectAndReleaseQuota(ctx context.Context, userID uint, fileID string, quotaLimit int64, options DeleteFileObjectOptions) (*domainconversation.FileObject, *domainconversation.StorageQuota, bool, error)
	GetOrInitUserStorageQuota(ctx context.Context, userID uint, quotaLimit int64) (*domainconversation.StorageQuota, error)
}

// FileProcessingRepository 封装文件处理流水线状态能力。
type FileProcessingRepository interface {
	GetActiveFileObjectByID(ctx context.Context, userID uint, fileID string) (*domainconversation.FileObject, error)
	UpdateFileObjectProcessingState(ctx context.Context, item *domainconversation.FileObjectProcessing) error
	UpdateClaimedFileObjectProcessingState(ctx context.Context, item *domainconversation.FileObjectProcessing, attemptID string) (bool, error)
	GetFileObjectProcessingByObjectID(ctx context.Context, fileObjID uint) (*domainconversation.FileObjectProcessing, error)
	CloneFileObjectProcessingState(ctx context.Context, sourceFileObjID uint, targetFileObjID uint, userID uint) error
	TryClaimFileObjectProcessing(ctx context.Context, userID uint, fileID string, allowRecovery bool, extractorVersion string, attemptID string) (bool, error)
	ResetFileObjectProcessingForRetry(ctx context.Context, userID uint, fileID string, attemptID string) (bool, error)
}

// FileProcessingStatusRepository 封装单个与批量文件处理状态读取能力。
type FileProcessingStatusRepository interface {
	FileProcessingRepository
	GetActiveFileProcessingStatusesByIDs(ctx context.Context, userID uint, fileIDs []string) ([]domainconversation.FileObject, error)
}

// ConversationSettingsRepository 封装会话域设置读取能力。
type ConversationSettingsRepository interface {
	GetUserSettingValue(ctx context.Context, userID uint, key string) (string, error)
	GetUserSettingValues(ctx context.Context, userID uint, keys []string) (map[string]string, error)
}
