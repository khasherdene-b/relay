package opsserver

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// Check backs each binary's -healthcheck flag. The runtime image is
// distroless (no shell, no curl), so the binary probes its own ops port.
// It GETs http://127.0.0.1<addr><path> and returns nil on a 2xx answer.
func Check(addr, path string) error {
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+path, http.NoBody) //nolint:gosec // G704: loopback probe of our own ops port
	if err != nil {
		return fmt.Errorf("probe: %w", err)
	}
	res, err := http.DefaultClient.Do(req) //nolint:gosec // G704: see above
	if err != nil {
		return fmt.Errorf("probe: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("probe: %s answered %d", path, res.StatusCode)
	}
	return nil
}

// Healthcheck probes /livez on the ops address in envVar (or fallback) and
// returns a process exit code: 0 healthy, 1 not.
func Healthcheck(envVar, fallback string) int {
	addr := os.Getenv(envVar)
	if addr == "" {
		addr = fallback
	}
	if err := Check(addr, "/livez"); err != nil {
		return 1
	}
	return 0
}
