package user

import (
	"context"
	"errors"
	"testing"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/testdata/mysqltest"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

func TestUpdateFieldsKeepsLastSuperAdminProtected(t *testing.T) {
	db, err := mysqltest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&models.User{}); err != nil {
		t.Fatal(err)
	}
	userItem := models.User{
		PublicID: "superadmin_public_id",
		Username: "root",
		Role:     models.RoleSuperAdmin,
		Status:   models.UserStatusActive,
		Timezone: "Etc/UTC",
		Locale:   "en-US",
	}
	if err := db.Create(&userItem).Error; err != nil {
		t.Fatalf("create superadmin: %v", err)
	}

	nextRole := models.RoleAdmin
	_, err = NewRepo(db).UpdateFields(context.Background(), userItem.ID, repository.UpdateUserFieldsInput{
		Role: &nextRole,
	})
	if !errors.Is(err, repository.ErrLastSuperAdminRoleChange) {
		t.Fatalf("expected last superadmin guard, got %v", err)
	}

	var persisted models.User
	if err := db.First(&persisted, userItem.ID).Error; err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if persisted.Role != models.RoleSuperAdmin {
		t.Fatalf("expected role to remain %q, got %q", models.RoleSuperAdmin, persisted.Role)
	}
}
