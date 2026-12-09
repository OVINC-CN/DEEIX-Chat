package conversation

import (
	"encoding/json"
	"testing"

	"github.com/gin-gonic/gin/binding"
)

func TestMessageOptionsPreserveExplicitEmptyConfiguration(t *testing.T) {
	var omitted SendMessageRequest
	if got := sanitizeMessageOptions(omitted.Options); got != nil {
		t.Fatalf("expected omitted options to remain nil, got %#v", got)
	}
	for _, body := range []string{`{"options":{}}`, `{"options":{"model":"reserved"}}`} {
		var request SendMessageRequest
		if err := json.Unmarshal([]byte(body), &request); err != nil {
			t.Fatal(err)
		}
		if got := sanitizeMessageOptions(request.Options); got == nil || len(got) != 0 {
			t.Fatalf("expected an explicit empty configuration after sanitizing %s, got %#v", body, got)
		}
	}
}

func TestRequiredConversationBooleanFieldsAcceptExplicitFalse(t *testing.T) {
	falseValue := false

	for name, request := range map[string]any{
		"star":    SetConversationStarRequest{Starred: &falseValue},
		"archive": SetConversationArchiveRequest{Archived: &falseValue},
	} {
		t.Run(name, func(t *testing.T) {
			if err := binding.Validator.ValidateStruct(request); err != nil {
				t.Fatalf("expected explicit false to pass validation: %v", err)
			}
		})
	}
}

func TestRequiredConversationBooleanFieldsRejectMissingValues(t *testing.T) {
	for name, request := range map[string]any{
		"star":    SetConversationStarRequest{},
		"archive": SetConversationArchiveRequest{},
	} {
		t.Run(name, func(t *testing.T) {
			if err := binding.Validator.ValidateStruct(request); err == nil {
				t.Fatal("expected missing required boolean to fail validation")
			}
		})
	}
}

func TestConversationLabelsRequestAllowsExplicitEmptyList(t *testing.T) {
	labels := []string{}
	request := UpdateConversationLabelsRequest{Labels: &labels}
	if err := binding.Validator.ValidateStruct(request); err != nil {
		t.Fatalf("expected explicit empty labels to pass validation: %v", err)
	}
}

func TestConversationLabelsRequestRejectsMissingOrOversizedValues(t *testing.T) {
	tooMany := []string{"1", "2", "3", "4", "5", "6", "7"}
	tooLong := []string{"1234567890123456789012345"}
	for name, request := range map[string]UpdateConversationLabelsRequest{
		"missing":  {},
		"too_many": {Labels: &tooMany},
		"too_long": {Labels: &tooLong},
	} {
		t.Run(name, func(t *testing.T) {
			if err := binding.Validator.ValidateStruct(request); err == nil {
				t.Fatal("expected invalid labels request to fail validation")
			}
		})
	}
}
