package websocket

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/rs/zerolog/log"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for local development
	},
}

// EventHub manages WebSocket connections and broadcasts events
type EventHub struct {
	mu    sync.RWMutex
	conns map[string][]*websocket.Conn
}

// NewEventHub creates a new event hub
func NewEventHub() *EventHub {
	return &EventHub{
		conns: make(map[string][]*websocket.Conn),
	}
}

// Hub is the global event hub instance
var Hub = NewEventHub()

// Register adds a connection for a task
func (h *EventHub) Register(taskID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.conns[taskID] = append(h.conns[taskID], conn)
}

// Unregister removes a connection for a task
func (h *EventHub) Unregister(taskID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	conns := h.conns[taskID]
	for i, c := range conns {
		if c == conn {
			h.conns[taskID] = append(conns[:i], conns[i+1:]...)
			break
		}
	}
	if len(h.conns[taskID]) == 0 {
		delete(h.conns, taskID)
	}
}

// Broadcast sends an event to all connections for a task
func (h *EventHub) Broadcast(taskID string, event interface{}) {
	h.mu.RLock()
	conns := h.conns[taskID]
	h.mu.RUnlock()

	for _, conn := range conns {
		if err := conn.WriteJSON(event); err != nil {
			log.Error().Err(err).Str("task_id", taskID).Msg("failed to broadcast event")
		}
	}
}

// HandleTaskEvents handles WebSocket connections for task events
func HandleTaskEvents(c *gin.Context) {
	taskID := c.Param("id")
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "task id is required"})
		return
	}

	// Validate token from query param
	token := c.Query("token")
	if token != global.ExecutorToken {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	// Upgrade to WebSocket
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Error().Err(err).Msg("failed to upgrade websocket")
		return
	}
	defer conn.Close()

	// Register connection
	Hub.Register(taskID, conn)

	log.Info().Str("task_id", taskID).Msg("WebSocket client connected")

	// Clean up on disconnect
	defer func() {
		Hub.Unregister(taskID, conn)
		log.Info().Str("task_id", taskID).Msg("WebSocket client disconnected")
	}()

	// Read messages (keep connection alive and handle client messages)
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			// Common/expected disconnect scenarios:
			// - 1000: normal closure (client closes WS normally)
			// - 1001: going away (page refresh / navigation)
			// - 1005: no status received (peer closed without a close frame)
			// - 1006: abnormal closure (connection dropped)
			if websocket.IsUnexpectedCloseError(
				err,
				websocket.CloseNormalClosure,
				websocket.CloseGoingAway,
				websocket.CloseNoStatusReceived,
				websocket.CloseAbnormalClosure,
			) {
				log.Error().Err(err).Str("task_id", taskID).Msg("websocket read error")
			}
			break
		}
		// Handle incoming messages (e.g., confirm, takeover)
		handleClientMessage(taskID, message)
	}
}

// handleClientMessage processes messages from WebSocket clients
func handleClientMessage(taskID string, message []byte) {
	log.Debug().Str("task_id", taskID).Str("message", string(message)).Msg("received client message")

	// Parse message as JSON
	var msg map[string]interface{}
	if err := json.Unmarshal(message, &msg); err != nil {
		log.Error().Err(err).Msg("failed to parse client message")
		return
	}

	// Handle confirmation response
	if msgType, ok := msg["type"].(string); ok && msgType == "confirm_response" {
		handleConfirmResponse(taskID, msg)
		return
	}

	// Handle interaction response
	if msgType, ok := msg["type"].(string); ok && msgType == "interact_response" {
		handleInteractionResponse(taskID, msg)
		return
	}

	// Handle takeover resume
	if msgType, ok := msg["type"].(string); ok && msgType == "takeover_resume" {
		handleTakeoverResume(taskID, msg)
		return
	}
}

// handleConfirmResponse processes confirmation responses from clients
func handleConfirmResponse(taskID string, msg map[string]interface{}) {
	stepIndex, _ := msg["step_index"].(float64)
	approved, _ := msg["approved"].(bool)

	// Send response to confirmation channel
	GlobalConfirmationManager.HandleResponse(taskID, int(stepIndex), approved)
}

