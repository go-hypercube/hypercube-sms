package sms_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/go-hypercube/go-hypercube/app"
	"github.com/go-hypercube/go-hypercube/config"
	"github.com/go-hypercube/go-hypercube/database"
	"github.com/go-hypercube/go-hypercube/plugin"
	memorycache "github.com/go-hypercube/hypercube-cache-memory"
	memoryqueue "github.com/go-hypercube/hypercube-queue-memory"
	sms "github.com/go-hypercube/hypercube-sms"
	"github.com/go-hypercube/hypercube-sms/smstest"
	_ "github.com/mattn/go-sqlite3"
)

// ownedTransport detects accidental closure of a caller-owned resource.
type ownedTransport struct {
	*smstest.Recorder
	closed bool
}

// Close records ownership violations during application shutdown.
func (o *ownedTransport) Close() error { o.closed = true; return nil }

// TestPluginBindingsAndOwnership exercises a real host lifecycle without migrations.
func TestPluginBindingsAndOwnership(t *testing.T) {
	cfg, err := config.NewEnvConfigFromString("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	a, err := app.New(&app.Options{Config: cfg, Database: db, DatabaseDialect: database.SQLite, Cache: memorycache.New(), Queue: memoryqueue.New(), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := a.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	transport := &ownedTransport{Recorder: smstest.NewRecorder()}
	p, err := sms.New(sms.Options{Transport: transport, From: "Hypercube"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "sms" || p.Version() != "v0.1.0" || len(p.Dependencies()) != 0 {
		t.Fatal("unexpected plugin identity")
	}
	if err := a.UsePlugin(p); err != nil {
		t.Fatal(err)
	}
	if err := a.Setup(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.Boot(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(transport.Messages()) != 0 {
		t.Fatal("lifecycle submitted a message")
	}
	s := app.Resolve[*sms.Service](a)
	resolved := app.Resolve[sms.Transport](a)
	if resolved != s {
		t.Fatal("binding bypasses service")
	}
	if err := resolved.Send(t.Context(), sms.Message{To: "+15550000002", Body: "already authored"}); err != nil {
		t.Fatal(err)
	}
	if got := transport.Messages(); len(got) != 1 || got[0].From != "Hypercube" {
		t.Fatal("service defaults bypassed")
	}
	if err := a.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if transport.closed {
		t.Fatal("injected transport closed")
	}
}

// TestPluginPreconditions checks construction and cancellation without a host lifecycle.
func TestPluginPreconditions(t *testing.T) {
	if _, err := sms.New(sms.Options{}); !errors.Is(err, sms.ErrInvalidOptions) {
		t.Fatal(err)
	}
	p, err := sms.New(sms.Options{Transport: smstest.NewRecorder()})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Boot(t.Context(), plugin.NewAppForPlugin(&plugin.Options{})); !errors.Is(err, sms.ErrInvalidOptions) {
		t.Fatal(err)
	}
	if _, err := p.Register(t.Context(), nil); !errors.Is(err, sms.ErrInvalidOptions) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.Register(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := p.Boot(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
