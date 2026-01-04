package device

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/rs/zerolog/log"
)

type DeviceService struct{}

// ListDevices returns all devices (including offline ones from database)
func (s *DeviceService) ListDevices(c *gin.Context) {
	// Get all device records from database (all devices that have been connected)
	var deviceRecords []model.DeviceRecord
	if err := global.DB.Find(&deviceRecords).Error; err != nil {
		log.Warn().Err(err).Msg("failed to query device records from database")
		deviceRecords = []model.DeviceRecord{}
	}

	// Get currently available devices from ADB
	available, err := Manager.ListAvailable()
	if err != nil {
		log.Warn().Err(err).Msg("failed to list available devices")
		available = []*model.Device{}
	}

	// Get connected devices (with driver)
	connected := Manager.List()
	connectedMap := make(map[string]*model.Device)
	for _, d := range connected {
		connectedMap[d.Serial] = d
	}

	// Create a map of available device serials
	availableSerials := make(map[string]bool)
	for _, d := range available {
		availableSerials[d.Serial] = true
	}

	// Build device map from database records
	deviceMap := make(map[string]*model.Device)
	for _, record := range deviceRecords {
		device := record.ToDevice()

		// Update status based on current availability
		if availableSerials[record.Serial] {
			device.Status = model.DeviceStatusOnline
		} else {
			device.Status = record.Status // Use stored status (offline/unauthorized)
		}

		// If device is currently connected with driver, use driver info
		if managed, ok := connectedMap[record.Serial]; ok {
			// Merge: use driver info but keep database name
			device.DriverType = managed.DriverType
			device.UIA2Ready = managed.UIA2Ready
			if managed.ScreenSize.Width > 0 && managed.ScreenSize.Height > 0 {
				device.ScreenSize = managed.ScreenSize
			}
		}

		deviceMap[record.Serial] = device
	}

	// Add any new devices that are available but not in database
	for _, d := range available {
		if _, exists := deviceMap[d.Serial]; !exists {
			deviceMap[d.Serial] = d
		}
	}

	// Convert map to slice
	devices := make([]*model.Device, 0, len(deviceMap))
	for _, device := range deviceMap {
		devices = append(devices, device)
	}

	c.JSON(http.StatusOK, model.DeviceListResponse{
		Devices: devices,
		Total:   len(devices),
	})
}

// GetDevice returns information about a specific device
func (s *DeviceService) GetDevice(c *gin.Context) {
	serial := c.Param("serial")
	if serial == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "serial is required"})
		return
	}

	// Check if device is managed
	managed, ok := Manager.Get(serial)
	if ok {
		c.JSON(http.StatusOK, model.DeviceResponse{Device: managed.Info})
		return
	}

	name := serial
	if storedName, ok := Manager.GetName(serial); ok && storedName != "" {
		name = storedName
	}

	// Return basic info for unconnected device
	c.JSON(http.StatusOK, model.DeviceResponse{
		Device: &model.Device{
			Name:     name,
			Serial:   serial,
			Platform: "android",
			Status:   model.DeviceStatusOnline,
		},
	})
}

// ConnectDevice connects to a device and initializes driver
func (s *DeviceService) ConnectDevice(c *gin.Context) {
	serial := c.Param("serial")
	if serial == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "serial is required"})
		return
	}

	// Parse request for driver options
	var req struct {
		Composite bool `json:"composite"`
		UIA2      bool `json:"uia2"`
	}
	c.ShouldBindJSON(&req)

	// Use DeviceManager to connect
	managed, err := Manager.Connect(serial, req.Composite || req.UIA2)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, model.DeviceResponse{
		Device:  managed.Info,
		Message: "connected successfully",
	})
}

// EnableTCPIP enables adb over TCP/IP on a specific device
func (s *DeviceService) EnableTCPIP(c *gin.Context) {
	serial := c.Param("serial")
	if serial == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "serial is required"})
		return
	}

	var req struct {
		Port int `json:"port"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := Manager.EnableTCPIP(serial, req.Port); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "TCP/IP enabled",
		"serial":  serial,
		"port":    req.Port,
	})
}

// ConnectRemote connects to a remote device via TCP/IP (WiFi)
func (s *DeviceService) ConnectRemote(c *gin.Context) {
	var req struct {
		Address string `json:"address" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := Manager.ConnectRemote(req.Address); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "remote device connected",
		"address": req.Address,
	})
}

