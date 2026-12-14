// Command db-init creates a new PostgreSQL installation from the current models.
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/authz"
	"gorm.io/gorm"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
	log.Print("PostgreSQL 初始化完成")
}

func run() error {
	if err := model.InitDB(); err != nil {
		return fmt.Errorf("连接主库失败: %w", err)
	}
	defer model.CloseDB()
	if err := model.InitLogDB(); err != nil {
		return fmt.Errorf("连接日志库失败: %w", err)
	}
	return initialize(model.DB, model.LOG_DB)
}

func initialize(mainDB, logDB *gorm.DB) error {
	return mainDB.Transaction(func(tx *gorm.DB) error {
		if err := model.CreateMainSchema(tx); err != nil {
			return fmt.Errorf("创建主库失败: %w", err)
		}
		if err := model.SeedMainDatabase(tx); err != nil {
			return err
		}
		if err := authz.SeedBuiltInRoles(tx); err != nil {
			return fmt.Errorf("初始化权限失败: %w", err)
		}
		if mainDB == logDB {
			return model.CreateLogSchema(tx, time.Now())
		}
		return logDB.Transaction(func(logs *gorm.DB) error { return model.CreateLogSchema(logs, time.Now()) })
	})
}
