package conversation

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	appupload "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/upload"
	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/objectstorage"
)

type imageEditRepo struct {
	branchContextRepositoryStub
	files map[string]model.FileObject
}

func (r *imageEditRepo) GetActiveFileObjectsByIDs(_ context.Context, userID uint, ids []string) ([]model.FileObject, error) {
	var files []model.FileObject
	for _, id := range ids {
		if file, ok := r.files[id]; ok && file.UserID == userID {
			files = append(files, file)
		}
	}
	return files, nil
}

func (r *imageEditRepo) GetActiveFileObjectByID(_ context.Context, userID uint, id string) (*model.FileObject, error) {
	file, ok := r.files[id]
	if !ok || file.UserID != userID {
		return nil, ErrInvalidFileReference
	}
	return &file, nil
}

func (*imageEditRepo) TouchFileObjectLastAccessedAt(context.Context, uint, string, time.Time) error {
	return nil
}

func TestPrepareImageEditUsesBranchHistoryWithoutReattachingIt(t *testing.T) {
	messages := buildBranchContextMessages(5)
	messages[0].Attachments = `[{"file_id":"source"}]`
	messages[1].Attachments = `[{"file_id":"result"}]`
	messages[1].Content = "first edit"
	messages[2].Status = "error"
	messages[3].Status = "error"
	messages[4].Content = "change the background"
	store := objectstorage.NewLocal(t.TempDir())
	cfg := config.NewRuntime(config.Config{})
	repo := &imageEditRepo{branchContextRepositoryStub: branchContextRepositoryStub{messages: messages}, files: map[string]model.FileObject{}}
	for _, id := range []string{"source", "result"} {
		var data bytes.Buffer
		if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Put(t.Context(), id, &data, objectstorage.PutOptions{ContentType: "image/png"}); err != nil {
			t.Fatal(err)
		}
		repo.files[id] = model.FileObject{FileID: id, FileName: id + ".png", DetectedMIME: "image/png", StoragePath: id, UserID: 7}
	}
	upload := appupload.NewServiceWithRuntime(cfg, repo, nil, appupload.Hooks{}, appupload.ErrorSet{}, "")
	upload.SetObjectStoreProvider(&conversationTestStoreProvider{store: store})
	service := &Service{cfg: cfg, repo: repo, uploadSvc: upload}
	input := MediaImageInput{UserID: 7, ConversationID: 1, Prompt: messages[4].Content}
	route := &channel.ResolvedRoute{}
	for _, retry := range []bool{false, true} {
		branch := &messageBranchState{ParentMessageID: &messages[1].ID}
		if retry {
			branch.ParentMessageID = &messages[4].ID
			branch.ReuseUserMessage = &messages[4]
		}
		current, msg, err := service.prepareImageEdit(t.Context(), input, branch, route)
		if err != nil || len(current) != 0 || len(msg.Parts) != 3 {
			t.Fatalf("retry %v: current=%v, parts=%d, error=%v", retry, current, len(msg.Parts), err)
		}
		if msg.Parts[1].FileName != "source.png" || msg.Parts[2].FileName != "result.png" {
			t.Fatal("missing reference image data")
		}
		_, transcript, _ := strings.Cut(msg.Parts[0].Text, "\n")
		var turns []imageEditTurn
		if err := json.Unmarshal([]byte(transcript), &turns); err != nil {
			t.Fatal(err)
		}
		if len(turns) != 3 || turns[0].Images[0] != 1 || turns[1].Images[0] != 2 || turns[1].Text != "first edit" || turns[2].Text != input.Prompt {
			t.Fatalf("unexpected edit history: %#v", turns)
		}
	}
	input.FileIDs = []string{"result"}
	current, msg, err := service.prepareImageEdit(t.Context(), input, &messageBranchState{}, route)
	if err != nil || len(current) != 1 || len(msg.Parts) != 2 || msg.Parts[1].FileName != "result.png" || msg.Parts[0].Text != input.Prompt {
		t.Fatalf("new conversation used unexpected context: %v, %v, %v", current, msg, err)
	}
}
