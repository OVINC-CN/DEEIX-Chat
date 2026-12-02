package mysql

import (
	"testing"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/schema"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/testdata/mysqltest"
	"gorm.io/gorm"
)

func TestMySQLBaseline(t *testing.T) {
	db, err := mysqltest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		for _, step := range []func(*gorm.DB) error{schema.Migrate, schema.SeedLLMSettings, schema.SeedModelVendors, schema.SeedUIComponents, schema.SeedPermissionGroups, schema.SeedBillingCatalog} {
			if err := step(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, table := range []string{"file_chunks", "chat_message_chunks", "user_memories", "knowledge_bases", "content_moderation_events", "content_moderation_daily_stats"} {
		if db.Migrator().HasTable(table) {
			t.Errorf("unexpected table %s", table)
		}
	}
}
