package uiagent

import "time"

// AgentConfig carries per-run configuration for the UI agent.
type AgentConfig struct {
	DeviceID     string
	MaxSteps     int
	Lang         string
	SystemPrompt string
	Verbose      bool
	Model        ModelConfig
	Stream       bool // Whether to use streaming output
}

// ModelConfig mirrors basic LLM client fields; concrete client lives in model package.
type ModelConfig struct {
	Provider            string
	BaseURL             string
	APIKey              string
	Model               string
	SupportFormatOutput bool // Whether to use formatted output (response_format)
	// ReasoningEffort controls the model's reasoning effort level if supported.
	// Allowed values: "", "minimal", "low", "medium", "high". Empty means "not set".
	ReasoningEffort string
}

// ScreenInfo is the minimal snapshot of current UI state for the model to reason on.
type ScreenInfo struct {
	App              string                 // current app/bundle/url
	ScreenshotBase64 string                 // optional screenshot for VLM
	Extras           map[string]interface{} // misc structured state (accessibility tree, url, etc.)
}

// ParsedAction is the normalized intent from LLM output.
// Meta usually indicates do/finish; Name is the atomic action (Tap/Type/Swipe/...).
type ParsedAction struct {
	Meta string                 // "do" | "finish" | other markers
	Name string                 // Tap/Type/Swipe/Launch/Back/...
	Args map[string]interface{} // arguments parsed from LLM output
	Raw  string                 // original action text for traceability
}

// ActionStep is the concrete, executable action passed to UIRunner/Platform.
type ActionStep struct {
	Name       string                 // Tap/Type/Swipe/Launch/Back/...
	Params     map[string]interface{} // coordinates/text/package/etc.
	DeviceID   string                 // target device
	DriverType string                 // adb/uia2/etc. if applicable
	Timeout    time.Duration          // per-step timeout
}

// StepExecResult captures the execution outcome of one ActionStep.
type StepExecResult struct {
	Success   bool
	Error     string
	StartedAt time.Time
	EndedAt   time.Time
	Output    map[string]interface{} // any return values (e.g., new screenshot path)
}

// StepExecution combines intent and result for logging and exporting.
type StepExecution struct {
	Index  int
	Action ActionStep
	Result StepExecResult
}

// RunLog aggregates a sequence of executed steps; used for export/replay.
type RunLog struct {
	Task      string
	DeviceID  string
	Steps     []StepExecution
	Variables map[string]interface{} // shared variables produced during run
}

// StepResult is the high-level agent-facing result of one planning/execution loop.
type StepResult struct {
	Success  bool
	Finished bool
	Thinking string
	Message  string
	Action   *ParsedAction
	Log      *RunLog
	Err      error
}
