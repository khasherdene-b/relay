package receiver_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khasherdene-b/relay/internal/receiver"
	"github.com/khasherdene-b/relay/internal/webhooks"
)

const secret = "0123456789abcdef0123456789abcdef"

func post(h http.Handler, body, signature, key string) int {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/relay", strings.NewReader(body))
	req.Header.Set(webhooks.HeaderSignature, signature)
	req.Header.Set(webhooks.HeaderIdempotency, key)
	req.Header.Set(webhooks.HeaderAttempt, "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestProcessesEachKeyOnceAndRejectsForgeries(t *testing.T) {
	r := receiver.New(secret, 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h := r.Handler()
	body := `{"type":"job.completed","job_id":"7d75c829-3afd-48be-b11f-812df3d277e8","account":"acct_demo","amount_cents":1250}`
	sig := webhooks.Sign(secret, time.Now(), []byte(body))

	if code := post(h, body, sig, "key-1"); code != http.StatusOK {
		t.Fatalf("first: %d", code)
	}
	if code := post(h, body, sig, "key-1"); code != http.StatusOK {
		t.Fatalf("duplicate must still answer 200 so the sender stops: %d", code)
	}
	if code := post(h, body, webhooks.Sign("wrong-secret-wrong-secret-wrong!!", time.Now(), []byte(body)), "key-2"); code != http.StatusUnauthorized {
		t.Fatalf("forged: %d, want 401", code)
	}
	if code := post(h, body, "garbage", "key-3"); code != http.StatusBadRequest {
		t.Fatalf("malformed: %d, want 400", code)
	}
	if s := r.Stats(); s.Processed != 1 || s.Duplicates != 1 || s.Rejected != 2 {
		t.Fatalf("stats = %+v, want 1 processed, 1 duplicate, 2 rejected", s)
	}
}
