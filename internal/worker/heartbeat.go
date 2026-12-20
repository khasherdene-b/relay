package worker

import (
	"context"
	"time"
)

// heartbeat keeps a message hidden while its job runs: every half visibility
// timeout it extends the timeout again. Without it, a job slower than the
// timeout is delivered to a second worker while the first is still on it.
// The ledger would keep the count right, but the work would be done twice.
//
// It returns a stop function that must be called when the job finishes.
func (w *Worker) heartbeat(ctx context.Context, receiptHandle string) (stop func()) {
	if w.visibility <= 0 {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(w.visibility / 2)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := w.queue.ExtendVisibility(ctx, receiptHandle, w.visibility); err != nil && ctx.Err() == nil {
					w.log.WarnContext(ctx, "could not extend visibility", "err", err)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}
