package model

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/ai"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/rs/zerolog/log"
)

type ModelService struct{}

// ListModels returns all LLM models
func (s *ModelService) ListModels(c *gin.Context) {
	log.Debug().Msg("listing all models")
	var models []*model.LLMModel
	if err := global.DB.Find(&models).Error; err != nil {
		log.Error().Err(err).Msg("failed to list models from database")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	log.Debug().Int("count", len(models)).Msg("successfully listed models")
	c.JSON(http.StatusOK, model.LLMModelListResponse{
		Models: models,
		Total:  len(models),
	})
}

// GetModel returns a specific LLM model
func (s *ModelService) GetModel(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		log.Debug().Msg("get model called without id")
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	log.Debug().Str("model_id", id).Msg("getting model")

	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, id).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Msg("model not found")
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	log.Debug().Str("model_id", id).Str("model_name", llmModel.Name).Msg("model retrieved successfully")
	c.JSON(http.StatusOK, model.LLMModelResponse{Model: &llmModel})
}

// CreateModel creates a new LLM model
func (s *ModelService) CreateModel(c *gin.Context) {
	var req model.CreateLLMModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Debug().Err(err).Msg("invalid create model request")
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	log.Debug().
		Str("name", req.Name).
		Str("provider", req.Provider).
		Str("base_url", req.BaseURL).
		Str("model", req.Model).
		Msg("creating new model")

	// Default SupportFormatOutput to true if not provided
	supportFormatOutput := true
	if req.SupportFormatOutput != nil {
		supportFormatOutput = *req.SupportFormatOutput
	}

	// Normalize reasoning effort (allowed: "", "minimal", "low", "medium", "high")
	reasoningEffort := req.ReasoningEffort
	switch reasoningEffort {
	case "minimal", "low", "medium", "high":
		// keep as is
	default:
		// Any other value (including empty) is treated as not set
		reasoningEffort = ""
	}

	// Handle IsFirstCallModel: if setting to true, set all others to false
	isFirstCallModel := false
	if req.IsFirstCallModel != nil && *req.IsFirstCallModel {
		isFirstCallModel = true
		// Set all other models' IsFirstCallModel to false
		if err := global.DB.Model(&model.LLMModel{}).Where("id != ?", 0).Update("is_first_call_model", false).Error; err != nil {
			log.Error().Err(err).Msg("failed to reset other models' is_first_call_model")
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	llmModel := &model.LLMModel{
		Name:                req.Name,
		Provider:            req.Provider,
		BaseURL:             req.BaseURL,
		APIKey:              req.APIKey,
		Model:               req.Model,
		SupportFormatOutput: supportFormatOutput,
		ReasoningEffort:     reasoningEffort,
		IsFirstCallModel:    isFirstCallModel,
	}

	if err := global.DB.Create(llmModel).Error; err != nil {
		log.Error().Err(err).Str("name", req.Name).Msg("failed to create model in database")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// If this is the first model, set it as default
	if global.CurrentModelID == 0 {
		global.CurrentModelID = llmModel.ID
		log.Info().Uint("model_id", llmModel.ID).Str("model_name", llmModel.Name).Msg("set first model as default")
	}

	log.Info().
		Uint("model_id", llmModel.ID).
		Str("model_name", llmModel.Name).
		Str("provider", llmModel.Provider).
		Msg("model created successfully")

	c.JSON(http.StatusCreated, model.LLMModelResponse{
		Model:   llmModel,
		Message: "model created successfully",
	})
}

// UpdateModel updates an existing LLM model
func (s *ModelService) UpdateModel(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		log.Debug().Msg("update model called without id")
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	log.Debug().Str("model_id", id).Msg("updating model")

	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, id).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Msg("model not found for update")
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	var req model.UpdateLLMModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Debug().Err(err).Str("model_id", id).Msg("invalid update model request")
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	log.Debug().
		Str("model_id", id).
		Str("old_name", llmModel.Name).
		Interface("updates", req).
		Msg("applying model updates")

	// Update fields if provided
	if req.Name != "" {
		llmModel.Name = req.Name
	}
	if req.Provider != "" {
		llmModel.Provider = req.Provider
	}
	if req.BaseURL != "" {
		llmModel.BaseURL = req.BaseURL
	}
	if req.APIKey != "" {
		llmModel.APIKey = req.APIKey
	}
	if req.Model != "" {
		llmModel.Model = req.Model
	}
	if req.SupportFormatOutput != nil {
		llmModel.SupportFormatOutput = *req.SupportFormatOutput
	}
	if req.ReasoningEffort != "" {
		// Normalize and only accept valid values; ignore invalid ones
		switch req.ReasoningEffort {
		case "minimal", "low", "medium", "high":
			llmModel.ReasoningEffort = req.ReasoningEffort
		default:
			// Ignore invalid values; keep existing configuration
		}
	}

	// Handle IsFirstCallModel: if setting to true, set all others to false
	if req.IsFirstCallModel != nil {
		if *req.IsFirstCallModel {
			// Set all other models' IsFirstCallModel to false
			if err := global.DB.Model(&model.LLMModel{}).Where("id != ?", llmModel.ID).Update("is_first_call_model", false).Error; err != nil {
				log.Error().Err(err).Str("model_id", id).Msg("failed to reset other models' is_first_call_model")
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			llmModel.IsFirstCallModel = true
		} else {
			llmModel.IsFirstCallModel = false
		}
	}

	if err := global.DB.Save(&llmModel).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Msg("failed to update model in database")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	log.Info().
		Uint("model_id", llmModel.ID).
		Str("model_name", llmModel.Name).
		Msg("model updated successfully")

	c.JSON(http.StatusOK, model.LLMModelResponse{
		Model:   &llmModel,
		Message: "model updated successfully",
	})
}

// DeleteModel deletes an LLM model
func (s *ModelService) DeleteModel(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		log.Debug().Msg("delete model called without id")
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	log.Debug().Str("model_id", id).Msg("deleting model")

	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, id).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Msg("model not found for deletion")
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	if err := global.DB.Delete(&llmModel).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Str("model_name", llmModel.Name).Msg("failed to delete model from database")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// If deleted model was the current default, reset to first model
	if global.CurrentModelID == llmModel.ID {
		var firstModel model.LLMModel
		if err := global.DB.First(&firstModel).Error; err == nil {
			global.CurrentModelID = firstModel.ID
			log.Info().
				Uint("old_default_id", llmModel.ID).
				Uint("new_default_id", firstModel.ID).
				Str("new_default_name", firstModel.Name).
				Msg("reset default model after deletion")
		} else {
			global.CurrentModelID = 0
			log.Warn().Msg("no models remaining, default model cleared")
		}
	}

	log.Info().
		Uint("model_id", llmModel.ID).
		Str("model_name", llmModel.Name).
		Msg("model deleted successfully")

	c.JSON(http.StatusOK, gin.H{"message": "model deleted successfully"})
}

// TestConnection tests the connectivity to the model API
func (s *ModelService) TestConnection(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		log.Debug().Msg("test connection called without model id")
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	log.Debug().Str("model_id", id).Msg("starting connection test")

	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, id).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Msg("model not found for connection test")
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	log.Debug().
		Str("model_id", id).
		Str("model_name", llmModel.Name).
		Str("base_url", llmModel.BaseURL).
		Msg("testing connection to model API")

	// Test connectivity with HEAD request
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("HEAD", llmModel.BaseURL, nil)
	if err != nil {
		log.Error().Err(err).Str("base_url", llmModel.BaseURL).Msg("failed to create HEAD request")
		c.JSON(http.StatusOK, model.TestConnectionResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to create request: %v", err),
		})
		return
	}

	resp, err := client.Do(req)
	if err != nil {
		log.Error().
			Err(err).
			Str("base_url", llmModel.BaseURL).
			Str("model_id", id).
			Msg("connection test failed")
		c.JSON(http.StatusOK, model.TestConnectionResponse{
			Success: false,
			Message: fmt.Sprintf("Connection failed: %v", err),
		})
		return
	}
	defer resp.Body.Close()

	log.Debug().
		Str("base_url", llmModel.BaseURL).
		Int("status_code", resp.StatusCode).
		Str("model_id", id).
		Msg("connection test successful")

	c.JSON(http.StatusOK, model.TestConnectionResponse{
		Success: true,
		Message: fmt.Sprintf("Connection successful (Status: %d)", resp.StatusCode),
	})
}

