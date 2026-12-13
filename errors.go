package sms

import (
	"context"
	"errors"
	"fmt"
)

var (
	// ErrInvalidOptions identifies rejected service or transport configuration.
	ErrInvalidOptions = errors.New("sms: invalid options")
	// ErrInvalidMessage identifies invalid addressing or completed content.
	ErrInvalidMessage = errors.New("sms: invalid message")
	// ErrProviderRejected identifies a rejection requiring changed input or configuration.
	ErrProviderRejected = errors.New("sms: provider rejected submission")
	// ErrProviderRetryable identifies transient provider failure, not safe replay.
	// Inspect ErrSubmissionUncertain separately. SMS never automatically retries.
	ErrProviderRetryable = errors.New("sms: retryable provider failure")
	// ErrSubmissionUncertain means acceptance could not be established or excluded.
	// Repeating the submission can create duplicate messages.
	ErrSubmissionUncertain = errors.New("sms: submission outcome uncertain")
)

// ProviderError exposes safe provider metadata and inspectable underlying errors.
// Its printable representation never includes credentials, addressing, bodies,
// provider message text, or underlying errors. Unwrapping is explicit inspection.
type ProviderError struct {
	// Provider is the stable provider name; built-in Twilio uses "twilio".
	Provider string
	// StatusCode is the HTTP response status, or zero when no response was obtained.
	StatusCode int
	// Code is a decoded numeric provider code, or zero when unavailable.
	Code int
	// cause joins classifications, original failures, and applicable context errors.
	cause error
}

// Error formats only provider identity and numeric metadata.
func (e *ProviderError) Error() string {
	if e.StatusCode == 0 {
		return fmt.Sprintf("sms %s: request failed (submission uncertain)", e.Provider)
	}
	return fmt.Sprintf("sms %s: status %d, code %d", e.Provider, e.StatusCode, e.Code)
}

// Unwrap preserves classification sentinels and original errors for errors.Is/As.
func (e *ProviderError) Unwrap() error { return e.cause }

// twilioError separates transient provider health from submission uncertainty.
func twilioError(ctx context.Context, status, code int, cause error) error {
	var classification error
	switch {
	case status == 0:
		classification = ErrSubmissionUncertain
	case status == 429:
		classification = ErrProviderRetryable
	case status == 408 || status >= 500 && status <= 599:
		classification = errors.Join(ErrProviderRetryable, ErrSubmissionUncertain)
	default:
		classification = ErrProviderRejected
	}
	return &ProviderError{Provider: "twilio", StatusCode: status, Code: code, cause: errors.Join(classification, cause, ctx.Err())}
}
