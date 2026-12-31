package sms

import (
	"context"
	"sync"
	"testing"

	"github.com/go-hypercube/go-hypercube/observe"
)

// telemetryKey isolates test span metadata from application values.
type (
	telemetryKey struct{}
	// telemetryRecord retains only the public scalar operation and result.
	telemetryRecord struct {
		operation observe.Operation
		result    observe.Result
	}
	// telemetryRecorder is a synchronous concurrent-safe instrumentation fixture.
	telemetryRecorder struct {
		mu      sync.Mutex
		records []telemetryRecord
	}
	// telemetryScope associates a terminal result with its starting operation.
	telemetryScope struct {
		recorder  *telemetryRecorder
		operation observe.Operation
	}
)

// Start returns a descendant context carrying observable span metadata.
func (r *telemetryRecorder) Start(ctx context.Context, op observe.Operation) (context.Context, observe.Scope) {
	return context.WithValue(ctx, telemetryKey{}, op.Name), &telemetryScope{r, op}
}

// Inject supplies a fixed trace context without application data.
func (*telemetryRecorder) Inject(_ context.Context, carrier map[string]string) {
	carrier["traceparent"] = "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01"
}

// Extract marks incoming propagated context for handler assertions.
func (*telemetryRecorder) Extract(ctx context.Context, carrier map[string]string) context.Context {
	return context.WithValue(ctx, telemetryKey{}, carrier["traceparent"])
}

// Event deliberately ignores intermediate metadata in this fixture.
func (*telemetryScope) Event(observe.Stage) {}

// End appends one detached terminal result.
func (s *telemetryScope) End(result observe.Result) {
	s.recorder.mu.Lock()
	defer s.recorder.mu.Unlock()
	s.recorder.records = append(s.recorder.records, telemetryRecord{s.operation, result})
}

// assertOutcome finds a terminal scope and validates fixed classifications.
func (r *telemetryRecorder) assertOutcome(t *testing.T, name, outcome string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, record := range r.records {
		if record.operation.Name == name && record.result.Outcome == outcome {
			return
		}
	}
	t.Fatalf("missing %s/%s in %+v", name, outcome, r.records)
}

// TestTelemetrySMSContext verifies nested transport work receives the started scope.
func TestTelemetrySMSContext(t *testing.T) {
	r := &telemetryRecorder{}
	s, err := NewService(Options{Instrumentation: r, Transport: TransportFunc(func(ctx context.Context, _ Message) error {
		if ctx.Value(telemetryKey{}) != "Send" {
			t.Error("transport lost span context")
		}
		return nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Send(t.Context(), validMessage()); err != nil {
		t.Fatal(err)
	}
	r.assertOutcome(t, "Send", "success")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = s.Send(ctx, validMessage()); err != context.Canceled {
		t.Fatal(err)
	}
	r.assertOutcome(t, "Send", "error")
}