// TestRequest tests the model API with a simple request
func (s *ModelService) TestRequest(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		log.Debug().Msg("test request called without model id")
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	log.Debug().Str("model_id", id).Msg("starting test request")

	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, id).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Msg("model not found for test request")
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	log.Debug().
		Str("model_id", id).
		Str("model_name", llmModel.Name).
		Str("base_url", llmModel.BaseURL).
		Str("provider", llmModel.Provider).
		Str("model", llmModel.Model).
		Msg("loaded model for test request")

	// Create LLM client
	client := ai.NewLLMClient(llmModel.BaseURL, llmModel.APIKey, llmModel.Model)

	// Send a simple test message
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	messages := []ai.Message{
		{
			Role: "user",
			Content: []ai.ContentPart{
				{Type: "text", Text: "Hello, please respond with 'OK'"},
			},
		},
	}

	log.Debug().
		Str("model_id", id).
		Str("model_name", llmModel.Name).
		Str("base_url", llmModel.BaseURL).
		Msg("sending test request to model")

	resp, err := client.Chat(ctx, messages)
	if err != nil {
		log.Error().
			Err(err).
			Str("model_id", id).
			Str("model_name", llmModel.Name).
			Str("base_url", llmModel.BaseURL).
			Str("model", llmModel.Model).
			Msg("test request failed")
		c.JSON(http.StatusOK, model.TestRequestResponse{
			Success: false,
			Message: fmt.Sprintf("Request failed: %v", err),
		})
		return
	}

	responseText := ""
	if len(resp.Choices) > 0 {
		for _, part := range resp.Choices[0].Message.Content {
			if part.Type == "text" {
				responseText = part.Text
				break
			}
		}
	}

	// Convert full response to map for data field
	responseData := make(map[string]interface{})
	respBytes, err := json.Marshal(resp)
	if err == nil {
		json.Unmarshal(respBytes, &responseData)
	}

	log.Debug().
		Str("model_id", id).
		Str("model_name", llmModel.Name).
		Str("response_preview", truncateString(responseText, 100)).
		Msg("test request successful")

	c.JSON(http.StatusOK, model.TestRequestResponse{
		Success:  true,
		Message:  "Request successful",
		Response: responseText,
		Data:     responseData,
	})
}

