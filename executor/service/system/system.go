package system

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/config"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/rs/zerolog/log"
)

type SystemService struct{}

// GetSystemInfo returns the current system info (version, configured ADB path)
func (s *SystemService) GetSystemInfo(c *gin.Context) {
	cfg := config.GetConfig()
	adbPath := ""
	if cfg != nil {
		adbPath = cfg.ADB.Path
	}

	version := global.Version
	if version == "" {
		// Fallback to default when version is not initialized (e.g. dev builds)
		version = "0.1.0"
	}

	c.JSON(http.StatusOK, model.SystemInfo{
		Version: version,
		ADBPath: adbPath,
	})
}

// UpdateADBConfig updates the ADB path configuration
func (s *SystemService) UpdateADBConfig(c *gin.Context) {
	var req model.ADBConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate ADB path
	adbName := "adb"
	if runtime.GOOS == "windows" {
		adbName = "adb.exe"
	}

	fullPath := filepath.Join(req.Path, adbName)
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("ADB executable not found at %s", fullPath)})
		return
	}

	// Update config
	cfg := config.GetConfig()
	if cfg == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Configuration not initialized"})
		return
	}

	cfg.ADB.Path = req.Path
	if err := config.Save(cfg); err != nil {
		log.Error().Err(err).Msg("failed to save config")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save configuration"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "ADB configuration updated successfully"})
}

// GetADBEnvPath returns the path of adb in system environment variables
func (s *SystemService) GetADBEnvPath(c *gin.Context) {
	path, err := exec.LookPath("adb")
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "ADB not found in system PATH"})
		return
	}

	// If found, return the directory containing adb
	dir := filepath.Dir(path)
	c.JSON(http.StatusOK, model.ADBEnvInfo{
		Path: dir,
	})
}
