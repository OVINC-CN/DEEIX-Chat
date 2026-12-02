package mysql

import (
	"errors"
	"log"
	"os"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/mysqlconn"

	driver "github.com/go-sql-driver/mysql"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/schema"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// New 初始化 MySQL 连接并执行迁移与种子数据。
func New(cfg config.Config) (*gorm.DB, error) {
	dsn, err := driver.ParseDSN(cfg.MySQLDSN)
	if err != nil || dsn.DBName == "" {
		return nil, errors.New("invalid MySQL DSN: specify a database")
	}
	mysqlconn.Configure(dsn)
	db, err := gorm.Open(gormmysql.Open(dsn.FormatDSN()), newGORMConfig(cfg))
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			if pool, e := db.DB(); e == nil {
				_ = pool.Close()
			}
		}
	}()
	if err = configureTracing(db, cfg); err != nil {
		return nil, err
	}
	if err = configureConnectionPool(db, cfg); err != nil {
		return nil, err
	}

	if err = schema.Migrate(db); err != nil {
		return nil, err
	}
	if err = schema.SeedLLMSettings(db); err != nil {
		return nil, err
	}
	if err = schema.SeedModelVendors(db); err != nil {
		return nil, err
	}
	if err = schema.SeedUIComponents(db); err != nil {
		return nil, err
	}

	if err = schema.SeedPermissionGroups(db); err != nil {
		return nil, err
	}

	if err = schema.SeedBillingCatalog(db); err != nil {
		return nil, err
	}

	ready = true
	return db, nil
}

func newGORMConfig(cfg config.Config) *gorm.Config {
	gormConfig := &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	}
	if cfg.IsProduction() {
		gormConfig.Logger = productionGORMLogger()
	}
	return gormConfig
}

func productionGORMLogger() gormlogger.Interface {
	return gormlogger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), gormlogger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  gormlogger.Warn,
		IgnoreRecordNotFoundError: true,
		Colorful:                  false,
	})
}

func configureConnectionPool(db *gorm.DB, cfg config.Config) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}

	maxOpen := cfg.MySQLMaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 30
	}
	maxIdle := cfg.MySQLMaxIdleConns
	if maxIdle <= 0 {
		maxIdle = 10
	}
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}

	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)

	if cfg.MySQLConnMaxLifetimeMin > 0 {
		sqlDB.SetConnMaxLifetime(time.Duration(cfg.MySQLConnMaxLifetimeMin) * time.Minute)
	}
	if cfg.MySQLConnMaxIdleTimeMin > 0 {
		sqlDB.SetConnMaxIdleTime(time.Duration(cfg.MySQLConnMaxIdleTimeMin) * time.Minute)
	}
	return nil
}
