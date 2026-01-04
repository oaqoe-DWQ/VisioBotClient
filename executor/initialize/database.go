package initialize

import (
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// InitDB initializes the SQLite database
func InitDB() (*gorm.DB, error) {
	// Determine database path
	dbPath := "data/visiobot.db"
	if global.Config != nil && global.Config.Storage.Root != "" {
		dbPath = filepath.Join(global.Config.Storage.Root, "visiobot.db")
	}

	// Create directory if it doesn't exist
	if err := ensureDir(filepath.Dir(dbPath)); err != nil {
		return nil, err
	}

	// Open database connection
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent), // Disable GORM logging, use zerolog instead
	})
	if err != nil {
		return nil, err
	}

	// Auto migrate models
	if err := db.AutoMigrate(
		&model.LLMModel{},
		&model.UICase{},
		&model.UICaseStep{},
		&model.Screenshot{},
		&model.UIAgentTask{},
		&model.UIAgentStep{},
		&model.LLMInteraction{},
		&model.QiniuConfig{},
		&model.DeviceRecord{},
		&model.TestReport{},
		&model.TestSuite{},
		&model.TestReportStep{},
	); err != nil {
		return nil, err
	}

	log.Info().Str("path", dbPath).Msg("Database initialized")

	return db, nil
}

// ensureDir ensures the directory exists, creating it if necessary
func ensureDir(dir string) error {
	return os.MkdirAll(dir, 0755)
}
