// Package httpapi is Relay's public HTTP interface, built on Gin.
//
//	POST /v1/jobs                     create a job (Idempotency-Key optional)
//	GET  /v1/jobs                     newest jobs with deliveries and receipts
//	GET  /v1/jobs/:id                 one job
//	GET  /v1/accounts/:account/total  the protected effect
//	GET  /v1/stats                    counters
//
// /v1 routes require an API key when keys are configured, and are rate
// limited per client. The console (/) is served only when enabled.
// Health and metrics live on the separate ops port (see opsserver).
package httpapi

import (
	"context"
	"log/slog"

	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/khasherdene-b/relay/internal/jobs"
)

// Store is what the handlers need from the jobs package.
type Store interface {
	Create(ctx context.Context, id uuid.UUID, n jobs.NewJob) (jobs.Job, bool, error)
	Get(ctx context.Context, id uuid.UUID) (jobs.Job, error)
	Recent(ctx context.Context, limit int) ([]jobs.JobDetail, error)
	AccountTotal(ctx context.Context, account string) (jobs.Total, error)
	Stats(ctx context.Context) (jobs.Stats, error)
}

type Options struct {
	Store               Store
	Log                 *slog.Logger
	APIKeyHashes        []string // empty: no auth (development only)
	RateLimit           float64  // requests per second per client
	RateBurst           int
	Console             bool
	AllowFaultInjection bool
	TraceURL            string // console trace link, {trace_id} replaced
}

func New(o Options) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	_ = r.SetTrustedProxies(nil) // never trust X-Forwarded-For from clients
	r.Use(otelgin.Middleware("relay-api"), gin.Recovery(), requestid.New(), observe(o.Log))

	if o.Console {
		mountConsole(r, consoleConfig{
			FaultInjection: o.AllowFaultInjection, TraceURL: o.TraceURL,
			AuthRequired: len(o.APIKeyHashes) > 0,
		})
	}

	h := &handlers{store: o.Store, allowFaults: o.AllowFaultInjection}
	v1 := r.Group("/v1", authenticate(newKeySet(o.APIKeyHashes)), rateLimit(o.RateLimit, o.RateBurst))
	v1.POST("/jobs", h.create)
	v1.GET("/jobs", h.recent)
	v1.GET("/jobs/:id", h.get)
	v1.GET("/accounts/:account/total", h.total)
	v1.GET("/stats", h.stats)

	r.NoRoute(func(c *gin.Context) { problem(c, 404, "no such route") })
	return r
}
