// Package receiver is an example of the customer side of Relay's receipts:
// it verifies the signature and processes each Idempotency-Key once. It runs
// as cmd/receiver in the local stack and doubles as reference code.
//
// Its dedupe store is in memory to keep the example short. A real receiver
// stores processed keys in its database, in the same transaction as its own
// effect, exactly as Relay's ledger does.
package receiver

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/khasherdene-b/relay/internal/webhooks"
)

type Receiver struct {
	secret string
	log    *slog.Logger
	// faultDelay > 0 honours HeaderTestFault: the receipt is processed, then
	// the response is held past Relay's timeout, so Relay retries it.
	faultDelay time.Duration

	mu        sync.Mutex
	processed map[string]bool
	stats     Stats
}

type Stats struct {
	Processed  int `json:"processed"`
	Duplicates int `json:"duplicates_ignored"`
	Rejected   int `json:"rejected"`
}

func New(secret string, faultDelay time.Duration, log *slog.Logger) *Receiver {
	return &Receiver{secret: secret, faultDelay: faultDelay, log: log, processed: map[string]bool{}}
}

func (r *Receiver) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhooks/relay", r.receive)
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(r.Stats())
	})
	return mux
}

func (r *Receiver) Stats() Stats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stats
}

func (r *Receiver) receive(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(io.LimitReader(req.Body, 1<<20))
	if err != nil {
		http.Error(w, "unreadable body", http.StatusBadRequest)
		return
	}
	sig := req.Header.Get(webhooks.HeaderSignature)
	if err := webhooks.Verify(r.secret, sig, body, time.Now(), 5*time.Minute); err != nil {
		r.count(func(s *Stats) { s.Rejected++ })
		status := http.StatusUnauthorized
		if errors.Is(err, webhooks.ErrMalformed) {
			status = http.StatusBadRequest
		}
		http.Error(w, err.Error(), status)
		return
	}
	var event webhooks.Event
	if err := json.Unmarshal(body, &event); err != nil {
		http.Error(w, "body is not a receipt", http.StatusBadRequest)
		return
	}

	key := req.Header.Get(webhooks.HeaderIdempotency)
	log := r.log.With("idempotency_key", key, "attempt", req.Header.Get(webhooks.HeaderAttempt))
	if !r.firstTime(key) {
		r.count(func(s *Stats) { s.Duplicates++ })
		log.Info("duplicate receipt ignored")
		w.WriteHeader(http.StatusOK) // success: the sender should stop retrying
		return
	}
	r.count(func(s *Stats) { s.Processed++ })
	log.Info("receipt processed", "account", event.Account, "amount_cents", event.AmountCents)

	if r.faultDelay > 0 && req.Header.Get(webhooks.HeaderTestFault) == "lost-response" &&
		req.Header.Get(webhooks.HeaderAttempt) == "1" {
		log.Warn("simulating a lost response")
		time.Sleep(r.faultDelay)
	}
	w.WriteHeader(http.StatusOK)
}

// firstTime records key and reports whether it was new.
func (r *Receiver) firstTime(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.processed[key] {
		return false
	}
	r.processed[key] = true
	return true
}

func (r *Receiver) count(f func(*Stats)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f(&r.stats)
}
