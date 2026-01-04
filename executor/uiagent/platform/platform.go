package platform

import (
	"context"

	"github.com/lingcetech/visiobotclient/executor/uiagent"
)

// Platform abstracts device/browser specific capabilities (Android/Web/iOS/Harmony).
type Platform interface {
	CaptureState(ctx context.Context) (uiagent.ScreenInfo, error)
	ExecuteLowLevelAction(ctx context.Context, step uiagent.ActionStep) (uiagent.StepExecResult, error)
	DeviceID() string
}
