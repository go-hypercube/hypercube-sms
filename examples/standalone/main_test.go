package main

import (
	"context"
	"errors"
	"testing"

	"github.com/go-hypercube/go-hypercube/config"
	sms "github.com/go-hypercube/hypercube-sms"
)

// TestStandaloneRecordsWithoutProvider proves default execution ignores provider settings.
func TestStandaloneRecordsWithoutProvider(t *testing.T) {
	t.Setenv("SMS_FROM", "bad!")
	t.Setenv("SMS_TWILIO_ACCOUNT_SID", "bad")
	if err := run(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := run(ctx, false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// TestStandaloneSendRequiresExplicitDestination exercises live-mode preflight only.
func TestStandaloneSendRequiresExplicitDestination(t *testing.T) {
	t.Setenv("SMS_FROM", "Hypercube")
	t.Setenv("SMS_TWILIO_ACCOUNT_SID", "AC00000000000000000000000000000000")
	t.Setenv("SMS_TWILIO_AUTH_TOKEN", "test-secret")
	t.Setenv("SMS_TIMEOUT", "1s")
	t.Setenv("SMS_TO", "")
	if err := run(t.Context(), true); !errors.Is(err, config.ErrInvalidValue) {
		t.Fatal(err)
	}
	t.Setenv("SMS_TO", "invalid-destination")
	if err := run(t.Context(), true); !errors.Is(err, sms.ErrInvalidMessage) {
		t.Fatal(err)
	}
}
