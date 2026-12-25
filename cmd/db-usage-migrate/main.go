// Command db-usage-migrate converts a stopped legacy log database.
package main

import (
	"flag"
	"log"
	"os"

	"github.com/QuantumNous/new-api/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	apply := flag.Bool("apply", false, "commit after validation instead of rolling back")
	flag.Parse()
	dsn := os.Getenv("LOG_SQL_DSN")
	if dsn == "" {
		dsn = os.Getenv("SQL_DSN")
	}
	if dsn == "" || os.Getenv("TZ") == "" {
		log.Fatal("set LOG_SQL_DSN or SQL_DSN and the application's TZ")
	}
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true}),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatal("cannot connect to the log database")
	}
	report, err := model.UpgradeUsageHistory(db, *apply)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("committed=%t from=%d until=%d detail_from=%d retained=%d expired=%d usage_5m=%d usage_1h=%d usage_1d=%d",
		*apply, report.From, report.Until, report.DetailFrom, report.Retained, report.Expired,
		report.FiveMinutes, report.Hours, report.Days)
}
