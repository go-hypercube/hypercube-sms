package sms

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Message is completed SMS content for one recipient. Strings are immutable;
// Send never normalizes addressing, transforms content, or changes the caller's value.
type Message struct {
	// From is an E.164 phone number or a portable alphanumeric sender ID.
	// Service supplies its default only when this field is empty.
	From string
	// To is exactly one E.164 phone number, including its leading plus sign.
	To string
	// Body is nonempty UTF-8 text without NUL. Whitespace is preserved.
	Body string
}

// Transport synchronously submits completed messages. Implementations must be
// concurrency safe, honor cancellation, and neither mutate nor retain production
// content after returning. They must not automatically retry submissions.
type Transport interface {
	// Send submits one message. Success acknowledges submission, not delivery.
	// A failure may leave acceptance uncertain; inspect the returned error.
	Send(context.Context, Message) error
}

// TransportFunc adapts a concurrency-safe, context-aware function to Transport.
type TransportFunc func(context.Context, Message) error

// Send invokes the function synchronously without adding retries or workers.
func (f TransportFunc) Send(ctx context.Context, m Message) error { return f(ctx, m) }

// Validate checks a complete message without applying defaults or changing input.
// Phone syntax does not establish number existence or provider eligibility.
func (m Message) Validate() error {
	if !validSender(m.From) {
		return fmt.Errorf("%w: From", ErrInvalidMessage)
	}
	if !validPhone(m.To) {
		return fmt.Errorf("%w: To", ErrInvalidMessage)
	}
	if m.Body == "" || !utf8.ValidString(m.Body) || strings.ContainsRune(m.Body, 0) {
		return fmt.Errorf("%w: Body", ErrInvalidMessage)
	}
	return nil
}

// validPhone checks conservative E.164 syntax with two through fifteen digits.
func validPhone(value string) bool {
	if len(value) < 3 || len(value) > 16 || value[0] != '+' || value[1] < '1' || value[1] > '9' {
		return false
	}
	for i := 2; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

// validSender accepts E.164 or one through eleven ASCII letters, digits, and
// spaces with at least one letter. Numeric short codes are deliberately excluded.
func validSender(value string) bool {
	if validPhone(value) {
		return true
	}
	if value == "" || len(value) > 11 {
		return false
	}
	letter := false
	for _, c := range value {
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			letter = true
		case c >= '0' && c <= '9' || c == ' ':
		default:
			return false
		}
	}
	return letter
}