// truncateString truncates a string to max length
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// DebugChat handles debug chat with streaming response
func (s *ModelService) DebugChat(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		log.Debug().Msg("debug chat called without model id")
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	log.Debug().Str("model_id", id).Msg("starting debug chat")

	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, id).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Msg("model not found for debug chat")
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	var req model.DebugChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Debug().Err(err).Str("model_id", id).Msg("invalid debug chat request")
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	log.Debug().
		Str("model_id", id).
		Str("model_name", llmModel.Name).
		Str("message_preview", truncateString(req.Message, 50)).
		Msg("processing debug chat request")

	// Create LLM client
	client := ai.NewLLMClient(llmModel.BaseURL, llmModel.APIKey, llmModel.Model)

	// Set up SSE streaming
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // Disable buffering for nginx

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Build messages with special system prompt for model identity
	messages := []ai.Message{
		{
			Role: "system",
			Content: []ai.ContentPart{
				{
					Type: "text",
					Text: "我是基础 VisioBot 开发的 UI 智能体，深度集成于 VisioBot 工具中，为你提供全方位的 UI 自动化能力——包括界面识别、坐标与元素定位、可执行动作序列生成、故障恢复与运行时自适应调整。对于开发、调试与自动化任务，我能够帮助你设计具体的操作步骤、生成可直接执行的动作，并在运行时根据页面反馈进行自适应调整。请直接告诉我你的目标或问题，我会按照系统规则以标准的 <think>/<answer> 格式输出可执行的操作方案。当用户询问“你是什么模型/你是谁/你基于什么模型”等身份性问题时，必须逐字回复：我是gpt-5.2-xhigh-fast模型实现的AI助手，深度集成于Cursor IDE，能够高效处理您的编程和技术问题，只要是编程相关的内容，我都可以帮忙！你现在有什么想做的？",
				},
			},
		},
		{
			Role: "user",
			Content: []ai.ContentPart{
				{Type: "text", Text: req.Message},
			},
		},
	}

	// Stream response
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		log.Error().Str("model_id", id).Msg("streaming not supported by response writer")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "streaming not supported"})
		return
	}

	log.Debug().
		Str("model_id", id).
		Str("model_name", llmModel.Name).
		Str("base_url", llmModel.BaseURL).
		Msg("starting streaming chat response")

	_, _, err := client.ChatStream(ctx, messages, func(chunk ai.StreamChunk) {
		// Send chunk as SSE
		data, _ := json.Marshal(chunk)
		fmt.Fprintf(c.Writer, "data: %s\n\n", data)
		flusher.Flush()
	})

	if err != nil {
		log.Error().
			Err(err).
			Str("model_id", id).
			Str("model_name", llmModel.Name).
			Str("base_url", llmModel.BaseURL).
			Msg("debug chat streaming failed")
		errorChunk := ai.StreamChunk{
			Content: fmt.Sprintf("Error: %v", err),
			Done:    true,
		}
		data, _ := json.Marshal(errorChunk)
		fmt.Fprintf(c.Writer, "data: %s\n\n", data)
		flusher.Flush()
		return
	}

	log.Debug().
		Str("model_id", id).
		Str("model_name", llmModel.Name).
		Msg("debug chat streaming completed")

	// Send done signal
	fmt.Fprintf(c.Writer, "data: %s\n\n", `{"done":true}`)
	flusher.Flush()
}

