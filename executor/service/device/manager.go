package device

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/lingcetech/lingce/httprunner/pkg/gadb"
	"github.com/lingcetech/lingce/httprunner/uixt"
	"github.com/lingcetech/lingce/httprunner/uixt/option"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/rs/zerolog/log"
)

// DeviceManager manages device connections and driver instances
type DeviceManager struct {
	mu      sync.RWMutex
	devices map[string]*ManagedDevice
	names   map[string]string
}

// ManagedDevice holds device info and driver instance
type ManagedDevice struct {
	Info   *model.Device
	Device *uixt.AndroidDevice
	Driver uixt.IDriver
}

var Manager = &DeviceManager{
	devices: make(map[string]*ManagedDevice),
	names:   make(map[string]string),
}

// Connect connects to a device and creates driver
func (m *DeviceManager) Connect(serial string, composite bool) (*ManagedDevice, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Check if already connected
	if managed, ok := m.devices[serial]; ok {
		log.Info().Str("serial", serial).Msg("device already connected, reusing")
		return managed, nil
	}

	opts := []option.AndroidDeviceOption{
		option.WithSerialNumber(serial),
	}
	if composite {
		opts = append(opts, option.WithComposite(true))
	}

	// Create device
	dev, err := uixt.NewAndroidDevice(opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create device: %w", err)
	}

	// Create driver
	driver, err := dev.NewDriver()
	if err != nil {
		return nil, fmt.Errorf("failed to create driver: %w", err)
	}

	// Get screen size
	size, err := driver.WindowSize()
	info := &model.Device{
		Serial:   serial,
		Platform: "android",
		Status:   model.DeviceStatusOnline,
	}

	if err != nil {
		log.Warn().Err(err).Msg("failed to get window size")
	} else {
		info.ScreenSize = model.ScreenSize{
			Width:  size.Width,
			Height: size.Height,
		}
	}

	// Detect driver type
	if cd, ok := driver.(*uixt.CompositeDriver); ok {
		info.DriverType = "composite"
		info.UIA2Ready = cd.IsUIA2Available()
	} else if _, ok := driver.(*uixt.UIA2Driver); ok {
		info.DriverType = "uia2"
		info.UIA2Ready = true
	} else {
		info.DriverType = "adb"
		info.UIA2Ready = false
	}

	// Enrich device info (best effort)
	if modelStr, err := dev.Device.Model(); err == nil {
		info.Model = modelStr
	}
	if brand, err := dev.Device.Brand(); err == nil {
		info.Brand = brand
	}
	if osVersion, err := dev.Device.SystemVersion(); err == nil {
		info.OSVersion = osVersion
	}

	// Apply stored custom name if any, otherwise default to model/serial
	if name, ok := m.names[serial]; ok && name != "" {
		info.Name = name
	} else if info.Model != "" {
		info.Name = info.Model
	} else {
		info.Name = serial
	}

	managed := &ManagedDevice{
		Info:   info,
		Device: dev,
		Driver: driver,
	}

	m.devices[serial] = managed
	log.Debug().Str("serial", serial).Str("driver", info.DriverType).Msg("device connected")

	return managed, nil
}

// Get returns a connected device
func (m *DeviceManager) Get(serial string) (*ManagedDevice, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	managed, ok := m.devices[serial]
	return managed, ok
}

// GetDriver returns the driver for a device
func (m *DeviceManager) GetDriver(serial string) (uixt.IDriver, error) {
	managed, ok := m.Get(serial)
	if !ok {
		return nil, fmt.Errorf("device %s not connected", serial)
	}
	return managed.Driver, nil
}

// Disconnect disconnects a device
func (m *DeviceManager) Disconnect(serial string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	managed, ok := m.devices[serial]
	if !ok {
		return nil
	}

	// Close driver if possible
	if managed.Driver != nil {
		// Driver cleanup if needed
	}

	delete(m.devices, serial)
	log.Info().Str("serial", serial).Msg("device disconnected")
	return nil
}

// List returns all connected devices
func (m *DeviceManager) List() []*model.Device {
	m.mu.RLock()
	defer m.mu.RUnlock()

	devices := make([]*model.Device, 0, len(m.devices))
	for _, managed := range m.devices {
		devices = append(devices, managed.Info)
	}
	return devices
}