// UpdateDeviceName sets a custom display name for a device.
func (s *DeviceService) UpdateDeviceName(c *gin.Context) {
	serial := c.Param("serial")
	if serial == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "serial is required"})
		return
	}

	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	deviceInfo, err := Manager.SetName(serial, req.Name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, model.DeviceResponse{
		Device:  deviceInfo,
		Message: "device name updated",
	})
}

// Screenshot returns a single screenshot as PNG image
func (s *DeviceService) Screenshot(c *gin.Context) {
	serial := c.Param("serial")
	if serial == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "serial is required"})
		return
	}

	// Try to capture screenshot with retry mechanism
	maxRetries := 2
	var raw *bytes.Buffer
	isSensitive := false // Flag to indicate if this is a sensitive screen

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			log.Info().Str("serial", serial).Int("attempt", attempt+1).Msg("retrying screenshot capture")
			// Small delay before retry
			time.Sleep(100 * time.Millisecond)
		}

		// Check if device is connected, if not, auto-connect
		_, exists := Manager.Get(serial)
		if !exists {
			log.Debug().Str("serial", serial).Msg("device not connected, auto-connecting for screenshot")
			_, connectErr := Manager.Connect(serial, false) // Use non-composite driver by default
			if connectErr != nil {
				log.Warn().Err(connectErr).Str("serial", serial).Msg("failed to auto-connect device for screenshot")
				// If all retries exhausted, treat as sensitive screen and return placeholder
				// This prevents 500 errors when device connection fails
				if attempt == maxRetries {
					log.Info().Str("serial", serial).Err(connectErr).Msg("device connection failed after all retries, treating as sensitive screen")
					raw = createSensitiveScreenPlaceholder()
					isSensitive = true
					break
				}
				continue // Retry
			}
		}

		// Get device driver
		driver, err := Manager.GetDriver(serial)
		if err != nil {
			log.Warn().Err(err).Str("serial", serial).Msg("failed to get device driver for screenshot")
			// If all retries exhausted, treat as sensitive screen and return placeholder
			if attempt == maxRetries {
				log.Info().Str("serial", serial).Err(err).Msg("failed to get driver after all retries, treating as sensitive screen")
				raw = createSensitiveScreenPlaceholder()
				isSensitive = true
				break
			}
			// Try to reconnect on next attempt
			Manager.Disconnect(serial)
			continue // Retry
		}

		if driver == nil {
			log.Warn().Str("serial", serial).Msg("device driver is nil")
			// If all retries exhausted, treat as sensitive screen and return placeholder
			if attempt == maxRetries {
				log.Info().Str("serial", serial).Msg("driver is nil after all retries, treating as sensitive screen")
				raw = createSensitiveScreenPlaceholder()
				isSensitive = true
				break
			}
			// Try to reconnect on next attempt
			Manager.Disconnect(serial)
			continue // Retry
		}

		// Check if driver is still valid by trying to get window size
		// This helps detect if the driver connection is stale
		_, sizeErr := driver.WindowSize()
		if sizeErr != nil {
			log.Warn().Err(sizeErr).Str("serial", serial).Msg("driver appears to be invalid, will reconnect")
			// If all retries exhausted, treat as sensitive screen and return placeholder
			// This prevents 500 errors when driver is invalid (might be due to sensitive screen)
			if attempt == maxRetries {
				log.Info().Str("serial", serial).Err(sizeErr).Msg("driver invalid after all retries, treating as sensitive screen")
				raw = createSensitiveScreenPlaceholder()
				isSensitive = true
				break
			}
			// Disconnect and retry
			Manager.Disconnect(serial)
			continue // Retry
		}

		// Capture screenshot
		raw, err = driver.ScreenShot()
		if err != nil {
			log.Warn().Err(err).Str("serial", serial).Int("attempt", attempt+1).Msg("failed to capture screenshot")

			// Check if error is due to sensitive screen (FLAG_SECURE)
			errMsg := strings.ToLower(err.Error())
			if strings.Contains(errMsg, "secure") ||
				strings.Contains(errMsg, "forbidden") ||
				strings.Contains(errMsg, "status: -1") ||
				strings.Contains(errMsg, "permission denied") {
				log.Info().Str("serial", serial).Msg("screenshot blocked by sensitive screen (FLAG_SECURE)")
				// Return a placeholder image for sensitive screens
				raw = createSensitiveScreenPlaceholder()
				isSensitive = true
				break
			}

			// If all retries exhausted, treat as sensitive screen and return placeholder
			// This prevents 500 errors for various screenshot failures (which might be sensitive screens)
			if attempt == maxRetries {
				log.Info().Str("serial", serial).Err(err).Msg("screenshot failed after all retries, treating as sensitive screen")
				raw = createSensitiveScreenPlaceholder()
				isSensitive = true
				break
			}
			// If screenshot fails, the driver might be stale, try reconnecting
			Manager.Disconnect(serial)
			continue // Retry
		}

		if raw == nil || raw.Len() == 0 {
			log.Warn().Str("serial", serial).Int("attempt", attempt+1).Msg("screenshot is empty")
			// If all retries exhausted, treat as sensitive screen and return placeholder
			if attempt == maxRetries {
				log.Info().Str("serial", serial).Msg("screenshot is empty after all retries, treating as sensitive screen")
				raw = createSensitiveScreenPlaceholder()
				isSensitive = true
				break
			}
			// Empty screenshot might indicate driver issue, try reconnecting
			Manager.Disconnect(serial)
			continue // Retry
		}

		// Log screenshot size for debugging
		log.Debug().Str("serial", serial).Int("size", raw.Len()).Msg("screenshot captured")

		// Check screenshot size - if too small, it's likely not a valid screenshot
		if raw.Len() < 1024 { // Less than 1KB is suspicious
			log.Warn().Str("serial", serial).Int("size", raw.Len()).Msg("screenshot size is too small, might be invalid")
			// If all retries exhausted, treat as sensitive screen and return placeholder
			if attempt == maxRetries {
				log.Info().Str("serial", serial).Int("size", raw.Len()).Msg("screenshot too small after all retries, treating as sensitive screen")
				raw = createSensitiveScreenPlaceholder()
				isSensitive = true
				break
			}
			// Small screenshot might indicate driver issue, try reconnecting
			Manager.Disconnect(serial)
			continue // Retry
		}

		// Check if screenshot is a black screen (might indicate sensitive screen)
		// Create a copy of the buffer for detection, as image.Decode consumes the buffer
		// We need to preserve the original buffer for response
		rawBytes := raw.Bytes()
		rawCopy := bytes.NewBuffer(rawBytes)
		if isBlackScreen(rawCopy) {
			log.Info().Str("serial", serial).Int("size", raw.Len()).Msg("screenshot appears to be black screen, possibly sensitive screen")
			// Mark as sensitive screen - frontend will handle it appropriately
			isSensitive = true
		}

		// Success - break out of retry loop
		// Ensure we use the original bytes, not the consumed buffer
		raw = bytes.NewBuffer(rawBytes)
		break
	}

	// Set headers for PNG image
	c.Header("Content-Type", "image/png")
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	c.Header("Access-Control-Allow-Origin", "*") // Allow image loading from any origin

	// Add sensitive screen indicator header for frontend
	if isSensitive {
		c.Header("X-Screenshot-Sensitive", "true")
		log.Info().Str("serial", serial).Msg("returning sensitive screen placeholder with 200 status")
	}

	// Write image data - ensure we use the buffer bytes directly
	if raw == nil || raw.Len() == 0 {
		log.Warn().Str("serial", serial).Msg("raw buffer is nil or empty before sending response, creating placeholder")
		// Always return placeholder instead of 500 error
		// This handles edge cases where buffer might be empty
		c.Header("X-Screenshot-Sensitive", "true")
		isSensitive = true
		raw = createSensitiveScreenPlaceholder()
	}

	log.Debug().Str("serial", serial).Int("size", raw.Len()).Bool("sensitive", isSensitive).Msg("sending screenshot response")
	c.Data(http.StatusOK, "image/png", raw.Bytes())
}