// handleInteractionResponse processes interaction responses from clients
func handleInteractionResponse(taskID string, msg map[string]interface{}) {
	stepIndex, _ := msg["step_index"].(float64)
	choice, _ := msg["choice"].(string)

	log.Info().
		Str("task_id", taskID).
		Int("step_index", int(stepIndex)).
		Str("choice", choice).
		Msg("interaction response received")

	GlobalInteractionChoiceManager.HandleChoice(taskID, int(stepIndex), choice)
}

// handleTakeoverResume processes takeover resume messages
func handleTakeoverResume(taskID string, msg map[string]interface{}) {
	stepIndex, _ := msg["step_index"].(float64)
	log.Info().Str("task_id", taskID).Int("step_index", int(stepIndex)).Msg("takeover resumed")
	GlobalTakeoverManager.HandleResume(taskID, int(stepIndex))
}

// BroadcastEvent sends an event to all connected clients for a task
func BroadcastEvent(taskID string, event interface{}) {
	Hub.Broadcast(taskID, event)
}

// GetConnectionCount returns the number of connected clients for a task
func GetConnectionCount(taskID string) int {
	Hub.mu.RLock()
	defer Hub.mu.RUnlock()
	return len(Hub.conns[taskID])
}

// ConfirmationManager manages confirmation requests and responses
type ConfirmationManager struct {
	mu         sync.RWMutex
	pending    map[string]chan bool // key: taskID:stepIndex
	timeout    time.Duration
	defaultVal bool // default value if timeout (false = reject)
}

// GlobalConfirmationManager is the global confirmation manager instance
var GlobalConfirmationManager = &ConfirmationManager{
	pending:    make(map[string]chan bool),
	timeout:    30 * time.Second,
	defaultVal: false, // default to reject for safety
}

// RequestConfirmation requests user confirmation and waits for response
func (cm *ConfirmationManager) RequestConfirmation(taskID string, stepIndex int) (bool, error) {
	key := cm.getKey(taskID, stepIndex)

	// Create response channel
	ch := make(chan bool, 1)

	cm.mu.Lock()
	cm.pending[key] = ch
	cm.mu.Unlock()

	// Clean up after timeout or response
	defer func() {
		cm.mu.Lock()
		delete(cm.pending, key)
		cm.mu.Unlock()
	}()

	// Wait for response or timeout
	select {
	case approved := <-ch:
		return approved, nil
	case <-time.After(cm.timeout):
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("confirmation timeout, defaulting to reject")
		return cm.defaultVal, nil
	}
}

// HandleResponse handles a confirmation response from client
func (cm *ConfirmationManager) HandleResponse(taskID string, stepIndex int, approved bool) {
	key := cm.getKey(taskID, stepIndex)

	cm.mu.RLock()
	ch, ok := cm.pending[key]
	cm.mu.RUnlock()

	if !ok {
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("no pending confirmation found")
		return
	}

	// Send response (non-blocking)
	select {
	case ch <- approved:
	default:
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("confirmation channel full")
	}
}

func (cm *ConfirmationManager) getKey(taskID string, stepIndex int) string {
	return fmt.Sprintf("%s:%d", taskID, stepIndex)
}

// TakeoverManager manages takeover requests and responses
type TakeoverManager struct {
	mu         sync.RWMutex
	pending    map[string]chan bool // key: taskID:stepIndex
	timeout    time.Duration
	defaultVal bool // default value if timeout (true = auto-resume)
}

// GlobalTakeoverManager is the global takeover manager instance
var GlobalTakeoverManager = &TakeoverManager{
	pending:    make(map[string]chan bool),
	timeout:    5 * time.Minute, // 5 minutes timeout for user takeover
	defaultVal: true,            // default to auto-resume
}

// RequestTakeover requests user to take over and waits for resume
func (tm *TakeoverManager) RequestTakeover(taskID string, stepIndex int, message string) (bool, error) {
	key := tm.getKey(taskID, stepIndex)

	// Create response channel
	ch := make(chan bool, 1)

	tm.mu.Lock()
	tm.pending[key] = ch
	tm.mu.Unlock()

	// Clean up after timeout or response
	defer func() {
		tm.mu.Lock()
		delete(tm.pending, key)
		tm.mu.Unlock()
	}()

	// Broadcast takeover request event
	Hub.Broadcast(taskID, map[string]interface{}{
		"type":       "takeover_request",
		"task_id":    taskID,
		"step_index": stepIndex,
		"message":    message,
		"timestamp":  time.Now().Unix(),
	})

	log.Info().
		Str("task_id", taskID).
		Int("step_index", stepIndex).
		Str("message", message).
		Msg("takeover requested, waiting for user")

	// Wait for response or timeout
	select {
	case resumed := <-ch:
		return resumed, nil
	case <-time.After(tm.timeout):
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("takeover timeout, auto-resuming")
		return tm.defaultVal, nil
	}
}

