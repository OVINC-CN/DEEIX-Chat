// Package mysqltest allocates a separate, disposable MySQL schema for each repository test.
package mysqltest

import (
	"os"
	"strings"
	"testing"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/mysqlconn"

	driver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func Open(t *testing.T) (*gorm.DB, error) {
	t.Helper()
	raw := os.Getenv("DEEIX_TEST_MYSQL_DSN")
	if raw == "" {
		t.Skip("set DEEIX_TEST_MYSQL_DSN to run MySQL integration tests")
	}
	cfg, err := driver.ParseDSN(raw)
	if err != nil {
		return nil, err
	}
	cfg.DBName = ""
	mysqlconn.Configure(cfg)
	admin, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	pool, err := admin.DB()
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = pool.Close() })
	name := "ovinc_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := admin.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin").Error; err != nil {
		return nil, err
	}
	t.Cleanup(func() {
		if err := admin.Exec("DROP DATABASE " + name).Error; err != nil {
			t.Error(err)
		}
	})
	cfg.DBName = name
	db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{})
	if err == nil {
		p, e := db.DB()
		if e != nil {
			return nil, e
		}
		t.Cleanup(func() { _ = p.Close() })
	}
	return db, err
}