// createSensitiveScreenPlaceholder creates a placeholder image for sensitive screens
// Returns a 1080x1920 black PNG image (common phone screen size)
func createSensitiveScreenPlaceholder() *bytes.Buffer {
	width, height := 1080, 1920
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// Fill with black color - use a more efficient approach
	black := color.RGBA{0, 0, 0, 255}
	// Fill the image data directly for better performance
	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i] = 0     // R
		pix[i+1] = 0   // G
		pix[i+2] = 0   // B
		pix[i+3] = 255 // A
	}

	// Encode as PNG
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		log.Error().Err(err).Msg("failed to encode placeholder image")
		// Return a minimal valid PNG if encoding fails (1x1 black pixel)
		// This ensures we always return something
		minImg := image.NewRGBA(image.Rect(0, 0, 1, 1))
		minImg.Set(0, 0, black)
		if err := png.Encode(buf, minImg); err != nil {
			log.Error().Err(err).Msg("failed to encode minimal placeholder image")
			return bytes.NewBuffer([]byte{})
		}
	}

	log.Debug().Int("size", buf.Len()).Msg("created sensitive screen placeholder")
	return buf
}

// isBlackScreen checks if the screenshot is mostly black (indicating sensitive screen)
// Uses sampling for performance - checks every 10th pixel
// Returns true if more than 95% of sampled pixels are black or near-black
func isBlackScreen(raw *bytes.Buffer) bool {
	if raw == nil || raw.Len() == 0 {
		return false
	}

	// Decode image
	img, _, err := image.Decode(raw)
	if err != nil {
		// If decode fails, can't determine if it's black
		return false
	}

	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	if width == 0 || height == 0 {
		return false
	}

	// Sample pixels (every 10th pixel for performance)
	sampleStep := 10
	blackPixels := 0
	sampledPixels := 0
	threshold := 30 // Consider pixels with RGB < 30 as black

	for y := bounds.Min.Y; y < bounds.Max.Y; y += sampleStep {
		for x := bounds.Min.X; x < bounds.Max.X; x += sampleStep {
			sampledPixels++
			r, g, b, _ := img.At(x, y).RGBA()
			// Convert from 16-bit to 8-bit
			r8 := uint8(r >> 8)
			g8 := uint8(g >> 8)
			b8 := uint8(b >> 8)

			if r8 < uint8(threshold) && g8 < uint8(threshold) && b8 < uint8(threshold) {
				blackPixels++
			}
		}
	}

	if sampledPixels == 0 {
		return false
	}

	// If more than 95% of sampled pixels are black, consider it a black screen
	blackRatio := float64(blackPixels) / float64(sampledPixels)
	return blackRatio > 0.95
}

