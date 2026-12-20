// Package webhooks sends a signed receipt to the customer's endpoint once a
// job has counted, and verifies such receipts on the receiving side.
//
// Delivery is at-least-once: a receipt whose response is lost is sent again.
// Every attempt carries the same Idempotency-Key (the job ID), and the
// receiver must ignore keys it has already processed. That is the
// "external action needs its own safeguard" half of Relay.
package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Header names sent with every receipt.
const (
	HeaderSignature   = "Relay-Signature" // t=<unix seconds>,v1=<hex HMAC-SHA256>
	HeaderIdempotency = "Idempotency-Key" // the job ID, identical on every attempt
	HeaderAttempt     = "Relay-Attempt"
	// HeaderTestFault asks a test receiver to simulate a lost response.
	// Sent only for jobs created with fault injection enabled.
	HeaderTestFault = "Relay-Test-Fault"
)

var (
	ErrBadSignature = errors.New("webhook signature does not match")
	ErrStale        = errors.New("webhook timestamp outside tolerance")
	ErrMalformed    = errors.New("webhook signature header malformed")
)

// Sign returns the signature header for body at time t. The timestamp is
// part of the signed payload, so a captured request cannot be replayed later.
func Sign(secret string, t time.Time, body []byte) string {
	ts := strconv.FormatInt(t.Unix(), 10)
	return "t=" + ts + ",v1=" + mac(secret, ts, body)
}

// Verify checks a signature header against body, rejecting timestamps more
// than tolerance away from now.
func Verify(secret, header string, body []byte, now time.Time, tolerance time.Duration) error {
	var ts, sig string
	for part := range strings.SplitSeq(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			sig = v
		}
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || sig == "" {
		return ErrMalformed
	}
	if age := now.Sub(time.Unix(unix, 0)); age > tolerance || age < -tolerance {
		return fmt.Errorf("%w: %s", ErrStale, age.Round(time.Second))
	}
	if !hmac.Equal([]byte(sig), []byte(mac(secret, ts, body))) {
		return ErrBadSignature
	}
	return nil
}

func mac(secret, ts string, body []byte) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(ts))
	h.Write([]byte("."))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}
