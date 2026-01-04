package middleware

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/global"
)

var (
	cachedOfficialTime time.Time
	cachedTimeMu       sync.RWMutex
)

// InitOfficialTime initializes the official time cache and starts a background
// goroutine that refreshes it every 10 minutes.
func InitOfficialTime() {
	go func() {
		// Fetch immediately on startup
		updateCachedTime()

		// Refresh every 10 minutes
		ticker := time.NewTicker(10 * time.Minute)
		for range ticker.C {
			updateCachedTime()
		}
	}()
}

func updateCachedTime() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	t := fetchOfficialTime(ctx)
	if !t.IsZero() {
		cachedTimeMu.Lock()
		cachedOfficialTime = t
		cachedTimeMu.Unlock()
	}
}

// GetCachedOfficialTime returns the cached official time.
// If the cache is empty, it returns the current local time.
func GetCachedOfficialTime() time.Time {
	cachedTimeMu.RLock()
	t := cachedOfficialTime
	cachedTimeMu.RUnlock()

	if t.IsZero() {
		return time.Now().UTC()
	}
	return t
}

// fetchOfficialTime attempts to get time from worldtimeapi.org
// Returns zero time if fetch fails
func fetchOfficialTime(ctx context.Context) time.Time {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://worldtimeapi.org/api/timezone/Etc/UTC", nil)
	if err != nil {
		return time.Time{}
	}

	// Use a short custom client to avoid proxy/slow dial issues
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		},
		Timeout: 3 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return time.Time{}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return time.Time{}
	}

	var body struct {
		UtcDatetime string `json:"utc_datetime"`
		Datetime    string `json:"datetime"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return time.Time{}
	}

	var now time.Time
	if body.UtcDatetime != "" {
		if t, err := time.Parse(time.RFC3339Nano, body.UtcDatetime); err == nil {
			now = t.UTC()
		}
	}
	if now.IsZero() && body.Datetime != "" {
		if t, err := time.Parse(time.RFC3339Nano, body.Datetime); err == nil {
			now = t.UTC()
		}
	}

	return now
}

// VersionTimeMiddleware checks official time against configured end-of-life.
func VersionTimeMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Only enforce if configured
		if global.Config == nil || global.VersionEndTime.IsZero() {
			c.Next()
			return
		}

		// Skip streaming and websocket upgrades
		accept := strings.ToLower(c.GetHeader("Accept"))
		if strings.Contains(accept, "text/event-stream") || strings.ToLower(c.GetHeader("Upgrade")) == "websocket" {
			c.Next()
			return
		}

		// Also skip if path explicitly contains common stream indicators
		path := strings.ToLower(c.Request.URL.Path)
		if strings.Contains(path, "/stream") || strings.Contains(path, "/ws/") || strings.Contains(path, "/events") {
			c.Next()
			return
		}

		// Get cached official time (falls back to local time if cache is empty)
		now := GetCachedOfficialTime()

		// Compare with configured end time (stored in global as local time)
		endUTC := global.VersionEndTime.UTC()
		if now.After(endUTC) {
			// Block protected API calls after EOL
			message := "<b>版本 " + global.Version + " 已经停止维护，请到 " +
				`<a href="https://github.com/lingcetech/VisioBotClient" target="_blank">GitHub</a>` +
				" 下载</b>"
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":   "version_end",
				"message": message,
			})
			return
		}

		c.Next()
	}
}
