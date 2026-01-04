package api

import (
	"context"

	"github.com/lingcetech/visiobotclient/executor/uiagent"
)

// LowLevelRunner is a minimal interface for runners that can execute ActionStep.
// Platform implementations depend on this abstraction instead of importing runner package.
type LowLevelRunner interface {
	RunStep(ctx context.Context, step uiagent.ActionStep) (uiagent.StepExecResult, error)
}

// PlatformRunner defines the behavior a platform implementation must provide.
type PlatformRunner interface {
	CaptureState(ctx context.Context) (uiagent.ScreenInfo, error)
	ExecuteLowLevelAction(ctx context.Context, step uiagent.ActionStep) (uiagent.StepExecResult, error)
	DeviceID() string
	GetInstalledApps(ctx context.Context) (map[string]string, error)
	SetDriver(driver interface{})
}

// PlatformFactory creates a PlatformRunner bound to a device and a LowLevelRunner.
type PlatformFactory func(deviceID string, r LowLevelRunner) PlatformRunner

var platformFactories = make(map[string]PlatformFactory)

// RegisterPlatform registers a platform implementation factory by name.
func RegisterPlatform(name string, f PlatformFactory) {
	if name == "" || f == nil {
		return
	}
	platformFactories[name] = f
}

// GetPlatform constructs a platform implementation by name. Returns nil if not found.
func GetPlatform(name string, deviceID string, r LowLevelRunner) PlatformRunner {
	if f, ok := platformFactories[name]; ok && f != nil {
		return f(deviceID, r)
	}
	return nil
}
