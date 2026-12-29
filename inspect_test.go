package sms

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/go-hypercube/go-hypercube/app"
	"github.com/go-hypercube/go-hypercube/event"
	"github.com/go-hypercube/go-hypercube/inspect"
)

// TestInspectorSendPreservesOutcomeAndContentPolicy verifies typed SMS capture and redaction.
func TestInspectorSendPreservesOutcomeAndContentPolicy(t *testing.T) {
	i, err := inspect.New(inspect.Options{Redactor: func(_ context.Context, _, s string) (string, error) {
		return strings.ReplaceAll(s, "secret", "[redacted]"), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(&app.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if err := RegisterInspector(i); err != nil {
		t.Fatal(err)
	}
	if err := i.Attach(a); err != nil {
		t.Fatal(err)
	}
	want := errors.New("secret provider error")
	calls := 0
	s, err := NewService(Options{Events: a.Events(), Transport: TransportFunc(func(ctx context.Context, m Message) error {
		calls++
		if event.ActivityFrom(ctx).ID == "" {
			t.Fatal("missing context")
		}
		return want
	})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := event.StartActivity(t.Context())
	m := Message{From: "Example", To: "+12025550100", Body: "secret"}
	if err := s.Send(ctx, m); !errors.Is(err, want) {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	if err := a.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := i.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	p, err := i.Store().List(t.Context(), inspect.Query{Category: "sms", Related: event.ActivityFrom(ctx).RootID})
	if err != nil || len(p.Entries) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	e := p.Entries[0]
	if !e.Failed || e.Incomplete || strings.Contains(e.Error, "secret") || e.Data["body"] != "" || e.Data["html"] != "" {
		t.Fatalf("unsafe observation %+v", e)
	}
}
