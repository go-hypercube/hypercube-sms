package sms

import (
	"errors"
	"strings"
	"testing"
)

// validMessage supplies complete, synthetic SMS content for protocol tests.
func validMessage() Message {
	return Message{From: "+15550000001", To: "+15550000002", Body: "Hello مرحباً 👋\nline two"}
}

// TestMessageValidation exercises portable addressing and unchanged UTF-8 content.
func TestMessageValidation(t *testing.T) {
	for _, from := range []string{"+12", "+123456789012345", "A", "Hypercube", "My Brand 12"} {
		m := validMessage()
		m.From = from
		if err := m.Validate(); err != nil {
			t.Errorf("valid sender rejected: %v", err)
		}
	}
	for _, body := range []string{" ", "\r\n\t", "مرحبا 👋 e\u0301", strings.Repeat("a", 1700)} {
		m := validMessage()
		m.Body = body
		if err := m.Validate(); err != nil {
			t.Errorf("valid body rejected: %v", err)
		}
	}
	for _, field := range []string{"From", "To", "Body"} {
		values := []string{"", "123456", "+1", "+0123", "+1234567890123456", "+12 34", " +123", "+123\n", "whatsapp:+123"}
		if field == "From" {
			values = append(values, "ABCDEFGHIJKL", "اسم", "Brand!", "\tBrand")
		}
		if field == "To" {
			values = append(values, "Brand", "+123,+456", "１２３")
		}
		if field == "Body" {
			values = []string{"", "a\x00b", "\xff"}
		}
		for _, value := range values {
			m := validMessage()
			switch field {
			case "From":
				m.From = value
			case "To":
				m.To = value
			case "Body":
				m.Body = value
			}
			if err := m.Validate(); !errors.Is(err, ErrInvalidMessage) {
				t.Errorf("invalid %s accepted", field)
			} else if value != "" && strings.Contains(err.Error(), value) {
				t.Errorf("error contains rejected input for %s", field)
			}
		}
	}
}
