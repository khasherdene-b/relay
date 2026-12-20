// Command relayctl is Relay's operator tool.
//
//	relayctl migrate up|down|status   schema migrations (run before deploys)
//	relayctl apikey new               generate an API key and its digest
//	relayctl dlq peek [-n 10]         show messages in the dead-letter queue
//	relayctl dlq redrive [-max 100]   move dead-lettered messages back
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

const usage = `usage:
  relayctl migrate up|down|status
  relayctl apikey new
  relayctl dlq peek [-n 10]
  relayctl dlq redrive [-max 100]`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := dispatch(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "relayctl:", err)
		stop()
		os.Exit(1) //nolint:gocritic // stop() already ran
	}
}

func dispatch(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("missing command\n%s", usage)
	}
	switch args[0] + " " + args[1] {
	case "migrate up", "migrate down", "migrate status":
		return migrate(ctx, args[1])
	case "apikey new":
		return newAPIKey(os.Stdout)
	case "dlq peek":
		return dlqPeek(ctx, args[2:])
	case "dlq redrive":
		return dlqRedrive(ctx, args[2:])
	default:
		return fmt.Errorf("unknown command %q\n%s", args[0]+" "+args[1], usage)
	}
}
