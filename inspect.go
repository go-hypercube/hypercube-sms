package sms

import (
	"context"
	"strconv"

	"github.com/go-hypercube/go-hypercube/inspect"
)

// RegisterInspector installs the typed sms event adapter before application Setup.
// Content requires Options.CaptureContent and inspector Previews.Content explicitly.
func RegisterInspector(i *inspect.Inspector) error {
	return inspect.Register(i, func(_ context.Context, e SendEvent) inspect.Observation {
		return inspect.Observation{ID: e.ID, Category: "sms", Title: "sms send", Status: string(e.Status), Duration: e.Duration, Error: e.Error, Truncated: e.Truncated, Data: map[string]string{"recipients": strconv.Itoa(e.Recipients), "stack": e.Stack, "body": e.Body}}
	})
}
