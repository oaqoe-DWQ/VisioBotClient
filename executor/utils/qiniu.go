package utils

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/lingcetech/visiobotclient/executor/config"
	"github.com/qiniu/go-sdk/v7/auth/qbox"
	"github.com/qiniu/go-sdk/v7/storage"
	"go.uber.org/zap"
)

// QiniuUploader handles file uploads to Qiniu Cloud Storage
type QiniuUploader struct {
	config *config.Qiniu
	mac    *qbox.Mac
	cfg    *storage.Config
}

// NewQiniuUploader creates a new Qiniu uploader instance
func NewQiniuUploader(cfg *config.Qiniu) (*QiniuUploader, error) {
	if cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, errors.New("qiniu config is incomplete: bucket, access_key, and secret_key are required")
	}

	mac := qbox.NewMac(cfg.AccessKey, cfg.SecretKey)
	storageCfg := qiniuConfig(cfg)

	return &QiniuUploader{
		config: cfg,
		mac:    mac,
		cfg:    storageCfg,
	}, nil
}

// UploadBytes uploads byte data to Qiniu and returns the key and URL
func (q *QiniuUploader) UploadBytes(ctx context.Context, data []byte, filename string) (key string, url string, err error) {
	// Generate file key with folder prefix if configured
	fileKey := filename
	if q.config.Folder != "" {
		// Use filepath.Join for cross-platform compatibility, then normalize to forward slashes for URL
		fileKey = filepath.Join(q.config.Folder, filename)
		// Normalize path separators to forward slashes for URL (filepath.Join may use backslashes on Windows)
		fileKey = strings.ReplaceAll(fileKey, "\\", "/")
	}

	// Create upload token
	putPolicy := storage.PutPolicy{
		Scope: q.config.Bucket,
	}

	// Set expiration if configured
	if q.config.ExpireDays > 0 {
		putPolicy.Expires = uint64(time.Now().Add(time.Duration(q.config.ExpireDays) * 24 * time.Hour).Unix())
	}

	upToken := putPolicy.UploadToken(q.mac)

	// Upload file
	formUploader := storage.NewFormUploader(q.cfg)
	ret := storage.PutRet{}
	putExtra := storage.PutExtra{}

	err = formUploader.Put(ctx, &ret, upToken, fileKey, bytes.NewReader(data), int64(len(data)), &putExtra)
	if err != nil {
		return "", "", fmt.Errorf("qiniu upload failed: %w", err)
	}

	// Build URL
	// If ImgPath is provided, use it; otherwise construct default Qiniu domain
	if q.config.ImgPath != "" {
		// Ensure ImgPath has protocol prefix
		imgPath := q.config.ImgPath
		if !strings.HasPrefix(imgPath, "http://") && !strings.HasPrefix(imgPath, "https://") {
			// Add protocol based on UseHTTPS setting
			if q.config.UseHTTPS {
				imgPath = "https://" + imgPath
			} else {
				imgPath = "http://" + imgPath
			}
		}
		// Remove trailing slash if present
		imgPath = strings.TrimSuffix(imgPath, "/")
		url = fmt.Sprintf("%s/%s", imgPath, ret.Key)
	} else {
		// Build default Qiniu domain URL
		protocol := "http"
		if q.config.UseHTTPS {
			protocol = "https"
		}
		// Default Qiniu domain format: {protocol}://{zone}.qiniucdn.com/{key}
		// For simplicity, use bucket name as domain (user should configure ImgPath)
		// Fallback: construct URL with bucket
		url = fmt.Sprintf("%s://%s.qiniucdn.com/%s", protocol, q.config.Bucket, ret.Key)
		zap.L().Warn("ImgPath not configured, using default Qiniu domain. Please configure ImgPath for proper CDN access",
			zap.String("bucket", q.config.Bucket),
			zap.String("url", url),
		)
	}

	return ret.Key, url, nil
}

// DeleteFile deletes a file from Qiniu bucket
func (q *QiniuUploader) DeleteFile(ctx context.Context, key string) error {
	bucketManager := storage.NewBucketManager(q.mac, q.cfg)
	err := bucketManager.Delete(q.config.Bucket, key)
	if err != nil {
		return fmt.Errorf("qiniu delete failed: %w", err)
	}
	return nil
}

