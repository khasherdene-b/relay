// Package queue is the slice of a message queue Relay needs: at-least-once
// delivery with a receive count, string attributes, visibility control and
// explicit deletion. SQS implements it; queuetest.Memory fakes it in tests.
package queue

import (
	"context"
	"time"
)

// Outgoing is a message to send. Attributes carry metadata such as the W3C
// traceparent, outside the body.
type Outgoing struct {
	Body       string
	Attributes map[string]string
}

// Message is one delivery of a queued body. The same body can be delivered
// more than once; ReceiveCount says how many times it has been handed out.
type Message struct {
	Body          string
	Attributes    map[string]string
	ReceiptHandle string
	ReceiveCount  int
}

// Depth is the approximate number of messages in a queue.
type Depth struct {
	Visible  int // waiting to be received
	InFlight int // received, not yet deleted
}

type Queue interface {
	Send(ctx context.Context, msgs []Outgoing) error
	// Receive waits up to the long-poll time and returns up to n messages.
	Receive(ctx context.Context, n int) ([]Message, error)
	// Delete acknowledges a delivery. A message that is not deleted becomes
	// visible again after the visibility timeout and is delivered again.
	Delete(ctx context.Context, receiptHandle string) error
	// ExtendVisibility keeps a message hidden for d from now, so a slow
	// handler is not raced by a second delivery.
	ExtendVisibility(ctx context.Context, receiptHandle string, d time.Duration) error
	Depth(ctx context.Context) (Depth, error)
}
