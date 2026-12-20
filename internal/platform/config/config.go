// Package config reads Relay's settings from the environment into one typed
// struct, grouped by concern, and validates them at startup.
//
// AWS settings (region, credentials, AWS_ENDPOINT_URL_SQS) and tracing
// (OTEL_*) are not read here: their SDKs read the standard variables, which
// is what makes local and real AWS the same code path.
package config

import (
	"errors"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// Env is "development" or "production". Production refuses unsafe settings.
	Env         string `env:"RELAY_ENV"          envDefault:"development"`
	DatabaseURL string `env:"RELAY_DATABASE_URL,required,notEmpty"`

	Queue     Queue
	HTTP      HTTP
	Outbox    Outbox
	Worker    Worker
	Webhook   Webhook
	Retention Retention
}

type Queue struct {
	URL               string        `env:"RELAY_QUEUE_URL"`
	DLQURL            string        `env:"RELAY_DLQ_URL"`
	WaitSeconds       int32         `env:"RELAY_WAIT_SECONDS"       envDefault:"10"`
	VisibilityTimeout time.Duration `env:"RELAY_VISIBILITY_TIMEOUT" envDefault:"30s"`
}

type HTTP struct {
	Addr    string `env:"RELAY_HTTP_ADDR" envDefault:":8080"`
	OpsAddr string `env:"RELAY_OPS_ADDR"  envDefault:":9090"` // /livez /readyz /metrics
	// APIKeyHashes are SHA-256 hex digests of the accepted API keys
	// (`relayctl apikey new` prints one). Empty disables auth in development.
	APIKeyHashes []string `env:"RELAY_API_KEY_HASHES" envSeparator:","`
	RateLimit    float64  `env:"RELAY_RATE_LIMIT"     envDefault:"50"`  // requests/second per client
	RateBurst    int      `env:"RELAY_RATE_BURST"     envDefault:"100"` // bucket size per client
	Console      bool     `env:"RELAY_CONSOLE"`
	// AllowFaultInjection lets clients set simulate_lost_ack. Demo only.
	AllowFaultInjection bool `env:"RELAY_ALLOW_FAULT_INJECTION"`
	// TraceURL links console rows to a trace UI; {trace_id} is replaced.
	TraceURL string `env:"RELAY_TRACE_URL"`
}

type Outbox struct {
	PublishInterval time.Duration `env:"RELAY_PUBLISH_INTERVAL" envDefault:"500ms"`
}

type Worker struct {
	Concurrency int `env:"RELAY_WORKER_CONCURRENCY" envDefault:"4"`
}

type Webhook struct {
	URL         string        `env:"RELAY_WEBHOOK_URL"` // empty disables receipts
	Secret      string        `env:"RELAY_WEBHOOK_SECRET"`
	MaxAttempts int           `env:"RELAY_WEBHOOK_MAX_ATTEMPTS" envDefault:"8"`
	Concurrency int           `env:"RELAY_WEBHOOK_CONCURRENCY"  envDefault:"16"`
	Timeout     time.Duration `env:"RELAY_WEBHOOK_TIMEOUT"      envDefault:"5s"`
}

type Retention struct {
	Outbox     time.Duration `env:"RELAY_RETAIN_OUTBOX"     envDefault:"168h"` // published rows
	Deliveries time.Duration `env:"RELAY_RETAIN_DELIVERIES" envDefault:"720h"`
	Interval   time.Duration `env:"RELAY_HOUSEKEEPING_INTERVAL" envDefault:"15s"`
}

// Load parses and validates the environment.
func Load() (Config, error) {
	c, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, err //nolint:wrapcheck // env errors already name the variable
	}
	return c, c.validate()
}

func (c Config) IsProduction() bool { return c.Env == "production" }

// ReceiptsEnabled reports whether receipt webhooks are configured.
func (c Config) ReceiptsEnabled() bool { return c.Webhook.URL != "" }

// RequireQueue is called by the binaries that talk to the queue.
func (c Config) RequireQueue() error {
	if c.Queue.URL == "" {
		return errors.New("RELAY_QUEUE_URL is required")
	}
	return nil
}
