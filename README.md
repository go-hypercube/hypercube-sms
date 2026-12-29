# Hypercube SMS

Independent, synchronous SMS submission for Go applications and optional Hypercube
plugins. The module includes completed messages, replaceable transports,
`TransportFunc`, Twilio, explicit configuration, and a recording test transport.

SMS has no dependency on hypercube-mail, hypercube-auth, or
hypercube-authorization. Auth uses the shared SMS adapter through encrypted notifications. Templates, localization policy, recipient routing,
authentication codes, queues, retries, callbacks, delivery tracking, and
notification orchestration belong to callers or higher-level services.

## Standalone use

```go
transport, err := sms.NewTwilio(sms.TwilioOptions{
    AccountSID: accountSID,
    AuthToken: authToken,
    Client: client, // optional *http.Client; borrowed
})
if err != nil {
    return err
}
service, err := sms.NewService(sms.Options{
    Transport: transport,
    From: "Hypercube",
})
if err != nil {
    return err
}
return service.Send(ctx, sms.Message{
    To: "+15550000002",
    Body: "Your report is ready.",
})
```

Import `sms "github.com/go-hypercube/hypercube-sms"`. No application, database,
cache, or queue is needed. Implement `Transport.Send(context.Context, sms.Message)
error` or use `TransportFunc` to replace Twilio. Implementations must support
concurrent calls, cooperate with cancellation, and avoid automatic retries and
production content retention.

Constructors validate and snapshot options without network requests. Send runs
in the calling goroutine and delegates once. Typed zero timeouts select ten
seconds; negative durations fail. Service and Twilio each bound their calls, and
an earlier caller deadline or injected client timeout wins. Supply non-nil
contexts, following Go's context convention. Custom transports and HTTP bodies
must honor cancellation; arbitrary injected Go code cannot be forcibly stopped.

## Messages and ownership

`Message` has three string fields: `From`, `To`, and `Body`. `Validate()` checks a
complete message without changing it. Service fills an empty `From` using
`Options.From` before validation. Explicit invalid senders fail rather than
falling back. A default sender is optional when each message supplies one.

- `To` is one E.164 phone number matching `^\+[1-9][0-9]{1,14}$`. Formatting,
  extensions, multiple recipients, and channel prefixes are rejected. Syntax
  validation does not establish that a number exists.
