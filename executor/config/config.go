package config

type Server struct {
	Host string `mapstructure:"host" json:"host" yaml:"host"` // default 127.0.0.1
	Port int    `mapstructure:"port" json:"port" yaml:"port"` // 0 = auto
	// Version string for health and versioning
	Version string `mapstructure:"version" json:"version" yaml:"version"`
}

type Log struct {
	Level  string `mapstructure:"level" json:"level" yaml:"level"`    // info|debug|warn|error
	Format string `mapstructure:"format" json:"format" yaml:"format"` // console|json
}

type Security struct {
	TokenMode      string   `mapstructure:"token_mode" json:"token_mode" yaml:"token_mode"`                // auto|fixed
	FixedToken     string   `mapstructure:"fixed_token" json:"fixed_token" yaml:"fixed_token"`             // used when token_mode=fixed
	AllowedOrigins []string `mapstructure:"allowed_origins" json:"allowed_origins" yaml:"allowed_origins"` // CORS allowlist
	// VersionEndTime optionally sets an end-of-life timestamp in format "2006-01-02 15:04:05"
	VersionEndTime string `mapstructure:"version_end_time" json:"version_end_time" yaml:"version_end_time"`
}

type Storage struct {
	Root string `mapstructure:"root" json:"root" yaml:"root"` // base dir for artifacts/logs
}

type AI struct {
	Provider string `mapstructure:"provider" json:"provider" yaml:"provider"`
	BaseURL  string `mapstructure:"base_url" json:"base_url" yaml:"base_url"`
	APIKey   string `mapstructure:"api_key" json:"api_key" yaml:"api_key"`
	Model    string `mapstructure:"model" json:"model" yaml:"model"`
}

type Qiniu struct {
	Zone          string `mapstructure:"zone" json:"zone" yaml:"zone"`                                  // 存储区域 (ZoneHuadong, ZoneHuabei, etc.)
	Bucket        string `mapstructure:"bucket" json:"bucket" yaml:"bucket"`                            // 空间名称
	ImgPath       string `mapstructure:"img_path" json:"img_path" yaml:"img_path"`                      // CDN加速域名
	AccessKey     string `mapstructure:"access_key" json:"access_key" yaml:"access_key"`                // 秘钥AK
	SecretKey     string `mapstructure:"secret_key" json:"secret_key" yaml:"secret_key"`                // 秘钥SK
	UseHTTPS      bool   `mapstructure:"use_https" json:"use_https" yaml:"use_https"`                   // 是否使用https
	UseCdnDomains bool   `mapstructure:"use_cdn_domains" json:"use_cdn_domains" yaml:"use_cdn_domains"` // 上传是否使用CDN上传加速
	Folder        string `mapstructure:"folder" json:"folder" yaml:"folder"`                            // 文件夹名称（可选）
	ExpireDays    int    `mapstructure:"expire_days" json:"expire_days" yaml:"expire_days"`             // 资源过期天数（0表示不过期）
}

type ADB struct {
	Path string `mapstructure:"path" json:"path" yaml:"path"`
}

type Config struct {
	Server   Server   `mapstructure:"server" json:"server" yaml:"server"`
	Log      Log      `mapstructure:"log" json:"log" yaml:"log"`
	Security Security `mapstructure:"security" json:"security" yaml:"security"`
	Storage  Storage  `mapstructure:"storage" json:"storage" yaml:"storage"`
	ADB      ADB      `mapstructure:"adb" json:"adb" yaml:"adb"`
	AI       AI       `mapstructure:"ai" json:"ai" yaml:"ai"`
	Qiniu    Qiniu    `mapstructure:"qiniu" json:"qiniu" yaml:"qiniu"`
}

var globalConfig *Config

// SetConfig sets the global config instance
func SetConfig(cfg *Config) {
	globalConfig = cfg
}

// GetConfig returns the global config instance
func GetConfig() *Config {
	return globalConfig
}