// HandleResume handles a takeover resume from client
func (tm *TakeoverManager) HandleResume(taskID string, stepIndex int) {
	key := tm.getKey(taskID, stepIndex)

	tm.mu.RLock()
	ch, ok := tm.pending[key]
	tm.mu.RUnlock()

	if !ok {
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("no pending takeover found")
		return
	}

	// Send resume signal (non-blocking)
	select {
	case ch <- true:
	default:
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("takeover channel full")
	}
}

func (tm *TakeoverManager) getKey(taskID string, stepIndex int) string {
	return fmt.Sprintf("%s:%d", taskID, stepIndex)
}

// InteractionChoiceManager manages interaction choice requests and responses
type InteractionChoiceManager struct {
	mu         sync.RWMutex
	pending    map[string]chan string // key: taskID:stepIndex
	timeout    time.Duration
	defaultIdx int // default option index if timeout
}

// GlobalInteractionChoiceManager is the global interaction choice manager instance
var GlobalInteractionChoiceManager = &InteractionChoiceManager{
	pending:    make(map[string]chan string),
	timeout:    2 * time.Minute, // 2 minutes timeout for user choice
	defaultIdx: 0,               // default to first option
}

// RequestChoice requests user to make a choice and waits for response
func (icm *InteractionChoiceManager) RequestChoice(taskID string, stepIndex int, message string, options []string) (string, error) {
	if len(options) == 0 {
		return "", fmt.Errorf("no options provided")
	}

	key := icm.getKey(taskID, stepIndex)

	// Create response channel
	ch := make(chan string, 1)

	icm.mu.Lock()
	icm.pending[key] = ch
	icm.mu.Unlock()

	// Clean up after timeout or response
	defer func() {
		icm.mu.Lock()
		delete(icm.pending, key)
		icm.mu.Unlock()
	}()

	// Broadcast interaction request event
	Hub.Broadcast(taskID, map[string]interface{}{
		"type":       "interact_request",
		"task_id":    taskID,
		"step_index": stepIndex,
		"message":    message,
		"options":    options,
		"timestamp":  time.Now().Unix(),
	})

	log.Info().
		Str("task_id", taskID).
		Int("step_index", stepIndex).
		Str("message", message).
		Int("options_count", len(options)).
		Msg("interaction requested, waiting for user choice")

	// Wait for response or timeout
	select {
	case choice := <-ch:
		return choice, nil
	case <-time.After(icm.timeout):
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("interaction timeout, using default option")
		if icm.defaultIdx < len(options) {
			return options[icm.defaultIdx], nil
		}
		return options[0], nil
	}
}

// HandleChoice handles an interaction choice from client
func (icm *InteractionChoiceManager) HandleChoice(taskID string, stepIndex int, choice string) {
	key := icm.getKey(taskID, stepIndex)

	icm.mu.RLock()
	ch, ok := icm.pending[key]
	icm.mu.RUnlock()

	if !ok {
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("no pending interaction found")
		return
	}

	// Send choice (non-blocking)
	select {
	case ch <- choice:
	default:
		log.Warn().
			Str("task_id", taskID).
			Int("step_index", stepIndex).
			Msg("interaction channel full")
	}
}

func (icm *InteractionChoiceManager) getKey(taskID string, stepIndex int) string {
	return fmt.Sprintf("%s:%d", taskID, stepIndex)
}

// BroadcastNoteSaved broadcasts a note saved event
func BroadcastNoteSaved(taskID string, stepIndex int, note string) {
	Hub.Broadcast(taskID, map[string]interface{}{
		"type":       "note_saved",
		"task_id":    taskID,
		"step_index": stepIndex,
		"note":       note,
		"timestamp":  time.Now().Unix(),
	})
}
