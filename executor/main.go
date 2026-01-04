package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	serverConfig "github.com/lingcetech/lingce/server/config"
	serverCore "github.com/lingcetech/lingce/server/core"
	serverGlobal "github.com/lingcetech/lingce/server/global"
	"github.com/lingcetech/visiobotclient/executor/config"
	"github.com/lingcetech/visiobotclient/executor/core"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	_ "go.uber.org/automaxprocs"
	"go.uber.org/zap"
)

func main() {
	// Initialize logger
	initLogger()
	initZapLogger()

	// Load config for ADB path
	cfg, err := config.Load()
	if err != nil {
		log.Warn().Err(err).Msg("failed to load config, using defaults")
		// Use default empty config if load fails, to allow startADBServer to proceed with default "adb"
		cfg = &config.Config{}
	}
	config.SetConfig(cfg)

	// Ensure adb server is started once on executor startup.
	if err := startADBServer(); err != nil {
		log.Error().Err(err).Msg("failed to start adb server on startup")
	} else {
		log.Info().Msg("adb server started or already running")
	}

	log.Info().Msg("VisioBot Executor starting...")

	// Start device monitor
	// Note: This needs to be started after database is initialized in core.RunServer()
	// So we'll start it in core.RunServer() after DB init
	// Use build-time constants for versioning (update `executor/version.go` when packaging)
	global.Version = BuildVersion
	if t, err := BuildVersionEnd(); err == nil {
		global.VersionEndTime = t
	}

	// Run server
	core.RunServer()
}

// startADBServer runs `adb start-server` with a short timeout to make sure the adb
// daemon is up before handling any device-related work.
func startADBServer() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg := config.GetConfig()
	adbCmd := "adb"
	if cfg != nil && cfg.ADB.Path != "" {
		adbCmd = filepath.Join(cfg.ADB.Path, "adb")
	}

	cmd := exec.CommandContext(ctx, adbCmd, "start-server")
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Include adb output in error for easier debugging.
		return fmt.Errorf("adb start-server failed: %v, output: %s", err, string(output))
	}
	return nil
}

func initLogger() {
	// Configure zerolog
	zerolog.TimeFieldFormat = time.RFC3339

	// Use console writer for development
	log.Logger = log.Output(zerolog.ConsoleWriter{
		Out:        os.Stderr,
		TimeFormat: "15:04:05",
	})

	// Set log level
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	if os.Getenv("DEBUG") == "true" {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}
}

// initZapLogger initializes zap logger using lingce/server's global logger settings.
func initZapLogger() {
	// Minimal zap config defaults
	serverGlobal.GVA_CONFIG.Zap = serverConfig.Zap{
		Level:         "debug",
		Prefix:        "",
		Format:        "console",
		Director:      "./logs",
		EncodeLevel:   "LowercaseColorLevelEncoder",
		StacktraceKey: "stacktrace",
		ShowLine:      true,
		LogInConsole:  true,
		RetentionDay:  7,
	}

	zapLogger := serverCore.Zap()
	serverGlobal.GVA_LOG = zapLogger
	zap.ReplaceGlobals(zapLogger)

	// Expose the same logger inside executor/global for direct calls.
	global.GVA_LOG = zapLogger
	global.Log = zapLogger
}
