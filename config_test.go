package sms

import (
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/go-hypercube/go-hypercube/config"
)

// settings is an explicit configuration fixture isolated from process environment.
type settings map[string]string

// Lookup preserves the distinction between missing and explicitly empty values.
func (s settings) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

// ReadString returns an explicit setting, or empty when absent.
func (s settings) ReadString(k string) string { return s[k] }

// ReadInt satisfies Config; SMS does not consume integer settings.
func (s settings) ReadInt(string) (int64, error) { return 0, config.ErrMissingKey }

// ReadFloat satisfies Config; SMS does not consume floating-point settings.
func (s settings) ReadFloat(string) (float64, error) { return 0, config.ErrMissingKey }

// smsSettings supplies only SMS-owned configuration keys.
func smsSettings() settings {
	return settings{"SMS_FROM": "Hypercube", "SMS_TWILIO_ACCOUNT_SID": testSID, "SMS_TWILIO_AUTH_TOKEN": "test-secret"}
}

// TestOptionsFromConfig validates explicit settings and shared timeout defaults.
func TestOptionsFromConfig(t *testing.T) {
	for _, timeout := range []string{"", "3s"} {
		c := smsSettings()
		want := 10 * time.Second
		if timeout != "" {
			c["SMS_TIMEOUT"] = timeout
			want = 3 * time.Second
		}
		o, err := OptionsFromConfig(c)
		if err != nil {
			t.Fatal(err)
		}
		transport, ok := o.Transport.(*Twilio)
		if !ok || o.From != "Hypercube" || o.Timeout != want || transport.timeout != want || transport.accountSID != testSID || transport.authToken != "test-secret" {
			t.Fatal("configuration lost")
		}
		if _, err := NewService(o); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"SMS_FROM", "SMS_TWILIO_ACCOUNT_SID", "SMS_TWILIO_AUTH_TOKEN"} {
		for _, missing := range []bool{true, false} {
			c := smsSettings()
			want := config.ErrInvalidValue
			if missing {
				delete(c, key)
				want = config.ErrMissingKey
			} else {
				c[key] = ""
			}
			_, err := OptionsFromConfig(c)
			if !errors.Is(err, ErrInvalidOptions) || !errors.Is(err, want) || !strings.Contains(err.Error(), key) {
				t.Fatal(err)
			}
		}
	}
	for key, values := range map[string][]string{"SMS_FROM": {"private-sender!"}, "SMS_TWILIO_ACCOUNT_SID": {"private-account"}, "SMS_TWILIO_AUTH_TOKEN": {"private secret"}, "SMS_TIMEOUT": {"", "0s", "-1s", "private-duration"}} {
		for _, value := range values {
			c := smsSettings()
			c[key] = value
			_, err := OptionsFromConfig(c)
			if !errors.Is(err, ErrInvalidOptions) || !errors.Is(err, config.ErrInvalidValue) || !strings.Contains(err.Error(), key) {
				t.Fatal(err)
			}
			if value != "" && strings.Contains(err.Error(), value) {
				t.Fatal("configuration error contains private value")
			}
		}
	}
	var nilSettings settings
	for _, c := range []config.Config{nil, nilSettings} {
		if _, err := OptionsFromConfig(c); !errors.Is(err, ErrInvalidOptions) {
			t.Fatal(err)
		}
	}
	legacy := maps.Clone(smsSettings())
	delete(legacy, "SMS_TWILIO_AUTH_TOKEN")
	legacy["AUTH_TWILIO_AUTH_TOKEN"], legacy["TWILIO_AUTH_TOKEN"], legacy["MAIL_FROM"] = "legacy", "legacy", "legacy"
	if _, err := OptionsFromConfig(legacy); !errors.Is(err, config.ErrMissingKey) {
		t.Fatal("non-SMS configuration used")
	}
}
