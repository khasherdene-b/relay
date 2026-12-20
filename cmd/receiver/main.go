// Command receiver is an example customer endpoint for Relay's receipts:
// it verifies signatures and ignores duplicate Idempotency-Keys.
//
//	RELAY_WEBHOOK_SECRET   shared secret (required)
//	RECEIVER_ADDR          listen address, default :8081
//	RECEIVER_FAULT_DELAY   e.g. 3s: honour Relay-Test-Fault (demo only)
package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/khasherdene-b/relay/internal/receiver"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "receiver")
	secret := os.Getenv("RELAY_WEBHOOK_SECRET")
	if len(secret) < 32 {
		log.Error("RELAY_WEBHOOK_SECRET must be at least 32 characters")
		os.Exit(1)
	}
	delay, _ := time.ParseDuration(os.Getenv("RECEIVER_FAULT_DELAY"))
	addr := os.Getenv("RECEIVER_ADDR")
	if addr == "" {
		addr = ":8081"
	}

	srv := &http.Server{
		Addr: addr, Handler: receiver.New(secret, delay, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Info("listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Error("exit", "err", err)
		os.Exit(1)
	}
}