// ScreenshotStream streams device screenshots as MJPEG
func (s *DeviceService) ScreenshotStream(c *gin.Context) {
	serial := c.Param("serial")
	if serial == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "serial is required"})
		return
	}

	// Check if device is connected, if not, auto-connect
	_, exists := Manager.Get(serial)
	if !exists {
		log.Info().Str("serial", serial).Msg("device not connected, auto-connecting for screenshot stream")
		_, err := Manager.Connect(serial, false) // Use non-composite driver by default
		if err != nil {
			log.Warn().Err(err).Str("serial", serial).Msg("failed to auto-connect device for screenshot stream")
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to connect device: %v", err)})
			return
		}
	}

	// Get device driver
	driver, err := Manager.GetDriver(serial)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	// Set headers for MJPEG stream
	c.Header("Content-Type", "multipart/x-mixed-replace; boundary=frame")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // Disable buffering for nginx

	// Stream screenshots
	ticker := time.NewTicker(100 * time.Millisecond) // ~10 FPS
	defer ticker.Stop()

	boundary := "frame"
	for {
		select {
		case <-c.Request.Context().Done():
			log.Debug().Str("serial", serial).Msg("screenshot stream closed by client")
			return
		case <-ticker.C:
			// Capture screenshot
			raw, err := driver.ScreenShot()
			if err != nil {
				log.Warn().Err(err).Str("serial", serial).Msg("failed to capture screenshot")
				continue
			}

			// Write multipart frame header
			frameHeader := "--" + boundary + "\r\n"
			frameHeader += "Content-Type: image/png\r\n"
			frameHeader += "Content-Length: " + strconv.Itoa(raw.Len()) + "\r\n\r\n"

			if _, err := c.Writer.WriteString(frameHeader); err != nil {
				log.Debug().Err(err).Str("serial", serial).Msg("failed to write frame header")
				return
			}

			// Write image data
			if _, err := c.Writer.Write(raw.Bytes()); err != nil {
				log.Debug().Err(err).Str("serial", serial).Msg("failed to write frame data")
				return
			}

			// Write frame footer
			if _, err := c.Writer.WriteString("\r\n"); err != nil {
				log.Debug().Err(err).Str("serial", serial).Msg("failed to write frame footer")
				return
			}

			c.Writer.Flush()
		}
	}
}
