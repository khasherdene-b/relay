// Package queuetest provides an in-memory queue.Queue for tests.
package queuetest

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/khasherdene-b/relay/internal/platform/queue"
)

var _ queue.Queue = (*Memory)(nil)

// Memory is an in-process queue. A received message stays in flight until
// Delete; Redeliver puts every in-flight message back, which is what an
// expired visibility timeout does.
type Memory struct {
	mu       sync.Mutex
	next     int
	ready    []entry
	inFlight map[string]entry
	counts   map[string]int

	// FailSend, when set, is returned by the next Send and then cleared.
	FailSend error
	// Sent records every message ever sent, in order.
	Sent []queue.Outgoing
	// Extended records every ExtendVisibility call by receipt handle.
	Extended []string
}

type entry struct {
	id  string
	msg queue.Outgoing
}

// NewMemory returns an empty queue.
func NewMemory() *Memory {
	return &Memory{inFlight: map[string]entry{}, counts: map[string]int{}}
}

// SendBodies is a shorthand for sending messages without attributes.
func (m *Memory) SendBodies(bodies ...string) {
	msgs := make([]queue.Outgoing, len(bodies))
	for i, b := range bodies {
		msgs[i] = queue.Outgoing{Body: b}
	}
	_ = m.Send(context.Background(), msgs)
}

func (m *Memory) Send(_ context.Context, msgs []queue.Outgoing) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.FailSend; err != nil {
		m.FailSend = nil
		return err
	}
	for _, msg := range msgs {
		m.next++
		m.ready = append(m.ready, entry{id: strconv.Itoa(m.next), msg: msg})
		m.Sent = append(m.Sent, msg)
	}
	return nil
}

func (m *Memory) Receive(_ context.Context, n int) ([]queue.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n = min(n, len(m.ready))
	out := make([]queue.Message, 0, n)
	for _, e := range m.ready[:n] {
		m.counts[e.id]++
		m.inFlight[e.id] = e
		out = append(out, queue.Message{
			Body: e.msg.Body, Attributes: e.msg.Attributes,
			ReceiptHandle: e.id, ReceiveCount: m.counts[e.id],
		})
	}
	m.ready = m.ready[n:]
	return out, nil
}

func (m *Memory) Delete(_ context.Context, receiptHandle string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.inFlight, receiptHandle)
	return nil
}

func (m *Memory) ExtendVisibility(_ context.Context, receiptHandle string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Extended = append(m.Extended, receiptHandle)
	return nil
}

func (m *Memory) Depth(context.Context) (queue.Depth, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return queue.Depth{Visible: len(m.ready), InFlight: len(m.inFlight)}, nil
}

// Redeliver makes every undeleted message visible again.
func (m *Memory) Redeliver() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, e := range m.inFlight {
		m.ready = append(m.ready, e)
		delete(m.inFlight, id)
	}
}

// Pending reports messages waiting or in flight.
func (m *Memory) Pending() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.ready) + len(m.inFlight)
}