// ListAvailable lists all available devices (connected via ADB)
func (m *DeviceManager) ListAvailable() ([]*model.Device, error) {
	// Get list from ADB
	devices := make([]*model.Device, 0)

	adbClient, err := gadb.NewClient()
	if err != nil {
		log.Warn().Err(err).Msg("failed to create adb client")
		return devices, nil
	}

	list, err := adbClient.DeviceList()
	if err != nil {
		log.Warn().Err(err).Msg("failed to list adb devices")
		return devices, nil
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, d := range list {
		serial := d.Serial()
		if managed, ok := m.devices[serial]; ok {
			devices = append(devices, managed.Info)
		} else {
			deviceInfo := &model.Device{
				Serial:   serial,
				Platform: "android",
				Status:   model.DeviceStatusOnline,
			}

			// Best-effort fetch device info
			if modelStr, err := d.Model(); err == nil {
				deviceInfo.Model = modelStr
			}
			if brand, err := d.Brand(); err == nil {
				deviceInfo.Brand = brand
			}
			if osVersion, err := d.SystemVersion(); err == nil {
				deviceInfo.OSVersion = osVersion
			}

			// Apply custom/stored name
			if name, ok := m.names[serial]; ok && name != "" {
				deviceInfo.Name = name
			} else if deviceInfo.Model != "" {
				deviceInfo.Name = deviceInfo.Model
			} else {
				deviceInfo.Name = serial
			}

			devices = append(devices, deviceInfo)
		}
	}

	return devices, nil
}

// SetName sets a custom display name for a device and updates connected info.
func (m *DeviceManager) SetName(serial, name string) (*model.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if serial == "" {
		return nil, fmt.Errorf("serial is required")
	}

	m.names[serial] = name

	if managed, ok := m.devices[serial]; ok && managed.Info != nil {
		managed.Info.Name = name
		return managed.Info, nil
	}

	// If device not connected, return a minimal device info
	deviceInfo := &model.Device{
		Serial:   serial,
		Platform: "android",
		Status:   model.DeviceStatusOnline,
		Name:     name,
	}
	return deviceInfo, nil
}

// GetName returns stored custom name if exists.
func (m *DeviceManager) GetName(serial string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	name, ok := m.names[serial]
	return name, ok
}

// EnableTCPIP enables ADB over TCP/IP on the given device serial.
// It roughly matches `adb -s <serial> tcpip <port>`.
func (m *DeviceManager) EnableTCPIP(serial string, port int) error {
	if port == 0 {
		port = gadb.AdbDaemonPort
	}

	adbClient, err := gadb.NewClient()
	if err != nil {
		return fmt.Errorf("failed to create adb client: %w", err)
	}

	devices, err := adbClient.DeviceList()
	if err != nil {
		return fmt.Errorf("failed to list adb devices: %w", err)
	}

	for _, d := range devices {
		if d.Serial() == serial {
			if err := d.EnableAdbOverTCP(port); err != nil {
				return fmt.Errorf("enable tcpip on %s failed: %w", serial, err)
			}
			log.Info().Str("serial", serial).Int("port", port).Msg("enabled ADB over TCPIP")
			return nil
		}
	}

	return fmt.Errorf("device %s not found for tcpip", serial)
}

// ConnectRemote connects to a remote device via TCP/IP (wifi).
// address can be "ip" or "ip:port".
func (m *DeviceManager) ConnectRemote(address string) error {
	if address == "" {
		return fmt.Errorf("address is required")
	}

	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		// address may be just host, default port
		host = strings.TrimSpace(address)
		portStr = ""
	}

	port := gadb.AdbDaemonPort
	if portStr != "" {
		if p, perr := strconv.Atoi(portStr); perr == nil {
			port = p
		}
	}

	adbClient, err := gadb.NewClient()
	if err != nil {
		return fmt.Errorf("failed to create adb client: %w", err)
	}

	if err := adbClient.Connect(host, port); err != nil {
		return fmt.Errorf("adb connect %s:%d failed: %w", host, port, err)
	}

	log.Info().Str("host", host).Int("port", port).Msg("adb remote device connected")
	return nil
}
