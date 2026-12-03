package dberror

import (
	"errors"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// IsRecordNotFound 判断底层错误是否表示记录不存在。
func IsRecordNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

// IsUniqueConstraint 判断底层错误是否表示唯一约束冲突。
func IsUniqueConstraint(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

// Translate 将通用数据库错误映射为仓储契约错误。
func Translate(err error) error {
	if err == nil {
		return nil
	}
	if IsRecordNotFound(err) {
		return repository.ErrNotFound
	}
	if IsUniqueConstraint(err) {
		return repository.ErrDuplicate
	}
	return err
}

// IsMissingTable reports a MySQL missing-table error for legacy data cleanup.
func IsMissingTable(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1146
}
