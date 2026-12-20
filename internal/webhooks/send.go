package webhooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/khasherdene-b/relay/internal/platform/database/dbgen"
)

// Event is the receipt body.
type Event struct {
	Type        string    `json:"type"` // always "job.completed"
	JobID       uuid.UUID `json:"job_id"`
	Account     string    `json:"account"`
	AmountCents int64     `json:"amount_cents"`
	CompletedAt time.Time `json:"completed_at"`
}

func (d *Dispatcher) post(ctx context.Context, w dbgen.ClaimDueWebhooksRow) error {
	body, err := json.Marshal(Event{
		Type: "job.completed", JobID: w.JobID, Account: w.Account,
		AmountCents: w.AmountCents, CompletedAt: deref(w.ProcessedAt),
	})
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return permanent{fmt.Errorf("request: %w", err)}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(HeaderIdempotency, w.JobID.String())
	req.Header.Set(HeaderAttempt, strconv.Itoa(int(w.Attempts)))
	req.Header.Set(HeaderSignature, Sign(d.cfg.Secret, time.Now(), body))
	if d.cfg.Faults && w.SimulateLostAck {
		req.Header.Set(HeaderTestFault, "lost-response")
	}

	res, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("post: %w", err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode >= 400 && res.StatusCode < 500 &&
		res.StatusCode != http.StatusRequestTimeout && res.StatusCode != http.StatusTooManyRequests:
		return permanent{fmt.Errorf("receiver rejected the receipt: %s", res.Status)}
	default:
		return fmt.Errorf("receiver answered %s", res.Status)
	}
}

// permanent marks an error that retrying cannot fix (a 4xx answer).
type permanent struct{ error }

func (p permanent) Unwrap() error { return p.error }

func isPermanent(err error) bool {
	_, ok := err.(permanent) //nolint:errorlint // only post() creates it, unwrapped
	return ok
}

func deref[T any](p *T) T {
	var zero T
	if p != nil {
		return *p
	}
	return zero
}

func ptr(s string) *string { return &s }
