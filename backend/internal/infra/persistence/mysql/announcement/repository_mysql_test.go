package announcement

import (
	"context"
	"testing"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/testdata/mysqltest"
	"gorm.io/gorm"
)

func TestDismissAnnouncementTodayMySQLUsesDeclaredUniqueIndex(t *testing.T) {
	db := openAnnouncementMySQLTestDB(t)
	if !db.Migrator().HasIndex(&models.AnnouncementUserState{}, "idx_announcement_user_states_version") {
		t.Fatal("expected announcement user state version unique index")
	}

	now := time.Date(2026, 6, 6, 16, 42, 0, 0, time.UTC)
	item := models.Announcement{
		Title:           "notice",
		ContentMarkdown: "content",
		Status:          "active",
		Type:            "info",
	}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("create announcement: %v", err)
	}

	repo := NewRepo(db)
	if err := repo.DismissAnnouncementToday(context.Background(), 1, item.ID, item.UpdatedAt, now, now.Add(8*time.Hour)); err != nil {
		t.Fatalf("dismiss announcement first time: %v", err)
	}
	if err := repo.DismissAnnouncementToday(context.Background(), 1, item.ID, item.UpdatedAt, now, now.Add(12*time.Hour)); err != nil {
		t.Fatalf("dismiss announcement second time: %v", err)
	}

	var count int64
	if err := db.Model(&models.AnnouncementUserState{}).Count(&count).Error; err != nil {
		t.Fatalf("count states: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one upserted state, got %d", count)
	}
}

func openAnnouncementMySQLTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := mysqltest.Open(t)
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("resolve sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	if err := db.AutoMigrate(&models.Announcement{}, &models.AnnouncementUserState{}); err != nil {
		t.Fatalf("migrate announcement tables: %v", err)
	}
	return db
}
