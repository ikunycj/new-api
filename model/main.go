package model

import (
	"errors"
	"log"
	"os"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	commonGroupCol = `"group"`
	commonKeyCol   = `"key"`
)

var DB *gorm.DB

var LOG_DB *gorm.DB

func openDatabase(envName string) (*gorm.DB, error) {
	dsn := os.Getenv(envName)
	if dsn == "" {
		return nil, errors.New(envName + " is required for PostgreSQL")
	}
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true}), &gorm.Config{PrepareStmt: true})
	if err != nil {
		return nil, err
	}
	if common.DebugEnabled {
		db = db.Debug()
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxIdleConns(common.GetEnvOrDefault("SQL_MAX_IDLE_CONNS", 100))
	pool.SetMaxOpenConns(common.GetEnvOrDefault("SQL_MAX_OPEN_CONNS", 1000))
	pool.SetConnMaxLifetime(time.Second * time.Duration(common.GetEnvOrDefault("SQL_MAX_LIFETIME", 60)))
	return db, nil
}

func InitDB() error {
	db, err := openDatabase("SQL_DSN")
	if err != nil {
		return err
	}
	DB = db
	common.SetMainDatabaseType(common.DatabaseTypePostgreSQL)
	return nil
}

func InitLogDB() error {
	if os.Getenv("LOG_SQL_DSN") == "" {
		LOG_DB = DB
		common.SetLogDatabaseType(common.MainDatabaseType())
	} else {
		db, err := openDatabase("LOG_SQL_DSN")
		if err != nil {
			return err
		}
		LOG_DB = db
		common.SetLogDatabaseType(common.DatabaseTypePostgreSQL)
	}
	return nil
}

func closeDB(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	err = sqlDB.Close()
	return err
}

func CloseDB() error {
	if LOG_DB != nil && LOG_DB != DB {
		err := closeDB(LOG_DB)
		if err != nil {
			return err
		}
	}
	return closeDB(DB)
}

var (
	lastPingTime time.Time
	pingMutex    sync.Mutex
)

func PingDB() error {
	pingMutex.Lock()
	defer pingMutex.Unlock()

	if time.Since(lastPingTime) < time.Second*10 {
		return nil
	}

	sqlDB, err := DB.DB()
	if err != nil {
		log.Printf("Error getting sql.DB from GORM: %v", err)
		return err
	}

	err = sqlDB.Ping()
	if err != nil {
		log.Printf("Error pinging DB: %v", err)
		return err
	}

	lastPingTime = time.Now()
	common.SysLog("Database pinged successfully")
	return nil
}