- `From` is an E.164 number or a portable alphanumeric sender ID: 1–11 ASCII
  letters, digits, or spaces, with at least one letter. Short codes are excluded.
  Provider ownership, registration, and destination eligibility remain Twilio's
  decisions; see its [sender ID guidance](https://www.twilio.com/docs/glossary/what-alphanumeric-sender-id).
- `Body` is nonempty valid UTF-8 without NUL. Whitespace, line breaks, Arabic,
  emoji, and combining characters remain unchanged. SMS does not trim, normalize,
  split, truncate, translate, or calculate segments. Provider length and encoding
  limits may still reject a message or result in multiple billable segments.

Strings are immutable, so message values need no mutable payload cloning.
Services and production transports do not intentionally retain content after
returning. Options are copied during construction. Injected transports and HTTP
connection pools remain caller-owned: stop and join senders before closing them.
Service, Twilio, and plugin shutdown never call `Close` or `CloseIdleConnections`
on injected dependencies.

## Twilio and errors

Twilio sends one authenticated form POST to the fixed HTTPS Messages API,
containing exactly `To`, `From`, and `Body`. Account SIDs must match
`^AC[0-9a-fA-F]{32}$`; auth tokens must be nonempty printable ASCII without
whitespace. The default HTTP transport uses standard HTTPS verification.

An injected client's fields are copied, including its timeout and shared
`RoundTripper`. Redirects and cookies are disabled on the private copy; the
original client is unchanged. The shared transport must be concurrency safe,
honor cancellation including response-body reads, and avoid submission retries.
The module disables request-body replay and performs one `Client.Do` call.

Any 2xx response acknowledges submission, not handset delivery. The response
body is closed without reading it; malformed or stalled success content and
cleanup errors do not overturn acknowledgment. Error bodies are read up to
4 KiB; only a numeric Twilio `code` is extracted. Malformed error bodies do not
change the classification based on HTTP status.

Use `errors.Is` with these sentinels:

| Error | Meaning |
| --- | --- |
| `ErrInvalidOptions` | Constructor or configuration validation failed |
| `ErrInvalidMessage` | Addressing or completed content failed validation |
| `ErrProviderRejected` | Non-success response requiring changed input/configuration; excludes 408, 429, and 5xx |
| `ErrProviderRetryable` | HTTP 408, 429, or 5xx indicates transient provider failure |
| `ErrSubmissionUncertain` | HTTP 408/5xx or a request failure leaves acceptance uncertain |

`errors.As(err, &providerError)` exposes `*sms.ProviderError` with `Provider`
(`"twilio"`), `StatusCode` (zero when no response), and `Code` (zero when no code
could be decoded). Underlying HTTP, network, I/O, and JSON errors remain in the
unwrap chain, as do applicable context cancellation/deadline errors. A known
rejection remains known if reading its error body is canceled.

Retryable describes provider health, not safe replay. A network failure is
conservatively uncertain, and is not labeled a provider rejection or a known
retryable provider response. Twilio documents [429 as unprocessed](https://www.twilio.com/docs/api/errors/20429),
but [repeating an SMS POST after a 500 can create duplicates](https://www.twilio.com/docs/api/errors/20500).
This module never retries submissions, including uncertain outcomes.

Built-in printable errors contain field names or numeric provider metadata,
never credentials, destinations, bodies, raw provider text, or underlying error
strings. Explicit unwrapping may expose sensitive details from external errors;
inspect them deliberately. SMS performs no production logging.

## Configuration and plugin

Construct `NewTwilio(TwilioOptions{AccountSID: sid, AuthToken: token})`, then
supply it as `Options.Transport` with a valid `Options.From` sender.
Both service and Twilio timeouts default to 10s; negative timeouts are rejected.
The SID, token, sender, and injected client are validated at construction.
Dependencies remain caller-owned. The standalone example explicitly maps its
SMS_* environment conventions; the library never reads environment settings.

Construct `sms.New(options)` and call `application.UsePlugin` before Setup. The
plugin is named `sms`, version `v0.1.0`, with no plugin dependencies. After Setup,
resolve `*sms.Service` or `sms.Transport`; both bindings reference the service,
so defaults, validation, and timeouts also apply through the interface. Register
and Boot perform no network requests and create no workers, jobs, listeners,
commands, or migrations. Each plugin instance belongs to one host lifecycle.

## Recorder and examples

`smstest.NewRecorder()` implements Transport. Its zero value also works. Send
validates and stores message values; `Messages()` returns an independent slice
in recording order, and `Reset()` releases retained content. All operations are
concurrency safe. Previously returned snapshots survive reset and later sends.
The recorder deliberately retains content for tests. Use `TransportFunc` for
failure injection.

```sh
go run ./examples/standalone
# Requires the configuration above and an explicit SMS_TO:
go run ./examples/standalone -send
```

Default execution uses the recorder and sends no network traffic. The plugin
example demonstrates installation into an existing host. Examples print generic
outcomes without private data; tests use synthetic credentials and local HTTP
servers, never Twilio or public phone numbers.

Keep this checkout beside core for development. Its only local replacement is
`../go-hypercube`; CI checks out the same sibling layout. Before publishing an
installable release, pin a published core version and remove that replacement.

```sh
go mod tidy
make fmt
make lint
make test
go test -mod=readonly -race -count=1 -timeout=5m ./...
```

Shared application cache and queue are optional. Injected resources remain caller-owned. Synchronous operations need no shared application cache or queue.

Local CI compatibility: run `make ci-check` before pushing changes. See
[local CI checks](docs/local-ci.md) for prerequisites, full tests, and logs.

## Developer workbench

Call `RegisterInspector(inspector)` before application setup to register this
module's typed event adapter. Construct the inspector before the app and call
`inspector.Attach(app)` before `Setup`. The workbench requires an application
redactor and explicit route authorization; see the core `inspect` package.

Plugins inherit their application event client. Standalone services can supply
`Options.Events`. Send start/outcome observations retain metadata and correlation,
while preserving submission results and transport ownership. Content is disabled
by default: both `Options.CaptureContent` and inspector `Previews.Content` must be
explicitly enabled. Each content preview is bounded to 8 KiB; oversized content is
omitted and marked truncated. Application redaction still applies before storage.
