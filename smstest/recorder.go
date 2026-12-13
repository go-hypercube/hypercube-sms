// Package smstest provides explicit SMS content retention for application tests.
package smstest

import (
	"context"
	"sync"

	sms "github.com/go-hypercube/hypercube-sms"
)

// Recorder is a concurrency-safe transport retaining independent message values.
// Its zero value works. Unlike production transports, it deliberately retains content.
type Recorder struct {
	// mu guards messages and the append order.
	mu sync.Mutex
	// messages owns successful sends until Reset.
	messages []sms.Message
}

// NewRecorder constructs an empty recorder without background work.
func NewRecorder() *Recorder { return &Recorder{} }

// Send validates and records one message unless the context has been canceled.
func (r *Recorder) Send(ctx context.Context, m sms.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	r.messages = append(r.messages, m)
	return nil
}

// Messages returns an independent slice of immutable message values in recording order.
func (r *Recorder) Messages() []sms.Message {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]sms.Message, len(r.messages))
	copy(result, r.messages)
	return result
}

// Reset releases retained content without changing previously returned snapshots.
func (r *Recorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.messages = nil
}
