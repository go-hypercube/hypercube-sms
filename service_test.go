package sms

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// TestServiceDefaultsAndOwnership checks sender selection and exactly one delegation.
func TestServiceDefaultsAndOwnership(t *testing.T) {
	want := errors.New("transport failure")
	calls := 0
	o := Options{From: "Default", Transport: TransportFunc(func(ctx context.Context, m Message) error {
		calls++
		if m.From != "Default" && m.From != "Explicit" {
			t.Error("default sender lost")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("unbounded context")
		}
		return want
	})}
	s, err := NewService(o)
	if err != nil {
		t.Fatal(err)
	}
	o.From = "Changed"
	m := validMessage()
	m.From = ""
	if err := s.Send(t.Context(), m); !errors.Is(err, want) {
		t.Fatal(err)
	}
	if m.From != "" {
		t.Fatal("caller message mutated")
	}
	m.From = "Explicit"
	if err := s.Send(t.Context(), m); !errors.Is(err, want) {
		t.Fatal(err)
	}
	m.From = "bad!"
	if err := s.Send(t.Context(), m); !errors.Is(err, ErrInvalidMessage) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.Send(ctx, m); !errors.Is(err, context.Canceled) || calls != 2 {
		t.Fatalf("invalid/canceled message delegated: calls=%d, err=%v", calls, err)
	}
}

// TestServiceRejectsInvalidOptions includes interfaces containing typed nil values.
func TestServiceRejectsInvalidOptions(t *testing.T) {
	var service *Service
	transport := TransportFunc(func(context.Context, Message) error { return nil })
	for _, o := range []Options{{}, {Transport: service}, {Transport: TransportFunc(nil)}, {Transport: transport, Timeout: -1}, {Transport: transport, From: "bad!"}} {
		if _, err := NewService(o); !errors.Is(err, ErrInvalidOptions) {
			t.Fatal(err)
		}
	}
	s, err := NewService(Options{Transport: transport})
	if err != nil {
		t.Fatal(err)
	}
	m := validMessage()
	m.From = ""
	if err := s.Send(t.Context(), m); !errors.Is(err, ErrInvalidMessage) {
		t.Fatal(err)
	}
}

// TestServiceTimeouts uses virtual time to verify default, explicit, and earlier bounds.
func TestServiceTimeouts(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		timeout, caller, want time.Duration
	}{{"default", 0, 0, 10 * time.Second}, {"explicit", time.Second, 0, time.Second}, {"caller", time.Minute, 2 * time.Second, 2 * time.Second}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, err := NewService(Options{Timeout: tc.timeout, Transport: TransportFunc(func(ctx context.Context, _ Message) error { <-ctx.Done(); return ctx.Err() })})
				if err != nil {
					t.Fatal(err)
				}
				ctx := t.Context()
				if tc.caller != 0 {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, tc.caller)
					defer cancel()
				}
				start := time.Now()
				if err := s.Send(ctx, validMessage()); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != tc.want {
					t.Fatal(err, time.Since(start))
				}
			})
		})
	}
	if DefaultOptions().Timeout != 10*time.Second {
		t.Fatal("unexpected default timeout")
	}
}
