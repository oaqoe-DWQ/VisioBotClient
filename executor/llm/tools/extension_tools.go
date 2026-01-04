package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/tools"
)

// Ensure all extension tools implement the Tool interface
var (
	_ tools.Tool = (*TranslateTool)(nil)
	_ tools.Tool = (*DocGeneratorTool)(nil)
	_ tools.Tool = (*ImageGeneratorTool)(nil)
	_ tools.Tool = (*NoteTool)(nil)
	_ tools.Tool = (*CallAPITool)(nil)
)

// TranslateTool translates text using LLM.
type TranslateTool struct {
	LLM llms.Model
}

func (t *TranslateTool) Name() string {
	return "Translate"
}

func (t *TranslateTool) Description() string {
	return `翻译文本。
输入格式: {"text": "要翻译的内容", "target_lang": "en"}
text: 要翻译的文本
target_lang: 目标语言代码 (如 "en", "zh", "ja", "ko")`
}

func (t *TranslateTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Text       string `json:"text"`
		TargetLang string `json:"target_lang"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	if params.Text == "" {
		return FormatError(fmt.Errorf("text is required")), nil
	}

	if params.TargetLang == "" {
		params.TargetLang = "en" // default to English
	}

	if t.LLM == nil {
		return FormatError(fmt.Errorf("LLM not configured")), nil
	}

	// Build translation prompt
	prompt := fmt.Sprintf("Translate the following text to %s. Only output the translated text, no explanations:\n\n%s",
		getLanguageName(params.TargetLang), params.Text)

	// Call LLM for translation
	result, err := llms.GenerateFromSinglePrompt(ctx, t.LLM, prompt)
	if err != nil {
		return FormatError(fmt.Errorf("translation failed: %w", err)), nil
	}

	return FormatSuccess(fmt.Sprintf("Translated to %s: %s", params.TargetLang, result)), nil
}

// DocGeneratorTool generates documents using LLM.
type DocGeneratorTool struct {
	LLM llms.Model
}

func (t *DocGeneratorTool) Name() string {
	return "GenerateDoc"
}

func (t *DocGeneratorTool) Description() string {
	return `生成文档。
输入格式: {"type": "report|summary|api", "content": "要处理的内容", "title": "文档标题"}
type: 文档类型 (report=报告, summary=摘要, api=API文档)
content: 要生成文档的内容
title: 可选的文档标题`
}

func (t *DocGeneratorTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Type    string `json:"type"`
		Content string `json:"content"`
		Title   string `json:"title"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	if params.Content == "" {
		return FormatError(fmt.Errorf("content is required")), nil
	}

	if params.Type == "" {
		params.Type = "summary" // default to summary
	}

	if t.LLM == nil {
		return FormatError(fmt.Errorf("LLM not configured")), nil
	}

	// Build document generation prompt based on type
	var prompt string
	switch params.Type {
	case "report":
		prompt = fmt.Sprintf("Generate a detailed report based on the following content:\n\n%s", params.Content)
		if params.Title != "" {
			prompt = fmt.Sprintf("Generate a detailed report titled '%s' based on the following content:\n\n%s", params.Title, params.Content)
		}
	case "api":
		prompt = fmt.Sprintf("Generate API documentation based on the following content:\n\n%s", params.Content)
	default: // summary
		prompt = fmt.Sprintf("Generate a concise summary of the following content:\n\n%s", params.Content)
	}

	// Call LLM for document generation
	result, err := llms.GenerateFromSinglePrompt(ctx, t.LLM, prompt)
	if err != nil {
		return FormatError(fmt.Errorf("document generation failed: %w", err)), nil
	}

	return FormatSuccess(fmt.Sprintf("Generated %s document:\n%s", params.Type, result)), nil
}

// ImageGeneratorTool generates images (placeholder for future implementation).
type ImageGeneratorTool struct {
	APIKey  string
	BaseURL string
}

func (t *ImageGeneratorTool) Name() string {
	return "GenerateImage"
}

func (t *ImageGeneratorTool) Description() string {
	return `生成图片（目前为占位实现）。
输入格式: {"prompt": "图片描述", "size": "1024x1024"}
prompt: 图片描述
size: 可选的图片尺寸`
}

func (t *ImageGeneratorTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Prompt string `json:"prompt"`
		Size   string `json:"size"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	if params.Prompt == "" {
		return FormatError(fmt.Errorf("prompt is required")), nil
	}

	// TODO: Implement actual image generation using DALL-E or other APIs
	// For now, return a placeholder response
	return FormatSuccess(fmt.Sprintf("Image generation requested: %s (Note: This is a placeholder. Actual implementation pending.)", params.Prompt)), nil
}

// CallAPITool calls LLM to summarize or analyze content.
type CallAPITool struct {
	LLM llms.Model
}

func (t *CallAPITool) Name() string {
	return "CallAPI"
}

func (t *CallAPITool) Description() string {
	return `调用LLM总结或评论当前页面或已记录的内容。
输入格式: {"instruction": "总结以下内容", "content": "要处理的内容"}`
}

func (t *CallAPITool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Instruction string `json:"instruction"`
		Content     string `json:"content"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	if params.Instruction == "" {
		params.Instruction = "请总结以下内容"
	}

	if t.LLM == nil {
		return FormatError(fmt.Errorf("LLM not configured")), nil
	}

	// Build prompt
	prompt := params.Instruction
	if params.Content != "" {
		prompt = fmt.Sprintf("%s\n\n%s", params.Instruction, params.Content)
	}

	// Call LLM
	result, err := llms.GenerateFromSinglePrompt(ctx, t.LLM, prompt)
	if err != nil {
		return FormatError(fmt.Errorf("API call failed: %w", err)), nil
	}

	return FormatSuccess(fmt.Sprintf("API response: %s", result)), nil
}

// Helper functions

// getLanguageName returns the full name of a language from its code.
func getLanguageName(code string) string {
	languages := map[string]string{
		"en": "English",
		"zh": "Chinese",
		"ja": "Japanese",
		"ko": "Korean",
		"fr": "French",
		"de": "German",
		"es": "Spanish",
		"it": "Italian",
		"pt": "Portuguese",
		"ru": "Russian",
		"ar": "Arabic",
	}

	if name, ok := languages[code]; ok {
		return name
	}
	return code
}

// CreateExtensionTools creates all extension tools.
// Note: NoteTool is now in interaction_tools.go
func CreateExtensionTools(llm llms.Model) []tools.Tool {
	return []tools.Tool{
		&TranslateTool{LLM: llm},
		&DocGeneratorTool{LLM: llm},
		&ImageGeneratorTool{},
		&CallAPITool{LLM: llm},
	}
}
