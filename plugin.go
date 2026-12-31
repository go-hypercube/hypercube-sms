package sms

import (
	"context"
	"fmt"

	"github.com/go-hypercube/go-hypercube/plugin"
)

// Plugin optionally registers SMS with one application lifecycle. Injected
// resources are borrowed; registration and boot create no connections or workers.
type Plugin struct {
	// options is a validated snapshot retained before registration.
	options Options
	// service is initialized during registration and bound under both service types.
	service *Service
}

// Compile-time assertions keep the replaceable transport and plugin contracts aligned.
var (
	_ plugin.Plugin = (*Plugin)(nil)
	_ Transport     = (*Service)(nil)
	_ Transport     = (*Twilio)(nil)
	_ Transport     = TransportFunc(nil)
)

// New validates options without sending and constructs an optional SMS plugin.
func New(o Options) (*Plugin, error) {
	s, err := NewService(o)
	if err != nil {
		return nil, err
	}
	return &Plugin{options: s.options}, nil
}

// Name returns the plugin namespace.
func (*Plugin) Name() string { return "sms" }

// Version returns the plugin API version.
func (*Plugin) Version() string { return "v0.1.0" }

// Dependencies is empty; SMS requires no other installed plugins.
func (*Plugin) Dependencies() []plugin.DependencyDesc { return nil }

// Register binds both *Service and Transport to the validating, bounded service.
func (p *Plugin) Register(ctx context.Context, a *plugin.App) (*plugin.Registration, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a == nil {
		return nil, fmt.Errorf("%w: plugin application required", ErrInvalidOptions)
	}
	options := p.options
	if options.Instrumentation == nil {
		options.Instrumentation = a.Instrumentation()
	}
	options.Events = a.Events
	s, err := NewService(options)
	if err != nil {
		return nil, err
	}
	p.service = s
	plugin.Bind[*Service](*a, s)
	plugin.Bind[Transport](*a, s)
	return &plugin.Registration{}, nil
}

// Boot checks cancellation and registration without acquiring resources.
func (p *Plugin) Boot(ctx context.Context, _ *plugin.App) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.service == nil {
		return fmt.Errorf("%w: register before boot", ErrInvalidOptions)
	}
	return nil
}
