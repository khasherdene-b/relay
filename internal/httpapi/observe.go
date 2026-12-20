package httpapi

import (
	"log/slog"
	"strconv"
	"time"

	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"

	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

// observe logs each request with its request and trace IDs, and records
// Prometheus metrics. The route label is the route pattern, never the raw
// path, so job IDs cannot explode metric cardinality.
func observe(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		status := c.Writer.Status()
		elapsed := time.Since(start)
		telemetry.HTTPRequests.WithLabelValues(c.Request.Method, route, strconv.Itoa(status)).Inc()
		telemetry.HTTPSeconds.WithLabelValues(c.Request.Method, route).Observe(elapsed.Seconds())

		ctx := c.Request.Context()
		attrs := []any{
			"request_id", requestid.Get(c), "trace_id", telemetry.TraceID(ctx),
			"method", c.Request.Method, "route", route, "status", status, "ms", elapsed.Milliseconds(),
		}
		if len(c.Errors) > 0 {
			log.ErrorContext(ctx, "request", append(attrs, "err", c.Errors.String())...)
			return
		}
		log.InfoContext(ctx, "request", attrs...)
	}
}
