package persistence

import (
	"fmt"
	"strings"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/mysql"
	"gorm.io/gorm"
)

func Open(cfg config.Config) (*gorm.DB, error) {
	if driver := strings.ToLower(strings.TrimSpace(cfg.DatabaseDriver)); driver != "" && driver != "mysql" {
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}
	return mysql.New(cfg)
}
