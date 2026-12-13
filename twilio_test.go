package sms

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// testSID is a synthetic account identifier, never a credential.
const testSID = "AC00000000000000000000000000000000"

// roundTripFunc supplies deterministic HTTP failures and ownership probes.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip invokes the test function.
func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// localClient forwards the fixed API endpoint to a local protocol-test server.
func localClient(t *testing.T, handler http.HandlerFunc) (*http.Client, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	base := server.Client().Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "api.twilio.com" || r.GetBody != nil {
			t.Error("API endpoint or replay policy changed")
		}
		copy := r.Clone(r.Context())
		copy.URL.Scheme, copy.URL.Host, copy.Host = target.Scheme, target.Host, target.Host
		return base.RoundTrip(copy)
	})}
	return client, server
}

// twilioForTest constructs a validated transport with synthetic credentials.
func twilioForTest(t *testing.T, client *http.Client, timeout time.Duration) *Twilio {
	t.Helper()
	transport, err := NewTwilio(TwilioOptions{AccountSID: testSID, AuthToken: "test-secret", Client: client, Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	return transport
}

// TestTwilioRequest exercises real form encoding through a local HTTP server.
func TestTwilioRequest(t *testing.T) {
	var calls atomic.Int32
	m := validMessage()
	m.From = "My Brand"
	m.Body += " & a=b + café e\u0301 " + strings.Repeat("x", 1700)
	client, _ := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/2010-04-01/Accounts/"+testSID+"/Messages.json" || r.URL.RawQuery != "" {
			t.Error("unexpected method or path")
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != testSID || pass != "test-secret" {
			t.Error("unexpected authentication")
		}
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Error("unexpected encoding")
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if len(r.PostForm) != 3 || r.PostForm.Get("From") != m.From || r.PostForm.Get("To") != m.To || r.PostForm.Get("Body") != m.Body {
			t.Error("form changed completed message")
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "not JSON")
	})
	transport := twilioForTest(t, client, 0)
	if calls.Load() != 0 {
		t.Fatal("constructor sent a request")
	}
	if err := transport.Send(t.Context(), m); err != nil || calls.Load() != 1 {
		t.Fatal(err, calls.Load())
	}
}

// TestTwilioConcurrentSends exercises shared immutable service and HTTP settings.
func TestTwilioConcurrentSends(t *testing.T) {
	var calls atomic.Int32
	client, _ := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.PostForm.Get("From") != "Hypercube" || r.PostForm.Get("Body") != "مرحبا 👋" {
			t.Error("concurrent message changed")
		}
		calls.Add(1)
		w.WriteHeader(http.StatusCreated)
	})
	service, err := NewService(Options{From: "Hypercube", Transport: twilioForTest(t, client, 0)})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if err := service.Send(t.Context(), Message{To: "+15550000002", Body: "مرحبا 👋"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 16 {
		t.Fatal("concurrent submissions lost or retried")
	}
}

// TestTwilioLostAcknowledgment proves a consumed request is not replayed on EOF.
func TestTwilioLostAcknowledgment(t *testing.T) {
	var calls atomic.Int32
	client, _ := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		calls.Add(1)
		connection, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = connection.Close()
	})
	err := twilioForTest(t, client, 0).Send(t.Context(), validMessage())
	var urlError *url.Error
	if !errors.Is(err, ErrSubmissionUncertain) || !errors.As(err, &urlError) || calls.Load() != 1 {
		t.Fatal("lost acknowledgment retried or cause discarded")
	}
}

// TestTwilioOptionsAndPreflight rejects invalid credentials and messages before HTTP.
func TestTwilioOptionsAndPreflight(t *testing.T) {
	for _, o := range []TwilioOptions{{}, {AccountSID: testSID}, {AccountSID: "AC../bad", AuthToken: "x"}, {AccountSID: "AC" + strings.Repeat("g", 32), AuthToken: "x"}, {AccountSID: testSID, AuthToken: "has space"}, {AccountSID: testSID, AuthToken: "\x00"}, {AccountSID: testSID, AuthToken: "é"}, {AccountSID: testSID, AuthToken: "x", Timeout: -1}} {
		if _, err := NewTwilio(o); !errors.Is(err, ErrInvalidOptions) {
			t.Fatal("invalid options accepted")
		}
	}
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("preflight failure contacted provider")
		return nil, errors.New("unexpected request")
	})}
	transport := twilioForTest(t, client, 0)
	if err := transport.Send(t.Context(), Message{}); !errors.Is(err, ErrInvalidMessage) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := transport.Send(ctx, validMessage()); !errors.Is(err, context.Canceled) || errors.Is(err, ErrSubmissionUncertain) {
		t.Fatal(err)
	}
}

