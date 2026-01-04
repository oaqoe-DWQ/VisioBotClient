package device

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lingcetech/lingce/httprunner/pkg/gadb"
	"github.com/lingcetech/lingce/httprunner/uixt"
	"github.com/lingcetech/lingce/httprunner/uixt/option"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/rs/zerolog/log"
)

// DeviceMonitor monitors device connections and updates database
type DeviceMonitor struct {
	mu        sync.RWMutex
	ctx       context.Context
	cancel    context.CancelFunc
	interval  time.Duration
	isRunning bool
	stopChan  chan struct{}
}

var Monitor *DeviceMonitor

func init() {
	Monitor = &DeviceMonitor{
		interval: 5 * time.Second, // Check every 5 seconds
		stopChan: make(chan struct{}),
	}
}

// Start starts the device monitor
func (m *DeviceMonitor) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.isRunning {
		return fmt.Errorf("device monitor is already running")
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.ctx = ctx
	m.cancel = cancel
	m.isRunning = true

	// Run initial scan immediately
	go m.scanDevices()

	// Start periodic scanning
	go m.run()

	log.Info().Msg("Device monitor started")
	return nil
}

// Stop stops the device monitor
func (m *DeviceMonitor) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.isRunning {
		return
	}

	if m.cancel != nil {
		m.cancel()
	}
	close(m.stopChan)
	m.isRunning = false

	log.Info().Msg("Device monitor stopped")
}

// run runs the periodic device scanning loop
func (m *DeviceMonitor) run() {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-m.stopChan:
			return
		case <-ticker.C:
			m.scanDevices()
		}
	}
}

// scanDevices scans for Android devices and updates database
func (m *DeviceMonitor) scanDevices() {
	// Scan Android devices
	m.scanAndroidDevices()

	// TODO: Scan iOS devices (reserved for future implementation)
	// m.scanIOSDevices()
}

// scanAndroidDevices scans for Android devices via ADB
func (m *DeviceMonitor) scanAndroidDevices() {
	adbClient, err := gadb.NewClient()
	if err != nil {
		log.Warn().Err(err).Msg("failed to create adb client for device monitoring")
		return
	}

	deviceList, err := adbClient.DeviceList()
	if err != nil {
		log.Warn().Err(err).Msg("failed to list adb devices for monitoring")
		return
	}

	// Get all device serials currently detected
	currentSerials := make(map[string]bool)
	for _, d := range deviceList {
		serial := d.Serial()
		currentSerials[serial] = true

		// Process this device
		m.processAndroidDevice(d)
	}

	// Mark devices that are no longer detected as offline
	m.markOfflineDevices(currentSerials, "android")
}

// processAndroidDevice processes a single Android device
func (m *DeviceMonitor) processAndroidDevice(gadbDevice *gadb.Device) {
	serial := gadbDevice.Serial()
	if serial == "" {
		return
	}

	// Get or create device record
	var deviceRecord model.DeviceRecord
	result := global.DB.Where("serial = ?", serial).First(&deviceRecord)

	isNew := result.Error != nil
	oldStatus := model.DeviceStatus("")
	if !isNew {
		oldStatus = deviceRecord.Status
	}

	if isNew {
		// Create new device record
		deviceRecord = model.DeviceRecord{
			Serial:   serial,
			Platform: "android",
			Status:   model.DeviceStatusOnline,
		}
	} else {
		// Update existing record only if status changed
		deviceRecord.LastSeenAt = time.Now()
		// Only update status if it's different
		if deviceRecord.Status != model.DeviceStatusOnline {
			deviceRecord.Status = model.DeviceStatusOnline
		}
	}

	// Get basic device info first
	m.enrichBasicDeviceInfo(&deviceRecord, gadbDevice)

	// Track if status changed for auto-connect decision
	statusChanged := false

	// Save to database first (so we have an ID for async screen size update)
	if isNew {
		if err := global.DB.Create(&deviceRecord).Error; err != nil {
			log.Error().Err(err).Str("serial", serial).Msg("failed to create device record")
			return
		}
		log.Info().Str("serial", serial).Msg("new device detected and saved")
		statusChanged = true // New device is considered a status change
	} else {
		// Only save and log if status actually changed
		statusChanged = oldStatus != deviceRecord.Status
		if statusChanged {
			if err := global.DB.Save(&deviceRecord).Error; err != nil {
				log.Error().Err(err).Str("serial", serial).Msg("failed to update device record")
				return
			}
			log.Info().
				Str("serial", serial).
				Str("old_status", string(oldStatus)).
				Str("new_status", string(deviceRecord.Status)).
				Msg("device status changed")
		}
		// If status didn't change, don't update database or log
	}

	// Try to get screen size asynchronously (after device record is saved)
	m.enrichScreenSize(deviceRecord.Serial)

	// Auto-connect device if it's new or status changed to online
	// This pre-connects devices so operations don't need to wait
	if isNew || (statusChanged && oldStatus != model.DeviceStatusOnline) {
		m.autoConnectDevice(serial)
	}
}

