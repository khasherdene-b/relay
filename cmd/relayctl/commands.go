package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/khasherdene-b/relay/internal/platform/database"
	"github.com/khasherdene-b/relay/internal/platform/queue"
)

func migrate(ctx context.Context, direction string) error {
	pool, err := database.Open(ctx, os.Getenv("RELAY_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	provider, closeDB, err := database.NewMigrator(pool)
	if err != nil {
		return err
	}
	defer closeDB()

	switch direction {
	case "up":
		results, err := provider.Up(ctx)
		for _, r := range results {
			fmt.Printf("applied %s (%s)\n", r.Source.Path, r.Duration.Round(1e6))
		}
		if err == nil && len(results) == 0 {
			fmt.Println("already up to date")
		}
		return err //nolint:wrapcheck // goose errors name the migration
	case "down":
		r, err := provider.Down(ctx)
		if r != nil {
			fmt.Printf("rolled back %s\n", r.Source.Path)
		}
		return err //nolint:wrapcheck
	default:
		statuses, err := provider.Status(ctx)
		for _, s := range statuses {
			fmt.Printf("%-10s %s\n", s.State, s.Source.Path)
		}
		return err //nolint:wrapcheck
	}
}

// newAPIKey prints a random key for the client and its SHA-256 digest for
// RELAY_API_KEY_HASHES. Only the digest is stored on the server.
func newAPIKey(w io.Writer) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Errorf("random: %w", err)
	}
	key := "rk_" + hex.EncodeToString(raw)
	sum := sha256.Sum256([]byte(key))
	_, err := fmt.Fprintf(w, "key (give to the client, shown once): %s\ndigest (add to RELAY_API_KEY_HASHES): %s\n",
		key, hex.EncodeToString(sum[:]))
	return err //nolint:wrapcheck
}

func dlqPeek(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dlq peek", flag.ContinueOnError)
	n := fs.Int("n", 10, "messages to show")
	if err := fs.Parse(args); err != nil {
		return err //nolint:wrapcheck
	}
	dlq, _, err := queues(ctx)
	if err != nil {
		return err
	}
	msgs, err := dlq.Receive(ctx, *n)
	if err != nil {
		return err
	}
	for _, m := range msgs {
		fmt.Printf("receives=%d body=%s\n", m.ReceiveCount, m.Body)
		// Release it at once (visibility 0) so a redrive can pick it up.
		if err := dlq.ExtendVisibility(ctx, m.ReceiptHandle, 0); err != nil {
			return err
		}
	}
	fmt.Printf("%d message(s) shown\n", len(msgs))
	return nil
}

// dlqRedrive moves messages back to the job queue: send first, then delete,
// so a crash in between duplicates a message rather than losing it.
func dlqRedrive(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dlq redrive", flag.ContinueOnError)
	limit := fs.Int("max", 100, "most messages to move")
	if err := fs.Parse(args); err != nil {
		return err //nolint:wrapcheck
	}
	dlq, jobs, err := queues(ctx)
	if err != nil {
		return err
	}
	moved := 0
	for moved < *limit {
		msgs, err := dlq.Receive(ctx, min(10, *limit-moved))
		if err != nil {
			return err
		}
		if len(msgs) == 0 {
			break
		}
		for _, m := range msgs {
			if err := jobs.Send(ctx, []queue.Outgoing{{Body: m.Body, Attributes: m.Attributes}}); err != nil {
				return err
			}
			if err := dlq.Delete(ctx, m.ReceiptHandle); err != nil {
				return err
			}
			moved++
		}
	}
	fmt.Printf("moved %d message(s) back to the job queue\n", moved)
	return nil
}

func queues(ctx context.Context) (dlq, jobs *queue.SQS, err error) {
	cfg, err := queue.LoadAWSConfig(ctx)
	if err != nil {
		return nil, nil, err
	}
	if dlq, err = queue.NewSQS(cfg, os.Getenv("RELAY_DLQ_URL"), 1); err != nil {
		return nil, nil, fmt.Errorf("RELAY_DLQ_URL: %w", err)
	}
	if jobs, err = queue.NewSQS(cfg, os.Getenv("RELAY_QUEUE_URL"), 0); err != nil {
		return nil, nil, fmt.Errorf("RELAY_QUEUE_URL: %w", err)
	}
	return dlq, jobs, nil
}
