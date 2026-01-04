package model

type ADBConfig struct {
	Path string `json:"path" binding:"required"`
}

type SystemInfo struct {
	Version string `json:"version"`
	ADBPath string `json:"adb_path"`
}

type ADBEnvInfo struct {
	Path string `json:"path"`
}