// autoConnectDevice automatically connects a device in the background
// This pre-connects devices so operations don't need to wait for connection
func (m *DeviceMonitor) autoConnectDevice(serial string) {
	// Run in goroutine to avoid blocking device monitoring
	go func() {
		// Check if device is already connected
		if _, exists := Manager.Get(serial); exists {
			log.Debug().Str("serial", serial).Msg("device already connected, skipping auto-connect")
			return
		}

		log.Info().Str("serial", serial).Msg("auto-connecting device for faster operations")

		// Try to connect with timeout
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		// Use a channel to handle connection in goroutine with timeout
		done := make(chan error, 1)
		go func() {
			_, err := Manager.Connect(serial, false) // Use non-composite driver by default
			done <- err
		}()

		select {
		case <-ctx.Done():
			log.Warn().Str("serial", serial).Msg("auto-connect timeout, device will connect on first use")
		case err := <-done:
			if err != nil {
				log.Warn().Err(err).Str("serial", serial).Msg("auto-connect failed, device will connect on first use")
			} else {
				log.Info().Str("serial", serial).Msg("device auto-connected successfully")
			}
		}
	}()
}

// enrichBasicDeviceInfo enriches basic device information
func (m *DeviceMonitor) enrichBasicDeviceInfo(deviceRecord *model.DeviceRecord, gadbDevice *gadb.Device) {
	// Get basic device info
	if modelStr, err := gadbDevice.Model(); err == nil && modelStr != "" {
		deviceRecord.Model = modelStr
	}
	if brand, err := gadbDevice.Brand(); err == nil && brand != "" {
		deviceRecord.Brand = brand
	}
	if osVersion, err := gadbDevice.SystemVersion(); err == nil && osVersion != "" {
		deviceRecord.OSVersion = osVersion
	}
}

// enrichScreenSize enriches device screen size asynchronously
func (m *DeviceMonitor) enrichScreenSize(serial string) {
	// Try to get screen size by creating a temporary driver connection
	// This is done in a goroutine with timeout to avoid blocking
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		// Create device connection
		opts := []option.AndroidDeviceOption{
			option.WithSerialNumber(serial),
		}

		androidDevice, err := uixt.NewAndroidDevice(opts...)
		if err != nil {
			log.Debug().Err(err).Str("serial", serial).Msg("failed to create android device for screen info")
			return
		}

		// Check context cancellation
		select {
		case <-ctx.Done():
			log.Debug().Str("serial", serial).Msg("timeout while creating android device for screen info")
			return
		default:
		}

		// Create driver to get screen size
		driver, err := androidDevice.NewDriver()
		if err != nil {
			log.Debug().Err(err).Str("serial", serial).Msg("failed to create driver for screen info")
			return
		}

		// Check context cancellation again
		select {
		case <-ctx.Done():
			log.Debug().Str("serial", serial).Msg("timeout before getting window size")
			return
		default:
		}

		// Get window size (screen size)
		size, err := driver.WindowSize()
		if err != nil {
			log.Debug().Err(err).Str("serial", serial).Msg("failed to get window size")
			return
		}

		// Check current screen size in database
		var currentRecord model.DeviceRecord
		if err := global.DB.Where("serial = ?", serial).First(&currentRecord).Error; err != nil {
			// Device record not found, skip
			return
		}

		// Only update if screen size actually changed
		if currentRecord.ScreenWidth != size.Width || currentRecord.ScreenHeight != size.Height {
			// Save updated screen size to database using serial number
			if err := global.DB.Model(&model.DeviceRecord{}).
				Where("serial = ?", serial).
				Updates(map[string]interface{}{
					"screen_width":  size.Width,
					"screen_height": size.Height,
				}).Error; err != nil {
				log.Debug().Err(err).Str("serial", serial).Msg("failed to update screen size")
			} else {
				log.Debug().
					Str("serial", serial).
					Int("width", size.Width).
					Int("height", size.Height).
					Msg("device screen size updated")
			}
		}
		// If screen size didn't change, don't update or log
	}()
}

// markOfflineDevices marks devices that are no longer detected as offline
func (m *DeviceMonitor) markOfflineDevices(currentSerials map[string]bool, platform string) {
	var offlineDevices []model.DeviceRecord
	result := global.DB.Where("platform = ? AND status = ?", platform, model.DeviceStatusOnline).
		Find(&offlineDevices)

	if result.Error != nil {
		log.Warn().Err(result.Error).Msg("failed to query online devices for offline marking")
		return
	}

	for _, device := range offlineDevices {
		if !currentSerials[device.Serial] {
			// Device is no longer detected, mark as offline
			// Only update if status is actually changing
			if device.Status != model.DeviceStatusOffline {
				device.Status = model.DeviceStatusOffline
				if err := global.DB.Save(&device).Error; err != nil {
					log.Error().Err(err).Str("serial", device.Serial).Msg("failed to mark device as offline")
				} else {
					log.Info().Str("serial", device.Serial).Msg("device marked as offline")
				}
			}
		}
	}
}

// scanIOSDevices scans for iOS devices (reserved for future implementation)
func (m *DeviceMonitor) scanIOSDevices() {
	// TODO: Implement iOS device scanning
	// This is a placeholder for future iOS support
	log.Debug().Msg("iOS device scanning not yet implemented")
}