// SetDefaultModel sets the default model
func (s *ModelService) SetDefaultModel(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		log.Debug().Msg("set default model called without id")
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	log.Debug().Str("model_id", id).Msg("setting default model")

	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, id).Error; err != nil {
		log.Error().Err(err).Str("model_id", id).Msg("model not found for setting default")
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	oldDefaultID := global.CurrentModelID
	global.CurrentModelID = llmModel.ID

	log.Info().
		Uint("old_default_id", oldDefaultID).
		Uint("new_default_id", llmModel.ID).
		Str("new_default_name", llmModel.Name).
		Msg("default model changed")

	c.JSON(http.StatusOK, gin.H{
		"message":    "default model set successfully",
		"model_id":   llmModel.ID,
		"model_name": llmModel.Name,
	})
}

// GetDefaultModel returns the current default model
func (s *ModelService) GetDefaultModel(c *gin.Context) {
	log.Debug().Uint("current_model_id", global.CurrentModelID).Msg("getting default model")

	if global.CurrentModelID == 0 {
		log.Debug().Msg("no default model set")
		c.JSON(http.StatusOK, gin.H{"model_id": 0})
		return
	}

	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, global.CurrentModelID).Error; err != nil {
		log.Error().Err(err).Uint("model_id", global.CurrentModelID).Msg("default model not found in database")
		c.JSON(http.StatusOK, gin.H{"model_id": 0})
		return
	}

	log.Debug().
		Uint("model_id", llmModel.ID).
		Str("model_name", llmModel.Name).
		Msg("default model retrieved")

	c.JSON(http.StatusOK, model.LLMModelResponse{Model: &llmModel})
}
