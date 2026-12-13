package smstest_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	sms "github.com/go-hypercube/hypercube-sms"
	"github.com/go-hypercube/hypercube-sms/smstest"
)

// TestRecorderIndependence verifies value ownership, validation, and reset snapshots.
func TestRecorderIndependence(t *testing.T) {
	var r smstest.Recorder
	m := sms.Message{From: "Brand", To: "+15550000002", Body: "original"}
	if err := r.Send(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	m.Body = "changed"
	first := r.Messages()
	first[0].Body = "snapshot changed"
	if r.Messages()[0].Body != "original" {
		t.Fatal("recorder data shared")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Send(ctx, m); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := r.Send(t.Context(), sms.Message{}); !errors.Is(err, sms.ErrInvalidMessage) {
		t.Fatal(err)
	}
	if len(r.Messages()) != 1 {
		t.Fatal("failed send recorded")
	}
	r.Reset()
	if len(r.Messages()) != 0 || first[0].Body != "snapshot changed" {
		t.Fatal("reset changed external snapshot")
	}
}

// TestRecorderConcurrentOperations exercises each mutex-protected operation.
func TestRecorderConcurrentOperations(t *testing.T) {
	r := smstest.NewRecorder()
	m := sms.Message{From: "Brand", To: "+15550000002", Body: "test"}
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			if err := r.Send(t.Context(), m); err != nil {
				t.Error(err)
			}
			_ = r.Messages()
		})
	}
	wg.Wait()
	if len(r.Messages()) != 32 {
		t.Fatal("concurrent sends lost")
	}
	for range 16 {
		wg.Go(func() { r.Reset(); _ = r.Messages(); _ = r.Send(t.Context(), m) })
	}
	wg.Wait()
}
