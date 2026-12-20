package httpapi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/khasherdene-b/relay/internal/httpapi"
	"github.com/khasherdene-b/relay/internal/jobs"
)

const testKey = "rk_test_key"

func digest(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// newAPI builds the router around a fake store with permissive defaults;
// change sets only what a test cares about.
func newAPI(change func(*httpapi.Options)) *gin.Engine {
	o := httpapi.Options{
		Store:     &fakeStore{jobs: map[uuid.UUID]jobs.Job{}},
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		RateLimit: 1000, RateBurst: 1000,
	}
	if change != nil {
		change(&o)
	}
	return httpapi.New(o)
}

func do(h http.Handler, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCreateAndRetryWithIdempotencyKey(t *testing.T) {
	h := newAPI(nil)
	key := uuid.NewString()
	body := `{"account":"acct_demo","amount_cents":1250}`

	first := do(h, "POST", "/v1/jobs", body, "Idempotency-Key", key)
	if first.Code != http.StatusAccepted || first.Header().Get("Location") != "/v1/jobs/"+key {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	if retry := do(h, "POST", "/v1/jobs", body, "Idempotency-Key", key); retry.Code != http.StatusOK {
		t.Fatalf("retry: %d, want 200", retry.Code)
	}
	reused := do(h, "POST", "/v1/jobs", `{"account":"acct_demo","amount_cents":99}`, "Idempotency-Key", key)
	if reused.Code != http.StatusConflict {
		t.Fatalf("reused key: %d, want 409", reused.Code)
	}
	var j jobs.Job
	got := do(h, "GET", "/v1/jobs/"+key, "")
	if got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &j) != nil || j.AmountCents != 1250 {
		t.Fatalf("get: %d %s", got.Code, got.Body)
	}
}

func TestErrorResponsesAreProblemJSON(t *testing.T) {
	h := newAPI(nil)
	cases := []struct {
		name, method, path, body string
		headers                  []string
		want                     int
	}{
		{"bad key", "POST", "/v1/jobs", `{"account":"a","amount_cents":1}`, []string{"Idempotency-Key", "nope"}, 400},
		{"bad json", "POST", "/v1/jobs", `{`, nil, 400},
		{"zero amount", "POST", "/v1/jobs", `{"account":"acct_demo","amount_cents":0}`, nil, 422},
		{"fractional amount", "POST", "/v1/jobs", `{"account":"acct_demo","amount_cents":1.5}`, nil, 400},
		{"fault injection off", "POST", "/v1/jobs", `{"account":"acct_demo","amount_cents":1,"simulate_lost_ack":true}`, nil, 422},
		{"bad id", "GET", "/v1/jobs/xyz", "", nil, 400},
		{"missing job", "GET", "/v1/jobs/" + uuid.NewString(), "", nil, 404},
		{"bad limit", "GET", "/v1/jobs?limit=101", "", nil, 400},
		{"unknown route", "GET", "/nope", "", nil, 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(h, c.method, c.path, c.body, c.headers...)
			if rec.Code != c.want {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.want, rec.Body)
			}
			if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") {
				t.Fatalf("content-type %q", rec.Header().Get("Content-Type"))
			}
			var p map[string]any
			if json.Unmarshal(rec.Body.Bytes(), &p) != nil || p["request_id"] == "" {
				t.Fatalf("problem body lacks request_id: %s", rec.Body)
			}
		})
	}
}

func TestFaultInjectionWhenEnabled(t *testing.T) {
	h := newAPI(func(o *httpapi.Options) { o.AllowFaultInjection = true })
	rec := do(h, "POST", "/v1/jobs", `{"account":"acct_demo","amount_cents":1,"simulate_lost_ack":true}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d, want 202", rec.Code)
	}
}

func TestAPIKeyAuth(t *testing.T) {
	h := newAPI(func(o *httpapi.Options) { o.APIKeyHashes = []string{digest(testKey)} })
	missing := do(h, "GET", "/v1/stats", "")
	if missing.Code != http.StatusUnauthorized || missing.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("no key: %d", missing.Code)
	}
	if wrong := do(h, "GET", "/v1/stats", "", "Authorization", "Bearer rk_wrong"); wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key: %d", wrong.Code)
	}
	if ok := do(h, "GET", "/v1/stats", "", "Authorization", "Bearer "+testKey); ok.Code != http.StatusOK {
		t.Fatalf("valid key: %d", ok.Code)
	}
}

func TestRateLimitAnswers429WithRetryAfter(t *testing.T) {
	h := newAPI(func(o *httpapi.Options) { o.RateLimit, o.RateBurst = 1, 2 })
	for i := range 2 {
		if rec := do(h, "GET", "/v1/stats", ""); rec.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
	limited := do(h, "GET", "/v1/stats", "")
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "1" {
		t.Fatalf("third request: %d Retry-After=%q", limited.Code, limited.Header().Get("Retry-After"))
	}
}

func TestConsoleIsOffByDefault(t *testing.T) {
	if rec := do(newAPI(nil), "GET", "/", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("console without RELAY_CONSOLE: %d, want 404", rec.Code)
	}
}

func TestConsoleWhenEnabled(t *testing.T) {
	h := newAPI(func(o *httpapi.Options) { o.Console, o.TraceURL = true, "http://traces/{trace_id}" })
	for _, path := range []string{"/", "/assets/app.js", "/assets/style.css"} {
		if rec := do(h, "GET", path, ""); rec.Code != http.StatusOK {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	if rec := do(h, "HEAD", "/", ""); rec.Code != http.StatusOK || rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("HEAD /: %d", rec.Code)
	}
	cfg := do(h, "GET", "/console/config", "")
	if !strings.Contains(cfg.Body.String(), `"trace_url":"http://traces/{trace_id}"`) {
		t.Fatalf("console config: %s", cfg.Body)
	}
}

func TestReadEndpointsAndRequestID(t *testing.T) {
	h := newAPI(nil)
	for _, path := range []string{"/v1/accounts/acct_demo/total", "/v1/stats", "/v1/jobs?limit=5"} {
		if rec := do(h, "GET", path, ""); rec.Code != http.StatusOK || rec.Header().Get("X-Request-ID") == "" {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	if rec := do(h, "GET", "/v1/stats", "", "X-Request-ID", "req-123"); rec.Header().Get("X-Request-ID") != "req-123" {
		t.Fatal("incoming X-Request-ID was not propagated")
	}
}
