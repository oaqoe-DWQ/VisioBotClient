package platformmanager

import (
	"fmt"
	"sync"

	"github.com/lingcetech/visiobotclient/executor/uiagent/api"
	"github.com/lingcetech/visiobotclient/executor/uiagent/platform/android"
)

var (
	mu        sync.Mutex
	platforms = make(map[string]api.PlatformRunner) // key: "<name>:<deviceID>"
)

// GetPlatform returns a cached platform.Platform for the given name and deviceID,
// creating it if necessary. The low-level runner is provided to platform constructors.
func GetPlatform(name string, deviceID string, r api.LowLevelRunner) (api.PlatformRunner, error) {
	if name == "" || deviceID == "" {
		return nil, fmt.Errorf("invalid platform or device id")
	}
	key := name + ":" + deviceID

	mu.Lock()
	defer mu.Unlock()
	if p, ok := platforms[key]; ok {
		return p, nil
	}

	var p api.PlatformRunner
	switch name {
	case "android":
		p = android.New(deviceID, r)
	default:
		return nil, fmt.Errorf("unsupported platform: %s", name)
	}

	platforms[key] = p
	return p, nil
}
