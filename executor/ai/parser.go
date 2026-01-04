package ai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ParsedAction represents a parsed action from LLM response
type ParsedAction struct {
	Thinking   string                 `json:"thinking,omitempty"`
	Action     string                 `json:"action"`
	Element    []int                  `json:"element,omitempty"`    // [x, y] in 0-1000 coordinates
	Direction  string                 `json:"direction,omitempty"`  // for scroll: up/down/left/right
	Text       string                 `json:"text,omitempty"`       // for input/type
	App        string                 `json:"app,omitempty"`        // for launch
	Parameters map[string]interface{} `json:"parameters,omitempty"` // additional parameters
	Done       bool                   `json:"done"`
}

// ParseActionResponse parses LLM response into a ParsedAction
// Supports multiple formats:
// 1. do(action="Tap", element=[500,500]) / finish() format (Open-AutoGLM style)
// 2. JSON format {"action": "tap", "parameters": {...}}
// 3. XML tags <think>...</think><answer>...</answer>
func ParseActionResponse(response string) (*ParsedAction, error) {
	response = strings.TrimSpace(response)

	// Try to extract thinking from XML tags first
	thinking, answer := extractXMLTags(response)

	// If answer is extracted, use it for further parsing
	if answer != "" {
		response = answer
	}

	// Try do()/finish() format first
	if action, err := parseDoFormat(response); err == nil {
		action.Thinking = thinking
		return action, nil
	}

	// Try JSON format
	if action, err := parseJSONFormat(response); err == nil {
		if thinking != "" && action.Thinking == "" {
			action.Thinking = thinking
		}
		return action, nil
	}

	// Fallback: try to extract JSON from markdown code blocks
	if action, err := parseJSONFromMarkdown(response); err == nil {
		if thinking != "" && action.Thinking == "" {
			action.Thinking = thinking
		}
		return action, nil
	}

	return nil, fmt.Errorf("failed to parse action response: %s", truncate(response, 200))
}

// extractXMLTags extracts content from <think> and <answer> tags
func extractXMLTags(response string) (thinking, answer string) {
	// Extract <think>...</think>
	thinkRe := regexp.MustCompile(`(?s)<think>(.*?)</think>`)
	if matches := thinkRe.FindStringSubmatch(response); len(matches) > 1 {
		thinking = strings.TrimSpace(matches[1])
	}

	// Extract <answer>...</answer>
	answerRe := regexp.MustCompile(`(?s)<answer>(.*?)</answer>`)
	if matches := answerRe.FindStringSubmatch(response); len(matches) > 1 {
		answer = strings.TrimSpace(matches[1])
	}

	return thinking, answer
}

// parseDoFormat parses do(action="...", ...) / finish(...) format
func parseDoFormat(response string) (*ParsedAction, error) {
	// Match finish() or finish(result="...")
	finishRe := regexp.MustCompile(`finish\s*\(\s*(?:result\s*=\s*["']([^"']*)["'])?\s*\)`)
	if matches := finishRe.FindStringSubmatch(response); matches != nil {
		return &ParsedAction{
			Action: "done",
			Done:   true,
			Text:   matches[1], // result text if provided
		}, nil
	}

	// Match do(action="...", ...)
	doRe := regexp.MustCompile(`do\s*\(\s*action\s*=\s*["']([^"']+)["']`)
	matches := doRe.FindStringSubmatch(response)
	if matches == nil {
		return nil, fmt.Errorf("no do() pattern found")
	}

	action := &ParsedAction{
		Action: normalizeAction(matches[1]),
	}

	// Extract element=[x, y]
	elementRe := regexp.MustCompile(`element\s*=\s*\[\s*(\d+)\s*,\s*(\d+)\s*\]`)
	if elemMatches := elementRe.FindStringSubmatch(response); len(elemMatches) > 2 {
		x, _ := strconv.Atoi(elemMatches[1])
		y, _ := strconv.Atoi(elemMatches[2])
		action.Element = []int{x, y}
	}

	// Extract direction="..."
	dirRe := regexp.MustCompile(`direction\s*=\s*["']([^"']+)["']`)
	if dirMatches := dirRe.FindStringSubmatch(response); len(dirMatches) > 1 {
		action.Direction = strings.ToLower(dirMatches[1])
	}

	// Extract text="..." or input="..."
	textRe := regexp.MustCompile(`(?:text|input)\s*=\s*["']([^"']*)["']`)
	if textMatches := textRe.FindStringSubmatch(response); len(textMatches) > 1 {
		action.Text = textMatches[1]
	}

	// Extract app="..." or package="..."
	appRe := regexp.MustCompile(`(?:app|package)\s*=\s*["']([^"']+)["']`)
	if appMatches := appRe.FindStringSubmatch(response); len(appMatches) > 1 {
		action.App = appMatches[1]
	}

	return action, nil
}

// parseJSONFormat parses JSON format response
func parseJSONFormat(response string) (*ParsedAction, error) {
	// Try direct JSON parse
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(response), &raw); err != nil {
		return nil, err
	}

	return mapToAction(raw)
}

