package sms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TwilioOptions configures authenticated SMS submission without connecting.
type TwilioOptions struct {
	// AccountSID is an AC-prefixed account SID containing 32 hexadecimal digits.
	AccountSID string
	// AuthToken is the nonempty ASCII authentication secret, without whitespace.
	AuthToken string
	// Client optionally supplies HTTP settings. Its client fields are snapshotted,
	// while its concurrency-safe RoundTripper is borrowed. Cookies and redirects
	// are disabled on the copy. The RoundTripper must honor context cancellation,
	// including body reads, and must not retry submissions.
	Client *http.Client
	// Timeout bounds direct sends; zero selects ten seconds, negative values fail.
	Timeout time.Duration
}

// Twilio submits completed SMS through the Twilio Messages API. It is concurrency
// safe and does not retain message content. Shared HTTP pools remain caller-owned.
type Twilio struct {
	// accountSID and authToken are private immutable credential snapshots.
	accountSID, authToken string
	// timeout bounds the entire call, even if the injected client has no timeout.
	timeout time.Duration
	// client is a private copy with a borrowed HTTP transport and no redirects/cookies.
	client http.Client
}

// NewTwilio validates and snapshots settings without sending any network requests.
// It never closes injected resources or their idle connection pools.
func NewTwilio(o TwilioOptions) (*Twilio, error) {
	if !validAccountSID(o.AccountSID) || !validAuthToken(o.AuthToken) || o.Timeout < 0 {
		return nil, fmt.Errorf("%w: Twilio account SID, auth token, or timeout", ErrInvalidOptions)
	}
	if o.Timeout == 0 {
		o.Timeout = DefaultOptions().Timeout
	}
	client := http.Client{}
	if o.Client != nil {
		client = *o.Client
	}
	if client.Transport == nil {
		client.Transport = http.DefaultTransport
	}
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Twilio{accountSID: o.AccountSID, authToken: o.AuthToken, timeout: o.Timeout, client: client}, nil
}

// Send validates and submits once. Any 2xx response acknowledges submission;
// delivery tracking is outside SMS. Error outcomes must never trigger blind replay.
func (t *Twilio) Send(ctx context.Context, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.Validate(); err != nil {
		return err
	}
	form := url.Values{"To": {m.To}, "From": {m.From}, "Body": {m.Body}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.twilio.com/2010-04-01/Accounts/"+t.accountSID+"/Messages.json", strings.NewReader(form.Encode()))
	if err != nil {
		return twilioError(ctx, 0, 0, err)
	}
	// No body replay, redirect submission, or idempotency-based retry mechanism.
	request.GetBody = nil
	request.SetBasicAuth(t.accountSID, t.authToken)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := t.client.Do(request)
	if err != nil {
		return twilioError(ctx, 0, 0, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return nil
	}
	data, readErr := io.ReadAll(io.LimitReader(response.Body, 4096))
	var payload struct {
		Code int `json:"code"`
	}
	decodeErr := json.Unmarshal(data, &payload)
	if decodeErr != nil {
		payload.Code = 0
	}
	return twilioError(ctx, response.StatusCode, payload.Code, errors.Join(readErr, decodeErr))
}

// validAccountSID checks the path-safe Twilio account identifier format.
func validAccountSID(value string) bool {
	if len(value) != 34 || !strings.HasPrefix(value, "AC") {
		return false
	}
	for _, c := range value[2:] {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// validAuthToken accepts printable ASCII secrets without imposing a token length.
func validAuthToken(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		if value[i] <= 32 || value[i] >= 127 {
			return false
		}
	}
	return true
}
