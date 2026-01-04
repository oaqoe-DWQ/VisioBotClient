package model

import (
	"time"

	"gorm.io/gorm"
)

// QiniuConfig represents the Qiniu Cloud Storage configuration
type QiniuConfig struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	Zone          string `gorm:"not null;default:'ZoneHuadong'" json:"zone"` // 存储区域 (ZoneHuadong, ZoneHuabei, etc.)
	Bucket        string `gorm:"not null" json:"bucket"`                     // 空间名称
	ImgPath       string `json:"img_path"`                                   // CDN加速域名
	AccessKey     string `gorm:"not null" json:"access_key"`                 // 秘钥AK
	SecretKey     string `gorm:"not null" json:"secret_key"`                 // 秘钥SK
	UseHTTPS      bool   `gorm:"default:false" json:"use_https"`             // 是否使用https
	UseCdnDomains bool   `gorm:"default:false" json:"use_cdn_domains"`       // 上传是否使用CDN上传加速
	Folder        string `json:"folder"`                                     // 文件夹名称（可选）
	ExpireDays    int    `gorm:"default:0" json:"expire_days"`               // 资源过期天数（0表示不过期）
}

// TableName specifies the table name for QiniuConfig
func (QiniuConfig) TableName() string {
	return "qiniu_configs"
}

// UpdateQiniuConfigRequest represents a request to update Qiniu configuration
// String fields use pointers to distinguish between unset (nil) and empty string ("")
// This allows clearing optional fields like img_path and folder
type UpdateQiniuConfigRequest struct {
	Zone          *string `json:"zone"`
	Bucket        *string `json:"bucket"`
	ImgPath       *string `json:"img_path"` // Optional, can be cleared
	AccessKey     *string `json:"access_key"`
	SecretKey     *string `json:"secret_key"`
	UseHTTPS      *bool   `json:"use_https"`
	UseCdnDomains *bool   `json:"use_cdn_domains"`
	Folder        *string `json:"folder"` // Optional, can be cleared
	ExpireDays    *int    `json:"expire_days"`
}

// QiniuConfigResponse represents a response containing Qiniu configuration
type QiniuConfigResponse struct {
	Config  *QiniuConfig `json:"config"`
	Message string       `json:"message,omitempty"`
}
