package httpapi

import (
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/khasherdene-b/relay/internal/web"
)

// consoleConfig tells the console which controls to show.
type consoleConfig struct {
	FaultInjection bool   `json:"fault_injection"`
	AuthRequired   bool   `json:"auth_required"`
	TraceURL       string `json:"trace_url,omitempty"`
}

const consoleCSP = "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; " +
	"base-uri 'none'; form-action 'none'"

func mountConsole(r *gin.Engine, cfg consoleConfig) {
	static := web.Static()
	index, err := fs.ReadFile(static, "index.html")
	if err != nil {
		panic(err) // embedded at build time; missing means a broken build
	}
	page := func(c *gin.Context) {
		c.Header("Content-Security-Policy", consoleCSP)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "no-referrer")
		c.Data(http.StatusOK, "text/html; charset=utf-8", index)
	}
	r.GET("/", page)
	r.HEAD("/", page)
	r.GET("/console/config", func(c *gin.Context) { c.JSON(http.StatusOK, cfg) })
	r.StaticFS("/assets", http.FS(static))
}