// TestTwilioProviderErrors separates transient failure, rejection, and uncertainty.
func TestTwilioProviderErrors(t *testing.T) {
	for _, status := range []int{301, 400, 401, 403, 404, 408, 422, 429, 500, 502, 503, 504} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			client, _ := localClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"code":21211,"message":"test-secret +15550000002 private-body"}`)
			})
			err := twilioForTest(t, client, 0).Send(t.Context(), validMessage())
			var provider *ProviderError
			if !errors.As(err, &provider) || provider.Provider != "twilio" || provider.StatusCode != status || provider.Code != 21211 {
				t.Fatalf("lost provider metadata: %v", err)
			}
			retryable := status == 408 || status == 429 || status >= 500
			uncertain := status == 408 || status >= 500
			if errors.Is(err, ErrProviderRetryable) != retryable || errors.Is(err, ErrSubmissionUncertain) != uncertain || errors.Is(err, ErrProviderRejected) == retryable {
				t.Fatal("incorrect provider classification")
			}
			for _, secret := range []string{"test-secret", "+15550000002", "private-body"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatal("printable provider error contains private data")
				}
			}
			if calls.Load() != 1 {
				t.Fatal("submission retried")
			}
		})
	}
}

// TestTwilioMalformedErrors preserves decoding failures without retaining provider text.
func TestTwilioMalformedErrors(t *testing.T) {
	for _, body := range []string{"", "not JSON", `{"code":"wrong"}`, `{"code":123,"message":"` + strings.Repeat("x", 5000) + `"}`} {
		client, _ := localClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, body)
		})
		err := twilioForTest(t, client, 0).Send(t.Context(), validMessage())
		var provider *ProviderError
		if !errors.As(err, &provider) || provider.Code != 0 || !errors.Is(err, ErrProviderRejected) {
			t.Fatal(err)
		}
		var syntax *json.SyntaxError
		var value *json.UnmarshalTypeError
		if !errors.As(err, &syntax) && !errors.As(err, &value) {
			t.Fatal("underlying JSON error lost")
		}
	}
}

// TestTwilioRedirects verifies that a second destination never receives a request.
func TestTwilioRedirects(t *testing.T) {
	var targetCalls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { targetCalls.Add(1); w.WriteHeader(http.StatusCreated) }))
	t.Cleanup(target.Close)
	for _, status := range []int{302, 307, 308} {
		client, _ := localClient(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, status) })
		client.CheckRedirect = func(*http.Request, []*http.Request) error { t.Error("caller redirect callback invoked"); return nil }
		if err := twilioForTest(t, client, 0).Send(t.Context(), validMessage()); !errors.Is(err, ErrProviderRejected) {
			t.Fatal(err)
		}
	}
	if targetCalls.Load() != 0 {
		t.Fatal("redirect followed")
	}
}

// probeBody detects accidental reads after acknowledgment and tracks response closure.
type probeBody struct {
	reads, closes int
	err           error
}

// Read records a read attempt and supplies an inspectable failure.
func (b *probeBody) Read([]byte) (int, error) { b.reads++; return 0, b.err }

// Close counts ownership cleanup and supplies a deliberately ignored cleanup error.
func (b *probeBody) Close() error { b.closes++; return errors.New("cleanup failure") }

// readSignalBody marks when Send has observed the response and starts reading it.
type readSignalBody struct {
	io.ReadCloser
	once    sync.Once
	started chan struct{}
}

// Read signals the first body read before delegating to the real HTTP body.
func (b *readSignalBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.started) })
	return b.ReadCloser.Read(p)
}

// TestTwilioAcknowledgmentAndBodyOwnership treats positive HTTP status as final.
func TestTwilioAcknowledgmentAndBodyOwnership(t *testing.T) {
	want := errors.New("private reader failure")
	for _, status := range []int{200, 201, 202, 204, 400} {
		body := &probeBody{err: want}
		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: body}, nil
		})}
		err := twilioForTest(t, client, 0).Send(t.Context(), validMessage())
		if status < 300 && (err != nil || body.reads != 0) {
			t.Fatal("acknowledgment overturned by body read")
		}
		if status == 400 && (!errors.Is(err, want) || !errors.Is(err, ErrProviderRejected)) {
			t.Fatal("response read failure lost")
		}
		if body.closes != 1 {
			t.Fatal("response not closed once")
		}
	}
}

// TestTwilioClientSnapshotAndFailure preserves client ownership and original errors.
func TestTwilioClientSnapshotAndFailure(t *testing.T) {
	want := errors.New("sensitive low-level failure")
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := url.Parse("https://api.twilio.com")
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(endpoint, []*http.Cookie{{Name: "caller", Value: "private"}})
	calls := 0
	client := &http.Client{Timeout: time.Second, Jar: jar, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Cookie") != "" {
			t.Error("borrowed cookie jar used")
		}
		return nil, want
	})}
	transport := twilioForTest(t, client, 0)
	if client.Timeout != time.Second || client.Jar != jar || client.CheckRedirect != nil {
		t.Fatal("caller client mutated")
	}
	client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { t.Error("client snapshot changed"); return nil, want })
	client.Timeout = time.Minute
	err = transport.Send(t.Context(), validMessage())
	var urlError *url.Error
	var provider *ProviderError
	if !errors.Is(err, want) || !errors.As(err, &urlError) || !errors.As(err, &provider) || provider.StatusCode != 0 || !errors.Is(err, ErrSubmissionUncertain) || errors.Is(err, ErrProviderRejected) || errors.Is(err, ErrProviderRetryable) || calls != 1 {
		t.Fatal("network cause or uncertainty lost")
	}
	if strings.Contains(err.Error(), want.Error()) || strings.Contains(err.Error(), testSID) {
		t.Fatal("printable error exposed underlying details")
	}
}

// TestTwilioDefaultTimeout verifies direct use is bounded even with an unbounded client.
func TestTwilioDefaultTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) { <-r.Context().Done(); return nil, r.Context().Err() })}
		start := time.Now()
		err := twilioForTest(t, client, 0).Send(t.Context(), validMessage())
		if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrSubmissionUncertain) || time.Since(start) != 10*time.Second || client.Timeout != 0 {
			t.Fatal(err, time.Since(start))
		}
	})
}

// TestTwilioHTTPCancellation tests real stalled headers and error bodies without sleeps.
func TestTwilioHTTPCancellation(t *testing.T) {
	for _, phase := range []string{"headers", "error body"} {
		for _, bound := range []string{"cancel", "caller", "transport", "client", "service"} {
			t.Run(phase+"/"+bound, func(t *testing.T) {
				entered := make(chan struct{})
				finished := make(chan struct{})
				client, _ := localClient(t, func(w http.ResponseWriter, r *http.Request) {
					defer close(finished)
					// Consume the upload so net/http can observe connection closure
					// while this handler waits for cancellation.
					_, _ = io.Copy(io.Discard, r.Body)
					if phase == "error body" {
						w.WriteHeader(http.StatusBadRequest)
						_, _ = io.WriteString(w, "{")
						w.(http.Flusher).Flush()
					}
					if phase == "headers" {
						close(entered)
					}
					<-r.Context().Done()
				})
				if phase == "error body" {
					base := client.Transport
					client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
						response, err := base.RoundTrip(r)
						if err == nil {
							response.Body = &readSignalBody{ReadCloser: response.Body, started: entered}
						}
						return response, err
					})
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				timeout := time.Minute
				if bound == "caller" {
					var stop context.CancelFunc
					ctx, stop = context.WithTimeout(ctx, 100*time.Millisecond)
					defer stop()
				}
				if bound == "transport" {
					timeout = 100 * time.Millisecond
				}
				if bound == "client" {
					client.Timeout = 100 * time.Millisecond
				}
				var sender Transport = twilioForTest(t, client, timeout)
				if bound == "service" {
					s, err := NewService(Options{Transport: sender, Timeout: 100 * time.Millisecond})
					if err != nil {
						t.Fatal(err)
					}
					sender = s
				}
				done := make(chan error, 1)
				go func() { done <- sender.Send(ctx, validMessage()) }()
				select {
				case <-entered:
				case err := <-done:
					t.Fatalf("request failed before reaching cancellation barrier: %v", err)
				}
				want := error(context.DeadlineExceeded)
				if bound == "cancel" {
					want = context.Canceled
					cancel()
				}
				err := <-done
				<-finished
				if !errors.Is(err, want) {
					t.Fatalf("cancellation identity lost: %v", err)
				}
				if phase == "headers" && !errors.Is(err, ErrSubmissionUncertain) {
					t.Fatal("missing uncertainty")
				}
				if phase == "error body" && (!errors.Is(err, ErrProviderRejected) || errors.Is(err, ErrSubmissionUncertain)) {
					t.Fatal("known rejection lost")
				}
			})
		}
	}
}
