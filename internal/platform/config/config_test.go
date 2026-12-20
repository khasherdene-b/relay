package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/khasherdene-b/relay/internal/platform/config"
)

const digest = "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"

func base(t *testing.T) {
	t.Helper()
	t.Setenv("RELAY_DATABASE_URL", "postgres://placeholder")
	t.Setenv("RELAY_QUEUE_URL", "http://localhost:9324/000000000000/relay-jobs")
}

func TestLoadRequiresDatabase(t *testing.T) {
	t.Setenv("RELAY_DATABASE_URL", "")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "RELAY_DATABASE_URL") {
		t.Fatalf("err = %v, want RELAY_DATABASE_URL named", err)
	}
}

func TestDefaults(t *testing.T) {
	base(t)
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Env != "development" || c.HTTP.Addr != ":8080" || c.HTTP.OpsAddr != ":9090" ||
		c.Worker.Concurrency != 4 || c.Queue.VisibilityTimeout != 30*time.Second ||
		c.HTTP.Console || c.HTTP.AllowFaultInjection || c.ReceiptsEnabled() {
		t.Fatalf("defaults = %+v", c)
	}
	if err := c.RequireQueue(); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsBadValues(t *testing.T) {
	cases := map[string]string{
		"RELAY_ENV":                "staging",
		"RELAY_WAIT_SECONDS":       "30",
		"RELAY_WORKER_CONCURRENCY": "0",
		"RELAY_PUBLISH_INTERVAL":   "soon",
		"RELAY_VISIBILITY_TIMEOUT": "1s",
		"RELAY_API_KEY_HASHES":     "not-a-digest",
		"RELAY_WEBHOOK_URL":        "ftp://example.test/hook",
	}
	for key, value := range cases {
		t.Run(key, func(t *testing.T) {
			base(t)
			t.Setenv("RELAY_WEBHOOK_SECRET", strings.Repeat("s", 32))
			t.Setenv(key, value)
			if _, err := config.Load(); err == nil {
				t.Fatalf("%s=%s: want an error", key, value)
			}
		})
	}
}

func TestWebhookNeedsALongSecret(t *testing.T) {
	base(t)
	t.Setenv("RELAY_WEBHOOK_URL", "http://receiver:8081/webhooks/relay")
	t.Setenv("RELAY_WEBHOOK_SECRET", "short")
	if _, err := config.Load(); err == nil {
		t.Fatal("want an error for a short secret")
	}
}

func TestProductionRefusesUnsafeSettings(t *testing.T) {
	base(t)
	t.Setenv("RELAY_ENV", "production")
	_, err := config.Load()
	if err == nil || !strings.Contains(err.Error(), "RELAY_API_KEY_HASHES") {
		t.Fatalf("err = %v, want API keys required", err)
	}

	t.Setenv("RELAY_API_KEY_HASHES", digest)
	t.Setenv("RELAY_ALLOW_FAULT_INJECTION", "true")
	if _, err := config.Load(); err == nil {
		t.Fatal("production must refuse fault injection")
	}

	t.Setenv("RELAY_ALLOW_FAULT_INJECTION", "false")
	t.Setenv("RELAY_WEBHOOK_URL", "http://receiver/webhooks")
	t.Setenv("RELAY_WEBHOOK_SECRET", strings.Repeat("s", 32))
	if _, err := config.Load(); err == nil {
		t.Fatal("production must require an https webhook URL")
	}

	t.Setenv("RELAY_WEBHOOK_URL", "https://customer.example/webhooks")
	c, err := config.Load()
	if err != nil || !c.IsProduction() {
		t.Fatalf("valid production config: %v", err)
	}
}
