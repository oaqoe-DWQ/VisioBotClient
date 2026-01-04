package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Load reads config from file + env and returns merged Config with defaults applied.
func Load() (*Config, error) {
	v := viper.New()

	// Defaults
	v.SetDefault("server.host", "127.0.0.1")
	v.SetDefault("server.port", 0) // 0 = auto allocate

	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "console")

	v.SetDefault("security.token_mode", "auto")
	v.SetDefault("security.allowed_origins", []string{
		"tauri://localhost",
		"http://127.0.0.1:5173",
		"http://localhost:5173",
	})

	v.SetDefault("storage.root", "./data")

	// Config file path: ENV EXECUTOR_CONFIG or ./config/config.yaml
	configPath := os.Getenv("EXECUTOR_CONFIG")
	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.AddConfigPath(".")
		v.AddConfigPath("./config")
		v.SetConfigName("config")
		v.SetConfigType("yaml")
	}

	// ENV overrides, prefix EXECUTOR_
	v.SetEnvPrefix("EXECUTOR")
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Optional config file
	if err := v.ReadInConfig(); err != nil {
		// If the file is missing, continue with defaults/env
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("load config: %w", err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	// Check ADB path
	if cfg.ADB.Path != "" {
		if _, err := os.Stat(cfg.ADB.Path); os.IsNotExist(err) {
			cfg.ADB.Path = ""
		}
	}

	return &cfg, nil
}

// Save writes the config to file
func Save(cfg *Config) error {
	v := viper.New()
	v.Set("server", cfg.Server)
	v.Set("log", cfg.Log)
	v.Set("security", cfg.Security)
	v.Set("storage", cfg.Storage)
	v.Set("adb", cfg.ADB)
	v.Set("ai", cfg.AI)
	v.Set("qiniu", cfg.Qiniu)

	configPath := os.Getenv("EXECUTOR_CONFIG")
	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		// Default to ./config/config.yaml if not set
		v.SetConfigFile("config/config.yaml")
	}

	// Create directory if not exists
	if err := os.MkdirAll("config", 0755); err != nil {
		return err
	}

	return v.WriteConfig()
}
