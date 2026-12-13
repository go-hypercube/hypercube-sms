package sms

import (
	"fmt"
	"time"

	"github.com/go-hypercube/go-hypercube/config"
)

// OptionsFromConfig reads only SMS_* settings and constructs Twilio without I/O.
// It requires SMS_FROM, SMS_TWILIO_ACCOUNT_SID, and SMS_TWILIO_AUTH_TOKEN.
// SMS_TIMEOUT defaults to ten seconds; a present value must be positive.
// Client injection uses typed TwilioOptions, rather than environment configuration.
func OptionsFromConfig(c config.Config) (Options, error) {
	o := DefaultOptions()
	if nilValue(c) {
		return o, fmt.Errorf("%w: configuration required", ErrInvalidOptions)
	}
	if err := config.Require(c, "SMS_FROM", "SMS_TWILIO_ACCOUNT_SID", "SMS_TWILIO_AUTH_TOKEN"); err != nil {
		return o, fmt.Errorf("%w: %w", ErrInvalidOptions, err)
	}
	for _, item := range []struct {
		key   string
		valid func(string) bool
	}{
		{"SMS_FROM", validSender},
		{"SMS_TWILIO_ACCOUNT_SID", validAccountSID},
		{"SMS_TWILIO_AUTH_TOKEN", validAuthToken},
	} {
		if !item.valid(c.ReadString(item.key)) {
			return o, fmt.Errorf("%w: %s: %w", ErrInvalidOptions, item.key, config.ErrInvalidValue)
		}
	}
	o.From = c.ReadString("SMS_FROM")
	if raw, ok := c.Lookup("SMS_TIMEOUT"); ok {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return o, fmt.Errorf("%w: SMS_TIMEOUT: %w", ErrInvalidOptions, config.ErrInvalidValue)
		}
		o.Timeout = d
	}
	transport, err := NewTwilio(TwilioOptions{AccountSID: c.ReadString("SMS_TWILIO_ACCOUNT_SID"), AuthToken: c.ReadString("SMS_TWILIO_AUTH_TOKEN"), Timeout: o.Timeout})
	if err != nil {
		return o, err
	}
	o.Transport = transport
	return o, nil
}
