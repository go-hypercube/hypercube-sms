package main

import (
	"testing"
	"time"

	"github.com/go-hypercube/go-hypercube/config"
)

// TestExplicitSettings maps example values and rejects malformed durations.
func TestExplicitSettings(t *testing.T) {
	c, err := config.NewEnvConfigFromString("SMS_FROM=Hypercube\nSMS_TWILIO_ACCOUNT_SID=AC00000000000000000000000000000000\nSMS_TWILIO_AUTH_TOKEN=test-secret\nSMS_TIMEOUT=3s")
	if err != nil {
		t.Fatal(err)
	}
	o, err := smsOptions(c)
	if err != nil || o.Timeout != 3*time.Second || o.Transport == nil {
		t.Fatal(o, err)
	}
	c, err = config.NewEnvConfigFromString("SMS_FROM=Hypercube\nSMS_TWILIO_ACCOUNT_SID=AC00000000000000000000000000000000\nSMS_TWILIO_AUTH_TOKEN=test-secret\nSMS_TIMEOUT=3s\nSMS_TIMEOUT=bad")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = smsOptions(c); err == nil {
		t.Fatal("accepted malformed timeout")
	}
}
