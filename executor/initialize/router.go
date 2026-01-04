package initialize

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/lingce/httprunner/uixt"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/middleware"
	"github.com/lingcetech/visiobotclient/executor/router"
	"github.com/lingcetech/visiobotclient/executor/static"
	"github.com/lingcetech/visiobotclient/executor/websocket"
)

// Routers initializes all routes
func Routers() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	// Add middleware
	r.Use(gin.Recovery())
	r.Use(corsMiddleware())

	// Health check (no auth required) - returns connection info for auto-connect
	r.GET("/api/v1/health", func(c *gin.Context) {
		version := global.Version
		if version == "" {
			// Fallback to a sane default if version has not been initialized
			version = "0.1.0"
		}
		c.JSON(http.StatusOK, gin.H{
			"status":            "ok",
			"port":              global.ExecutorPort,
			"token":             global.ExecutorToken,
			"version":           version,
			"use_mcp_execution": uixt.UseMCPExecution(),
			"mcp_note":          "uixt MCP is in-process by default; external MCP clients only exist if mcp_config_path is configured",
		})
	})

	// WebSocket endpoint (auth via query param)
	r.GET("/ws/v1/tasks/:id/events", websocket.HandleTaskEvents)

	// API routes with auth and version-time control
	apiV1 := r.Group("/api/v1")
	apiV1.Use(middleware.AuthMiddleware())
	apiV1.Use(middleware.VersionTimeMiddleware())
	{
		routerGroupApp := router.RouterGroupApp

		// Device routes
		routerGroupApp.Device.InitDeviceRouter(apiV1)

		// Task routes
		routerGroupApp.Task.InitTaskRouter(apiV1)

		// Model routes
		routerGroupApp.Model.InitModelRouter(apiV1)

		// UI case routes
		routerGroupApp.UICase.InitUICaseRouter(apiV1)

		// UI agent routes
		routerGroupApp.UIAgent.InitUIAgentRouter(apiV1)

		// Qiniu configuration routes
		routerGroupApp.Qiniu.InitQiniuRouter(apiV1)

		// System routes
		routerGroupApp.System.InitSystemRouter(apiV1)

		// Test case routes
		routerGroupApp.TestCase.InitTestCaseRouter(apiV1)

		// Test report routes
		routerGroupApp.TestReport.InitTestReportRouter(apiV1)
		// Test suite routes
		routerGroupApp.TestSuite.InitTestSuiteRouter(apiV1)
	}

	// Serve static files (frontend)
	staticFS := static.GetFileSystem()
	r.NoRoute(func(c *gin.Context) {
		// Don't serve static files for API routes
		if strings.HasPrefix(c.Request.URL.Path, "/api/") || strings.HasPrefix(c.Request.URL.Path, "/ws/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}

		// Check if file exists
		path := c.Request.URL.Path
		if path == "/" {
			path = "/index.html"
		}

		// Determine file extension for content type and fallback logic
		ext := filepath.Ext(path)

		// Try to open the file
		file, err := staticFS.Open(strings.TrimPrefix(path, "/"))
		if err != nil {
			// Only fallback to index.html for SPA routing if it's not a static asset request
			// Static assets (js, css, images, fonts) should return 404 if not found
			isStaticAsset := ext == ".js" || ext == ".css" || ext == ".png" || ext == ".jpg" ||
				ext == ".jpeg" || ext == ".svg" || ext == ".ico" || ext == ".woff" ||
				ext == ".woff2" || ext == ".ttf" || ext == ".eot" || ext == ".map"

			if isStaticAsset {
				c.JSON(http.StatusNotFound, gin.H{"error": "Static file not found"})
				return
			}

			// For other paths (SPA routes), serve index.html
			file, err = staticFS.Open("index.html")
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
				return
			}
			ext = ".html"
		}
		defer file.Close()

		// Get file info to determine content type
		stat, err := file.Stat()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
			return
		}

		// Set content type based on file extension
		switch ext {
		case ".html":
			c.Header("Content-Type", "text/html; charset=utf-8")
		case ".js":
			c.Header("Content-Type", "application/javascript")
		case ".css":
			c.Header("Content-Type", "text/css")
		case ".json":
			c.Header("Content-Type", "application/json")
		case ".png":
			c.Header("Content-Type", "image/png")
		case ".jpg", ".jpeg":
			c.Header("Content-Type", "image/jpeg")
		case ".svg":
			c.Header("Content-Type", "image/svg+xml")
		case ".ico":
			c.Header("Content-Type", "image/x-icon")
		case ".woff", ".woff2":
			c.Header("Content-Type", "font/woff2")
		case ".ttf":
			c.Header("Content-Type", "font/ttf")
		default:
			c.Header("Content-Type", "application/octet-stream")
		}

		// Serve the file
		http.ServeContent(c.Writer, c.Request, stat.Name(), stat.ModTime(), file)
	})

	return r
}

// corsMiddleware handles CORS for local development with a small allowlist.
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")

		if originAllowed(origin) {
			c.Header("Access-Control-Allow-Origin", origin)
		}
		c.Header("Vary", "Origin")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-Executor-Token")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func originAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	cfg := global.Config
	if cfg == nil || len(cfg.Security.AllowedOrigins) == 0 {
		return false
	}
	for _, allowed := range cfg.Security.AllowedOrigins {
		if origin == allowed {
			return true
		}
	}
	// Allow all localhost ports for development convenience
	if strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:") {
		return true
	}
	return false
}
