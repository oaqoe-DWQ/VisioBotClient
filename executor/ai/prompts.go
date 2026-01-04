package ai

import (
	"fmt"
	"strings"

	"github.com/lingcetech/visiobotclient/executor/llm"
)

// Language represents the prompt language
type Language string

const (
	LangChinese Language = "zh"
	LangEnglish Language = "en"
)

// GetSystemPrompt returns the unified system prompt using the llm package.
func GetSystemPrompt(lang Language) string {
	// normalize legacy lang values (e.g., "cn" -> "zh")
	langStr := strings.ToLower(string(lang))
	if langStr == "cn" {
		langStr = "zh"
	}
	if langStr != "en" && langStr != "zh" {
		langStr = "zh"
	}

	// Use llm package as the single source of truth
	promptLang := llm.PromptLangChinese
	if langStr == "en" {
		promptLang = llm.PromptLangEnglish
	}
	prompt, _ := llm.FormatSystemPrompt(llm.PromptConfig{Language: promptLang})
	return prompt
}

// PromptTemplate provides customizable prompt templates
type PromptTemplate struct {
	Language    Language
	DateFormat  string
	ExtraRules  []string
	CustomIntro string
}

// Build generates a complete system prompt from the template
func (pt *PromptTemplate) Build() string {
	base := GetSystemPrompt(pt.Language)

	if pt.CustomIntro != "" {
		base = pt.CustomIntro + "\n\n" + base
	}

	if len(pt.ExtraRules) > 0 {
		base += "\n\n额外规则:\n"
		for i, rule := range pt.ExtraRules {
			base += fmt.Sprintf("%d. %s\n", i+1, rule)
		}
	}

	return base
}

// BuildScreenInfo generates screen info JSON for the model
func BuildScreenInfo(currentApp string, extras map[string]interface{}) string {
	info := map[string]interface{}{
		"current_app": currentApp,
	}
	for k, v := range extras {
		info[k] = v
	}
	// Simple JSON serialization
	result := "{"
	first := true
	for k, v := range info {
		if !first {
			result += ", "
		}
		result += fmt.Sprintf(`"%s": "%v"`, k, v)
		first = false
	}
	result += "}"
	return result
}