// qiniuConfig creates storage config from Qiniu config
func qiniuConfig(cfg *config.Qiniu) *storage.Config {
	storageCfg := &storage.Config{
		UseHTTPS:      cfg.UseHTTPS,
		UseCdnDomains: cfg.UseCdnDomains,
	}

	// Set zone based on configuration
	switch cfg.Zone {
	case "ZoneHuadong", "ZoneHuaDong":
		storageCfg.Zone = &storage.ZoneHuadong
	case "ZoneHuabei", "ZoneHuaBei":
		storageCfg.Zone = &storage.ZoneHuabei
	case "ZoneHuanan", "ZoneHuaNan":
		storageCfg.Zone = &storage.ZoneHuanan
	case "ZoneBeimei", "ZoneBeiMei":
		storageCfg.Zone = &storage.ZoneBeimei
	case "ZoneXinjiapo", "ZoneXinJiaPo":
		storageCfg.Zone = &storage.ZoneXinjiapo
	default:
		// Default to Huadong
		storageCfg.Zone = &storage.ZoneHuadong
	}

	return storageCfg
}

// UploadScreenshot uploads a screenshot to Qiniu and returns key and URL
// This is a convenience function that uses the global config
func UploadScreenshot(ctx context.Context, data []byte, deviceID string, taskID string, stepIndex int) (key string, url string, err error) {
	cfg := config.GetConfig()
	if cfg == nil || cfg.Qiniu.Bucket == "" {
		return "", "", errors.New("qiniu config not available")
	}

	uploader, err := NewQiniuUploader(&cfg.Qiniu)
	if err != nil {
		return "", "", fmt.Errorf("create qiniu uploader: %w", err)
	}

	// Generate filename: screenshots/{device_id}/{task_id}_{step_index}_{timestamp}.png
	timestamp := time.Now().Unix()
	var filename string
	if taskID != "" {
		filename = fmt.Sprintf("screenshots/%s/%s_%d_%d.png", deviceID, taskID, stepIndex, timestamp)
	} else {
		filename = fmt.Sprintf("screenshots/%s/%d.png", deviceID, timestamp)
	}

	key, url, err = uploader.UploadBytes(ctx, data, filename)
	if err != nil {
		zap.L().Error("failed to upload screenshot to qiniu", zap.Error(err))
		return "", "", err
	}

	return key, url, nil
}

// UploadScreenshotWithDBConfig uploads a screenshot to Qiniu using database config
// This reads qiniu_configs from database instead of file config
func UploadScreenshotWithDBConfig(ctx context.Context, db interface {
	First(dest interface{}, conds ...interface{}) *interface{ Error() error }
}, data []byte, deviceID string, taskID string, stepIndex int) (key string, url string, err error) {
	return "", "", errors.New("use UploadScreenshotWithQiniuConfig instead")
}

// UploadScreenshotWithQiniuConfig uploads a screenshot to Qiniu using provided config
func UploadScreenshotWithQiniuConfig(ctx context.Context, qiniuCfg *config.Qiniu, data []byte, deviceID string, taskID string, stepIndex int) (key string, url string, err error) {
	if qiniuCfg == nil || qiniuCfg.Bucket == "" {
		return "", "", errors.New("qiniu config not available or bucket is empty")
	}

	uploader, err := NewQiniuUploader(qiniuCfg)
	if err != nil {
		return "", "", fmt.Errorf("create qiniu uploader: %w", err)
	}

	// Generate filename: screenshots/{device_id}/{task_id}_{step_index}_{timestamp}.png
	timestamp := time.Now().Unix()
	var filename string
	if taskID != "" {
		filename = fmt.Sprintf("screenshots/%s/%s_%d_%d.png", deviceID, taskID, stepIndex, timestamp)
	} else {
		filename = fmt.Sprintf("screenshots/%s/%d.png", deviceID, timestamp)
	}

	key, url, err = uploader.UploadBytes(ctx, data, filename)
	if err != nil {
		zap.L().Error("failed to upload screenshot to qiniu", zap.Error(err))
		return "", "", err
	}

	return key, url, nil
}

// UploadPageSource uploads a page source text file to Qiniu and returns key and URL
// This is a convenience function that uses the global config
func UploadPageSource(ctx context.Context, data []byte, deviceID string, taskID string, stepIndex int) (key string, url string, err error) {
	cfg := config.GetConfig()
	if cfg == nil || cfg.Qiniu.Bucket == "" {
		return "", "", errors.New("qiniu config not available")
	}

	uploader, err := NewQiniuUploader(&cfg.Qiniu)
	if err != nil {
		return "", "", fmt.Errorf("create qiniu uploader: %w", err)
	}

	// Generate filename: pagesources/{device_id}/{task_id}_{step_index}_{timestamp}.txt
	timestamp := time.Now().Unix()
	var filename string
	if taskID != "" {
		filename = fmt.Sprintf("pagesources/%s/%s_%d_%d.txt", deviceID, taskID, stepIndex, timestamp)
	} else {
		filename = fmt.Sprintf("pagesources/%s/%d.txt", deviceID, timestamp)
	}

	key, url, err = uploader.UploadBytes(ctx, data, filename)
	if err != nil {
		zap.L().Error("failed to upload page source to qiniu", zap.Error(err))
		return "", "", err
	}

	return key, url, nil
}