// parseJSONFromMarkdown extracts and parses JSON from markdown code blocks
func parseJSONFromMarkdown(response string) (*ParsedAction, error) {
	// Find JSON in code blocks
	patterns := []string{"```json\n", "```\n{", "```{"}
	start := -1

	for _, pattern := range patterns {
		idx := strings.Index(response, pattern)
		if idx != -1 {
			if pattern == "```json\n" {
				start = idx + len(pattern)
			} else if pattern == "```{" {
				start = idx + 3
			} else {
				start = idx + 4
			}
			break
		}
	}

	// Try to find raw JSON
	if start == -1 {
		for i, c := range response {
			if c == '{' {
				start = i
				break
			}
		}
	}

	if start == -1 {
		return nil, fmt.Errorf("no JSON found")
	}

	// Find closing brace
	depth := 0
	end := -1
	for i := start; i < len(response); i++ {
		if response[i] == '{' {
			depth++
		} else if response[i] == '}' {
			depth--
			if depth == 0 {
				end = i + 1
				break
			}
		}
	}

	if end == -1 {
		return nil, fmt.Errorf("incomplete JSON")
	}

	jsonStr := response[start:end]
	return parseJSONFormat(jsonStr)
}

// mapToAction converts a map to ParsedAction
func mapToAction(raw map[string]interface{}) (*ParsedAction, error) {
	action := &ParsedAction{
		Parameters: make(map[string]interface{}),
	}

	// Extract action name
	if a, ok := raw["action"].(string); ok {
		action.Action = normalizeAction(a)
	} else {
		return nil, fmt.Errorf("missing action field")
	}

	// Extract thinking/thought
	if t, ok := raw["thinking"].(string); ok {
		action.Thinking = t
	} else if t, ok := raw["thought"].(string); ok {
		action.Thinking = t
	}

	// Extract done flag
	if d, ok := raw["done"].(bool); ok {
		action.Done = d
	}
	if action.Action == "done" || action.Action == "finish" {
		action.Done = true
		action.Action = "done"
	}

	// Extract element coordinates
	if elem, ok := raw["element"].([]interface{}); ok && len(elem) >= 2 {
		action.Element = []int{toInt(elem[0]), toInt(elem[1])}
	}

	// Extract from parameters object
	if params, ok := raw["parameters"].(map[string]interface{}); ok {
		action.Parameters = params

		// Extract x, y coordinates
		if x, ok := params["x"]; ok {
			if y, ok := params["y"]; ok {
				action.Element = []int{toRelativeCoord(x), toRelativeCoord(y)}
			}
		}

		// Extract text
		if t, ok := params["text"].(string); ok {
			action.Text = t
		}

		// Extract direction
		if d, ok := params["direction"].(string); ok {
			action.Direction = strings.ToLower(d)
		}

		// Extract from/to coordinates for swipe
		if fromX, ok := params["from_x"]; ok {
			if fromY, ok := params["from_y"]; ok {
				if toX, ok := params["to_x"]; ok {
					if toY, ok := params["to_y"]; ok {
						action.Parameters["from_element"] = []int{toRelativeCoord(fromX), toRelativeCoord(fromY)}
						action.Parameters["to_element"] = []int{toRelativeCoord(toX), toRelativeCoord(toY)}
					}
				}
			}
		}
	}

	// Direct field extraction (alternative format)
	if t, ok := raw["text"].(string); ok {
		action.Text = t
	}
	if d, ok := raw["direction"].(string); ok {
		action.Direction = strings.ToLower(d)
	}
	if a, ok := raw["app"].(string); ok {
		action.App = a
	}
	if x, ok := raw["x"]; ok {
		if y, ok := raw["y"]; ok {
			action.Element = []int{toRelativeCoord(x), toRelativeCoord(y)}
		}
	}

	return action, nil
}

// normalizeAction converts action names to standard format
func normalizeAction(action string) string {
	action = strings.ToLower(strings.TrimSpace(action))

	// Map various action names to standard ones
	switch action {
	case "tap", "click", "press":
		return "tap"
	case "doubletap", "double_tap", "doubleclick", "double_click":
		return "double_tap"
	case "longpress", "long_press", "longclick", "long_click":
		return "long_press"
	case "swipe", "drag", "slide":
		return "swipe"
	case "scroll":
		return "scroll"
	case "input", "type", "text", "enter_text":
		return "input"
	case "back", "goback", "go_back":
		return "back"
	case "home", "gohome", "go_home":
		return "home"
	case "wait", "sleep", "pause":
		return "wait"
	case "done", "finish", "complete", "end":
		return "done"
	case "launch", "open", "start", "open_app":
		return "launch"
	case "screenshot", "capture":
		return "screenshot"
	case "takeover", "take_over", "manual":
		return "takeover"
	default:
		return action
	}
}

// toInt converts interface to int
func toInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	default:
		return 0
	}
}

// toRelativeCoord converts coordinate to 0-1000 scale
// Handles both 0-1 ratio and 0-1000 absolute values
func toRelativeCoord(v interface{}) int {
	var f float64
	switch n := v.(type) {
	case int:
		f = float64(n)
	case int64:
		f = float64(n)
	case float64:
		f = n
	case string:
		f, _ = strconv.ParseFloat(n, 64)
	default:
		return 0
	}

	// If value is between 0 and 1, treat as ratio and convert to 0-1000
	if f >= 0 && f <= 1 {
		return int(f * 1000)
	}
	// Otherwise treat as already in 0-1000 scale
	return int(f)
}

// truncate shortens a string for error messages
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// ConvertElementToAbsolute converts 0-1000 element coordinates to absolute screen coordinates
func ConvertElementToAbsolute(element []int, screenWidth, screenHeight int) (x, y int) {
	if len(element) < 2 {
		return 0, 0
	}
	x = element[0] * screenWidth / 1000
	y = element[1] * screenHeight / 1000
	return x, y
}

// ConvertElementToRatio converts 0-1000 element coordinates to 0-1 ratio
func ConvertElementToRatio(element []int) (x, y float64) {
	if len(element) < 2 {
		return 0, 0
	}
	x = float64(element[0]) / 1000.0
	y = float64(element[1]) / 1000.0
	return x, y
}
