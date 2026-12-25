// Command db-init creates a new PostgreSQL installation from the current models.
package main

import (
	"fmt"
	"log"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/authz"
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
	return model.PrepareDatabase(model.DB, model.LOG_DB, model.SchemaCreate, authz.SeedBuiltInRoles)
}
