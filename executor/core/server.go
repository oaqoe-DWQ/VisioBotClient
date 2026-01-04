package core

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"

	"github.com/lingcetech/visiobotclient/executor/config"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/initialize"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/service/device"
	"github.com/lingcetech/visiobotclient/executor/service/task"
	"github.com/rs/zerolog/log"
)

// RunServer starts the HTTP server
func RunServer() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load config")
	}
	global.Config = cfg
	config.SetConfig(cfg) // Also set in config package for GetConfig()
	// Set global version string only if not already set by caller
	if global.Version == "" {
		if cfg.Server.Version != "" {
			global.Version = cfg.Server.Version
		} else {
			// default version if not set
			global.Version = "0.1.0"
		}
	}

	// Parse configured version end time only if not already set (format: "2006-01-02 15:04:05")
	if global.VersionEndTime.IsZero() && cfg.Security.VersionEndTime != "" {
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", cfg.Security.VersionEndTime, time.Local); err == nil {
			global.VersionEndTime = t
		}
	}

	var token string
	var port int

	// Check DEBUG_MODE environment variable
	debugMode := os.Getenv("DEBUG_MODE")
	if debugMode == "true" {
		// Use hardcoded values in debug mode
		port = 60214
		token = "9d81cfedd10275b891c0b8c46371d46d"
		log.Info().Msg("DEBUG_MODE=true: Using hardcoded port and token")
	} else {
		// Read from environment variables or use defaults
		// Read EXECUTOR_PORT from environment
		if envPort := os.Getenv("EXECUTOR_PORT"); envPort != "" {
			if p, err := strconv.Atoi(envPort); err == nil {
				port = p
			} else {
				log.Warn().Str("EXECUTOR_PORT", envPort).Msg("Invalid EXECUTOR_PORT, using config/default")
			}
		}

		// Read EXECUTOR_TOKEN from environment
		if envToken := os.Getenv("EXECUTOR_TOKEN"); envToken != "" {
			token = envToken
		}

		// If port not set from env, use config or find available port
		if port == 0 {
			port = cfg.Server.Port
			if port == 0 {
				var perr error
				port, perr = findAvailablePort()
				if perr != nil {
					log.Fatal().Err(perr).Msg("failed to find available port")
				}
			}
		}

		// If token not set from env, generate or use config
		if token == "" {
			token = generateToken()
			if cfg.Security.TokenMode == "fixed" && cfg.Security.FixedToken != "" {
				token = cfg.Security.FixedToken
			}
		}
	}

	global.ExecutorToken = token
	global.ExecutorPort = port

	// Initialize database
	db, err := initialize.InitDB()
	if err != nil {
		log.Fatal().Err(err).Msg("failed to initialize database")
	}
	global.DB = db

	// Set default model (first model in database)
	var firstModel model.LLMModel
	if err := db.First(&firstModel).Error; err == nil {
		global.CurrentModelID = firstModel.ID
		log.Info().Uint("model_id", firstModel.ID).Str("model_name", firstModel.Name).Msg("Default model set")
	}

	// Cleanup running tasks on startup
	cleanupTasksOnStartup()

	// Start device monitor
	if err := device.Monitor.Start(); err != nil {
		log.Error().Err(err).Msg("failed to start device monitor")
	} else {
		log.Info().Msg("Device monitor started successfully")
	}

	// Initialize router
	router := initialize.Routers()
	global.GVA_ENGINE = router

	// Print startup info
	log.Info().
		Str("host", cfg.Server.Host).
		Int("port", port).
		Str("token", token).
		Msg("Starting VisioBot Executor")

	// Output connection info for Tauri to read
	fmt.Printf("EXECUTOR_PORT=%d\n", port)
	fmt.Printf("EXECUTOR_TOKEN=%s\n", token)

	// Create server
	host := cfg.Server.Host
	if host == "" {
		host = "127.0.0.1"
	}
	address := fmt.Sprintf("%s:%d", host, port)
	srv := &http.Server{
		Addr:           address,
		Handler:        router,
		ReadTimeout:    60 * time.Second,
		WriteTimeout:   60 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	// Start server
	log.Info().Str("address", address).Msg("HTTP server started")

	// Auto open browser
	go func() {
		time.Sleep(500 * time.Millisecond) // Wait for server to be ready
		url := fmt.Sprintf("http://%s", address)
		openBrowser(url)
	}()

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal().Err(err).Msg("server error")
	}
}

// openBrowser opens the specified URL in the default browser
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		log.Warn().Str("os", runtime.GOOS).Msg("Unsupported OS for opening browser")
		return
	}
	if err := cmd.Start(); err != nil {
		log.Warn().Err(err).Msg("Failed to open browser")
	} else {
		log.Info().Str("url", url).Msg("Browser opened")
	}
}

// generateToken creates a random security token
func generateToken() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		log.Warn().Err(err).Msg("failed to generate random token, using timestamp")
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}

// findAvailablePort finds an available port on localhost
func findAvailablePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

// cleanupTasksOnStartup stops all running tasks on service startup
func cleanupTasksOnStartup() {
	// Cleanup in-memory tasks
	taskCount := task.CleanupRunningTasks()
	if taskCount > 0 {
		log.Info().Int("count", taskCount).Msg("Stopped running in-memory tasks on startup")
	}

	// Cleanup database tasks (UIAgentTask)
	now := time.Now()
	updateResult := global.DB.Model(&model.UIAgentTask{}).
		Where("status = ?", "running").
		Updates(map[string]interface{}{
			"status":       "stopped",
			"completed_at": &now,
		})
	if updateResult.Error == nil && updateResult.RowsAffected > 0 {
		log.Info().Int64("count", updateResult.RowsAffected).Msg("Stopped running database tasks on startup")
	} else if updateResult.Error != nil {
		log.Warn().Err(updateResult.Error).Msg("Failed to stop running database tasks")
	}
}
