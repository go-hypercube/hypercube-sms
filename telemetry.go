package sms

import (
	"context"

	"github.com/go-hypercube/go-hypercube/observe"
)

// beginTelemetry starts an invocation and returns a directly deferred completion callback.
// Only fixed operation names and classifications reach the observer.
func (s *Service) beginTelemetry(ctx context.Context, name string) (context.Context, func(*error, *bool)) {
	ctx, scope := observe.Start(ctx, s.options.Instrumentation, observe.Operation{Component: "sms", Name: name, Kind: observe.KindInternal})
	return ctx, func(result *error, allowed *bool) {
		if value := recover(); value != nil {
			scope.End(observe.Result{Outcome: observe.OutcomeError, ErrorClass: "panic"})
			panic(value)
		}
		outcome, class := observe.OutcomeSuccess, observe.Classify(*result)
		if *result != nil {
			outcome = observe.OutcomeError
		} else if allowed != nil && !*allowed {
			outcome = "rejected"
			class = "rejected"
		}
		scope.End(observe.Result{Outcome: outcome, ErrorClass: class})
	}
}
