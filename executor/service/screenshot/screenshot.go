package screenshot

import (
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"time"

	"github.com/lingcetech/lingce/httprunner/uixt"
	"github.com/lingcetech/visiobotclient/executor/config"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/utils"
	"go.uber.org/zap"
)

// Service handles screenshot capture, upload, and storage
type Service struct{}

// NewService creates a new screenshot service
func NewService() *Service {
	return &Service{}
}

// CaptureAndSave captures a screenshot and page source from device, uploads to Qiniu, and saves to database
func (s *Service) CaptureAndSave(ctx context.Context, driver uixt.IDriver, deviceID string, taskID string, stepIndex int) (*model.Screenshot, error) {
	// Capture screenshot
	raw, err := driver.ScreenShot()
	if err != nil {
		return nil, fmt.Errorf("capture screenshot: %w", err)
	}

	// Get page source
	pageSource, err := driver.Source()
	if err != nil {
		// Log warning but continue - page source is optional
		zap.L().Warn("failed to get page source", zap.Error(err))
		pageSource = ""
	}

	// Get image dimensions
	var width, height int
	img, _, err := image.Decode(raw)
	if err != nil {
		// If decode fails, try to get dimensions from driver
		windowSize, sizeErr := driver.WindowSize()
		if sizeErr != nil {
			zap.L().Warn("failed to get image dimensions", zap.Error(err), zap.Error(sizeErr))
		} else {
			width = windowSize.Width
			height = windowSize.Height
		}
	} else {
		bounds := img.Bounds()
		width = bounds.Dx()
		height = bounds.Dy()
	}

	// Fallback: if still no dimensions, try driver again
	if width == 0 || height == 0 {
		windowSize, err := driver.WindowSize()
		if err == nil {
			width = windowSize.Width
			height = windowSize.Height
		}
	}

	// Encode to base64 for storage
	base64Data := base64.StdEncoding.EncodeToString(raw.Bytes())

	// Upload screenshot to Qiniu
	var qiniuKey, qiniuURL string
	var pageSourceKey, pageSourceURL string
	cfg := config.GetConfig()
	if cfg != nil && cfg.Qiniu.Bucket != "" {
		// Upload screenshot
		key, url, uploadErr := utils.UploadScreenshot(ctx, raw.Bytes(), deviceID, taskID, stepIndex)
		if uploadErr != nil {
			zap.L().Warn("failed to upload screenshot to qiniu", zap.Error(uploadErr))
			// Continue without upload - we still have base64 data
		} else {
			qiniuKey = key
			qiniuURL = url
		}

		// Upload page source if available
		if pageSource != "" {
			psKey, psURL, psUploadErr := utils.UploadPageSource(ctx, []byte(pageSource), deviceID, taskID, stepIndex)
			if psUploadErr != nil {
				zap.L().Warn("failed to upload page source to qiniu", zap.Error(psUploadErr))
			} else {
				pageSourceKey = psKey
				pageSourceURL = psURL
			}
		}
	}

	// Calculate expiration time if configured
	var expiresAt *time.Time
	if cfg != nil && cfg.Qiniu.ExpireDays > 0 {
		exp := time.Now().Add(time.Duration(cfg.Qiniu.ExpireDays) * 24 * time.Hour)
		expiresAt = &exp
	}

	// Save to database
	screenshot := &model.Screenshot{
		DeviceID:       deviceID,
		TaskID:         taskID,
		StepIndex:      stepIndex,
		QiniuKey:       qiniuKey,
		QiniuURL:       qiniuURL,
		PageSourceKey:  pageSourceKey,
		PageSourceURL:  pageSourceURL,
		Base64Data:     base64Data,
		PageSourceData: pageSource,
		Width:          width,
		Height:         height,
		FileSize:       int64(raw.Len()),
		PageSourceSize: int64(len(pageSource)),
		ExpiresAt:      expiresAt,
		IsSensitive:    false, // TODO: detect sensitive screens
	}

	if global.DB != nil {
		if err := global.DB.Create(screenshot).Error; err != nil {
			zap.L().Error("failed to save screenshot to database", zap.Error(err))
			return screenshot, fmt.Errorf("save screenshot: %w", err)
		}
	}

	return screenshot, nil
}

// CaptureBase64Only captures screenshot and returns only base64 (no upload/db save)
// Also attempts to get page source but doesn't fail if unavailable
func (s *Service) CaptureBase64Only(ctx context.Context, driver uixt.IDriver) (string, int, int, error) {
	raw, err := driver.ScreenShot()
	if err != nil {
		return "", 0, 0, fmt.Errorf("capture screenshot: %w", err)
	}

	// Get dimensions
	windowSize, err := driver.WindowSize()
	if err != nil {
		return "", 0, 0, fmt.Errorf("get window size: %w", err)
	}

	base64Data := base64.StdEncoding.EncodeToString(raw.Bytes())
	return base64Data, windowSize.Width, windowSize.Height, nil
}

// CaptureWithPageSource captures screenshot and page source, returns both
func (s *Service) CaptureWithPageSource(ctx context.Context, driver uixt.IDriver) (screenshotBase64 string, pageSource string, width int, height int, err error) {
	zap.L().Info("CaptureWithPageSource: starting screenshot capture")
	// Capture screenshot
	raw, err := driver.ScreenShot()
	if err != nil {
		zap.L().Error("CaptureWithPageSource: ScreenShot failed", zap.Error(err))
		return "", "", 0, 0, fmt.Errorf("capture screenshot: %w", err)
	}
	zap.L().Info("CaptureWithPageSource: screenshot captured", zap.Int("raw_size", raw.Len()))

	// Get dimensions
	zap.L().Info("CaptureWithPageSource: getting window size")
	windowSize, err := driver.WindowSize()
	if err != nil {
		zap.L().Error("CaptureWithPageSource: WindowSize failed", zap.Error(err))
		return "", "", 0, 0, fmt.Errorf("get window size: %w", err)
	}
	zap.L().Info("CaptureWithPageSource: window size obtained", zap.Int("width", windowSize.Width), zap.Int("height", windowSize.Height))

	// Get page source (optional, don't fail if unavailable)
	zap.L().Info("CaptureWithPageSource: getting page source")
	pageSource, err = driver.Source()
	if err != nil {
		zap.L().Warn("failed to get page source", zap.Error(err))
		pageSource = "" // Continue without page source
	} else {
		zap.L().Info("CaptureWithPageSource: page source obtained", zap.Int("source_len", len(pageSource)))
	}

	base64Data := base64.StdEncoding.EncodeToString(raw.Bytes())
	zap.L().Info("CaptureWithPageSource: completed")
	return base64Data, pageSource, windowSize.Width, windowSize.Height, nil
}

// GetCurrentApp gets the current app name from device.
// NOTE: ForegroundInfo has been disabled in uixt drivers, so we no longer
// call it here. This function currently returns an empty string to avoid
// breaking callers while removing the ForegroundInfo dependency.
//
// The original implementation is kept below as a comment for reference:
//
//	func (s *Service) GetCurrentApp(ctx context.Context, driver uixt.IDriver) (string, error) {
//		// Try to get app info from driver's ForegroundInfo
//		appInfo, err := driver.ForegroundInfo()
//		if err != nil {
//			return "", err
//		}
//
//		// Prefer app name, fallback to package name
//		if appInfo.Name != "" {
//			return appInfo.Name, nil
//		}
//		if appInfo.PackageName != "" {
//			return appInfo.PackageName, nil
//		}
//
//		return "", nil
//	}
func (s *Service) GetCurrentApp(ctx context.Context, driver uixt.IDriver) (string, error) {
	return "", nil
}
