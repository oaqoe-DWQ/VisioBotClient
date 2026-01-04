package runner

import (
	"context"

	"github.com/lingcetech/visiobotclient/executor/uiagent"
)

// UIRunner is the bridge to httprunner (or other engines) for executing ActionStep.
// It also exposes exporting/replaying capabilities for successful runs.
type UIRunner interface {
	RunStep(ctx context.Context, step uiagent.ActionStep) (uiagent.StepExecResult, error)
	RunCase(ctx context.Context, casePath string) (*uiagent.RunLog, error)
	ExportCase(ctx context.Context, log uiagent.RunLog, targetPath string) error
}
