package webhooks_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/khasherdene-b/relay/internal/webhooks"
)

const secret = "0123456789abcdef0123456789abcdef"

func TestSignAndVerify(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	body := []byte(`{"type":"job.completed"}`)
	header := webhooks.Sign(secret, now, body)

	if err := webhooks.Verify(secret, header, body, now.Add(time.Minute), 5*time.Minute); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	cases := map[string]struct {
		secret, header string
		body           []byte
		now            time.Time
		want           error
	}{
		"tampered body": {secret, header, []byte(`{"type":"job.refunded"}`), now, webhooks.ErrBadSignature},
		"wrong secret":  {strings.Repeat("x", 32), header, body, now, webhooks.ErrBadSignature},
		"replayed late": {secret, header, body, now.Add(time.Hour), webhooks.ErrStale},
		"malformed":     {secret, "v1=abc", body, now, webhooks.ErrMalformed},
		"empty":         {secret, "", body, now, webhooks.ErrMalformed},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if err := webhooks.Verify(c.secret, c.header, c.body, c.now, 5*time.Minute); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestBackoffGrowsAndIsCapped(t *testing.T) {
	for attempt, want := range map[int]time.Duration{1: 2 * time.Second, 3: 8 * time.Second, 20: 5 * time.Minute} {
		got := webhooks.Backoff(attempt)
		lo, hi := time.Duration(float64(want)*0.79), time.Duration(float64(want)*1.21)
		if got < lo || got > hi {
			t.Errorf("Backoff(%d) = %s, want %s ±20%%", attempt, got, want)
		}
	}
}
