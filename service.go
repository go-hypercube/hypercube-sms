package sms

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/go-hypercube/go-hypercube/observe"

	"github.com/go-hypercube/go-hypercube/event"
)

// Options configures synchronous delivery. Injected resources remain caller-owned.
type Options struct {
	// Instrumentation receives value-only operation telemetry; nil disables standalone observation.
	Instrumentation observe.Instrumentation
	// Events publishes safe metadata; plugins inherit their application event scope.
	Events *event.Client
	// CaptureContent explicitly enables bounded mail/SMS content event previews.
	CaptureContent bool
	// Transport submits messages and must support concurrent, cancellable calls.
	Transport Transport
	// From supplies the sender only when Message.From is empty.
	From string
	// Timeout bounds the send. Zero selects ten seconds; negative values fail.
	Timeout time.Duration
}

// Service validates and synchronously submits SMS without owning workers.
type Service struct {
	// options is an immutable snapshot; the transport is borrowed.
	options Options
}

// DefaultOptions supplies a finite timeout. Callers must supply Transport.
func DefaultOptions() Options { return Options{Timeout: 10 * time.Second} }

// NewService validates and snapshots options without sending or opening resources.
// It never closes injected transports, including on application shutdown.
func NewService(o Options) (*Service, error) {
	if nilValue(o.Transport) || o.Timeout < 0 || o.From != "" && !validSender(o.From) {
		return nil, fmt.Errorf("%w: transport, default sender, or timeout", ErrInvalidOptions)
	}
	if o.Timeout == 0 {
		o.Timeout = DefaultOptions().Timeout
	}
	return &Service{options: o}, nil
}

// Send applies defaults to a value copy and delegates once in the calling goroutine.
// An earlier caller deadline wins. The transport must cooperate with cancellation.
func (s *Service) Send(ctx context.Context, m Message) (err error) {
	ctx, telemetryFinish := s.beginTelemetry(ctx, "Send")
	defer telemetryFinish(&err, nil)

	ctx, finish := s.beginSend(ctx, m)
	defer finish(&err)
	ctx, cancel := context.WithTimeout(ctx, s.options.Timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.From == "" {
		m.From = s.options.From
	}
	if err := m.Validate(); err != nil {
		return err
	}
	if err := s.options.Transport.Send(ctx, m); err != nil {
		return fmt.Errorf("sms send: %w", err)
	}
	return nil
}

// nilValue also detects interfaces containing typed nil dependencies.
func nilValue(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}
