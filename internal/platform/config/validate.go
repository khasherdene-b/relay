package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"time"
)

func (c Config) validate() error {
	var errs []error
	check := func(ok bool, msg string) {
		if !ok {
			errs = append(errs, errors.New(msg))
		}
	}

	check(c.Env == "development" || c.Env == "production", "RELAY_ENV must be development or production")
	check(c.Queue.WaitSeconds >= 0 && c.Queue.WaitSeconds <= 20, "RELAY_WAIT_SECONDS must be 0-20 (the SQS limit)")
	check(c.Queue.VisibilityTimeout >= 2*time.Second, "RELAY_VISIBILITY_TIMEOUT must be at least 2s")
	check(c.Outbox.PublishInterval > 0, "RELAY_PUBLISH_INTERVAL must be positive")
	check(c.Worker.Concurrency >= 1 && c.Worker.Concurrency <= 10, "RELAY_WORKER_CONCURRENCY must be 1-10")
	check(c.HTTP.RateLimit > 0 && c.HTTP.RateBurst > 0, "RELAY_RATE_LIMIT and RELAY_RATE_BURST must be positive")
	check(c.Retention.Interval > 0, "RELAY_HOUSEKEEPING_INTERVAL must be positive")
	for _, h := range c.HTTP.APIKeyHashes {
		raw, err := hex.DecodeString(h)
		check(err == nil && len(raw) == 32, "RELAY_API_KEY_HASHES must be SHA-256 hex digests")
	}

	if c.Webhook.URL != "" {
		u, err := url.Parse(c.Webhook.URL)
		check(err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "",
			"RELAY_WEBHOOK_URL must be an http(s) URL")
		check(len(c.Webhook.Secret) >= 32, "RELAY_WEBHOOK_SECRET must be at least 32 characters")
		check(c.Webhook.MaxAttempts >= 1, "RELAY_WEBHOOK_MAX_ATTEMPTS must be at least 1")
		check(c.Webhook.Concurrency >= 1 && c.Webhook.Concurrency <= 256, "RELAY_WEBHOOK_CONCURRENCY must be 1-256")
		if c.IsProduction() && err == nil {
			check(u.Scheme == "https", "RELAY_WEBHOOK_URL must use https in production")
		}
	}

	if c.IsProduction() {
		check(len(c.HTTP.APIKeyHashes) > 0, "production requires RELAY_API_KEY_HASHES")
		check(!c.HTTP.AllowFaultInjection, "production refuses RELAY_ALLOW_FAULT_INJECTION")
	}
	if len(errs) > 0 {
		return fmt.Errorf("config: %w", errors.Join(errs...))
	}
	return nil
}
