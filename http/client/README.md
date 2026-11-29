# client

```go
import "github.com/altessa-s/go-atlas-net/http/client"
```

Package `client` provides a resilient HTTP client with automatic retries, circuit breaker protection, rate limiting, and SSRF safeguards. Two
constructors are available: `New` returns a bare `*http.Client` suitable for any code expecting the standard type, and `NewHTTPClient` returns an
`HTTPClient` with convenience methods (Get, PostJSON, fluent RequestBuilder) layered on top.

## Features

| Feature            | Description                                                                                                            |
|--------------------|------------------------------------------------------------------------------------------------------------------------|
| Connection pooling | Automatic TCP connection pooling and keep-alive configuration via pooled transport                                     |
| Retry              | Exponential backoff with jitter, configurable min/max wait and attempt count                                           |
| Circuit breaker    | A breaker per destination host, spellings of one name sharing it (bounded by `WithMaxHostBreakers`), with per-host overrides and state-change callbacks  |
| Rate limiting      | Pluggable client-side rate limiting via `WithLimiter` and `limiters.RequestsLimiter`                                   |
| SSRF protection    | Blocks connections to private/local IPs after DNS resolution, with CIDR allowlist                                      |
| Proxy              | Declarative HTTP/SOCKS5 proxy via `WithProxy`/`WithProxyURL`/`WithProxyFunc`, or `WithoutProxy` to bypass env defaults |
| Structured errors  | Typed errors with `errors.Is` matching and extraction helpers for each failure mode                                    |

## Options

| Option                       | Default       | Description                                                                                                                                          |
|------------------------------|---------------|------------------------------------------------------------------------------------------------------------------------------------------------------|
| `WithRetryMax`               | 5             | Maximum number of retry attempts                                                                                                                     |
| `WithRetryWait`              | 500ms/10s     | Minimum and maximum wait between retries (exponential backoff)                                                                                       |
| `WithRetryWaitMin`           | 500ms         | Minimum wait between retries                                                                                                                         |
| `WithRetryWaitMax`           | 10s           | Maximum wait between retries                                                                                                                         |
| `WithRetryFactor`            | 1.5           | Exponential growth of the retry backoff per attempt                                                                                                  |
| `WithRetryJitter`            | 0.25          | Fraction (0–1) of each backoff added as random jitter; 0 = deterministic                                                                             |
| `WithRetryMaxElapsed`        | 0             | Wall-clock bound of all attempts of one request; a retry that would end past it is not started (0 = none)                                           |
| `WithAttemptTimeout`         | 0             | Bound each attempt (limiter wait under `WithLimiterPerAttempt`, connection, reply, body) instead of the whole request; retries and Retry-After sleeps are not cut short |
| `WithRetryableStatuses`      | transient     | Reply statuses the built-in classification retries (`DefaultRetryableStatuses()`: 408, 429, 502, 503, 504); replaces the set, an empty call keeps it |
| `WithRetryAfterMax`          | 1m            | Cap on an honored `Retry-After` of a 429/503 reply: the retry waits at least that long, beyond `WithRetryWaitMax`; 0 ignores `Retry-After`            |
| `WithBreakerMaxRequests`     | 3             | Requests allowed in half-open state                                                                                                                  |
| `WithBreakerInterval`        | 30s           | Period to clear failure counts in closed state                                                                                                       |
| `WithBreakerTimeout`         | 30s           | Duration before transitioning from open to half-open                                                                                                 |
| `WithBreakerName`            | auto          | Circuit breaker name for identification                                                                                                              |
| `WithBreakerIsSuccessful`    | nil           | Classify original transport errors for every breaker; nil counts every non-nil error as a failure                                                      |
| `WithCircuitBreakerSettings` | --            | Per-host circuit breaker configuration                                                                                                               |
| `WithMaxHostBreakers`        | 1024          | Cap on breakers created lazily for hosts without explicit settings; further hosts share one breaker (0 = all such hosts share it)                   |
| `WithMaxResponseSize`        | 0             | Maximum response body size in bytes (0 = unlimited)                                                                                                  |
| `WithLimiter`                | nil           | Pluggable client-side rate limiter; a refused request's body is closed (as by an open breaker), exactly once                                         |
| `WithLimiterPerAttempt`      | off           | Place the limiter under the retry layer so every retry attempt passes it; a refusal is never retried                                               |
| `WithSSRFProtection`         | true          | Enable blocking of connections to private/local IP addresses                                                                                         |
| `WithoutSSRFProtection`      | --            | Disable SSRF protection; required for explicit proxies, custom TLS dialers, and non-`*http.Transport` round trippers                                 |
| `WithSSRFAllowedCIDRs`       | --            | CIDR prefixes exempted from SSRF blocking                                                                                                            |
| `WithEgressPolicy`           | nil           | Allow/deny `EgressPolicy` (CIDR, host glob, port; deny wins) in place of the built-in private-address check; off with `WithoutSSRFProtection`       |
| `WithLogger`                 | discard       | Structured logger for request logging                                                                                                                |
| `WithClient`                 | pooled        | Custom `*http.Client` base                                                                                                                           |
| `WithCookieJar`              | nil           | Cookie jar owned by the retry layer (per attempt and per redirect hop, each reply stored once); a `WithClient` jar is adopted the same way |
| `WithTransport`              | --            | Custom `*http.Transport` override; start from `DefaultPooledTransport()` (a fresh clone of the default) to keep the pool tuning                      |
| `WithProxy`                  | none          | Route requests through `http://host:port` with optional `*url.Userinfo`                                                                              |
| `WithProxyURL`               | none          | Route requests through any proxy URL (http, https, socks5, socks5h)                                                                                  |
| `WithProxyFunc`              | none          | Custom resolver matching `http.Transport.Proxy` signature; it receives the request being sent and must treat it as read-only. Without a transport driver and with `WithProxyTLSConfig` it runs at dial time, once per new connection, on a synthesized `https://host:port` request (no method, header, path or context values); with `WithTransportDriver` an HTTPS request's route is resolved per request, before pooling, with the request itself |
| `WithoutProxy`               | none          | Disable proxy resolution, including `HTTP_PROXY`/`HTTPS_PROXY` defaults                                                                              |
| `WithProxyTLSConfig`         | system        | Custom `*tls.Config` for the handshake to an `https://` proxy (self-signed CA, mTLS); isolates proxy TLS from destination TLS; without a transport driver via a custom DialContext, which consults the `WithProxyFunc` resolver per dial, with `WithTransportDriver` for the proxy connection of each per-request route |
| `WithErrorHandler`           | nil           | Custom error handler                                                                                                                                 |
| `WithRetryPolicyHandler`     | nil           | Custom retry policy handler; delegate to `DefaultRetryPolicy` for the cases it does not decide                                                      |
| `WithoutRetry`               | --            | One client-layer attempt per request (transport retries remain possible); the response for any status (body unread) or the transport error (redacted text, causes intact) is returned; overrides `WithRetryMax` and `WithRetryPolicyHandler` |
| `WithoutRedirects`           | follow        | Never follow redirects; a 3xx reply is returned as the response (also over a `WithClient` client, left unchanged) |
| `WithoutCircuitBreaker`      | breakers on   | No breaker is consulted: every request reaches the transport, whose errors stay bounded and redacted; the breaker options have no effect and the `Observer` receives no breaker events. For callers that classify failures and schedule retries themselves |
| `WithClock`                  | system        | `clock.Clock` of the retry layer: elapsed budget, backoff and Retry-After waits, Retry-After dates, request duration; `clock.NewFake` in tests |
| `WithObserver`               | no-op         | `Observer` receiving request, retry and circuit breaker events, for example to record metrics and health                                            |

With SSRF protection on (the default) environment proxies are ignored (`HTTP_PROXY`/`HTTPS_PROXY` apply only after `WithoutSSRFProtection()`);
explicit proxy options are allowed and guarded, see [SSRF and proxy policy](#ssrf-and-proxy-policy).

## Cookies

With a cookie jar — `WithCookieJar(jar)`, or the `Jar` of a `WithClient` client — the retry layer owns cookie handling and the returned
`*http.Client` has no `Jar`. Every attempt and every redirect hop sends the caller's own `Cookie` header plus the jar's cookies for its URL, read at
attempt time, and every reply's cookies are stored exactly once, when it is received — retried, failed and redirect replies included (a 503 challenge
cookie reaches the retry and the next request). A cookie another request changed, deleted or let expire meanwhile is sent in its current state, and a
retry cut short never re-stores an old reply over a newer value. The rest mirrors `http.Client`'s own jar handling: cookies are looked up and stored
under `req.Host` when it is set (a virtual host), and on a redirect chain an initial cookie that a redirect reply replaced or deleted is no longer
forwarded (the caller's other cookies are, rebuilt sorted). That filtering runs in the client's redirect policy before the caller's `CheckRedirect`
(or net/http's default, 10 redirects), so cookies the policy sets on the next request are kept.

## Retry-After

The retry layer honors `Retry-After` on 429 and 503 replies (delta seconds or an HTTP date): the next retry waits at least as long as the server asked,
capped by `WithRetryAfterMax` (default `DefaultRetryAfterMax`, one minute), and never shorter than the exponential backoff. `WithRetryAfterStatuses`
replaces the honored statuses (default `DefaultRetryAfterStatuses()`: 429, 503), e.g. for a retry policy that also retries 500/502/504 replies.
Callers with their own retry loop can use `httpx.ParseRetryAfter(h, now, max)`. It reports `ok == false` for an absent or malformed header.

## Errors

| Error type              | Sentinel                  | Description                                         |
|-------------------------|---------------------------|-----------------------------------------------------|
| `UnexpectedStatusError` | `ErrUnexpectedStatus`     | HTTP response with unexpected 4xx/5xx status code   |
| `CircuitBreakerError`   | `ErrCircuitBreakerOpen`   | Request rejected because circuit breaker is open    |
| `ResponseSizeError`     | `ErrResponseSizeExceeded` | Response Content-Length exceeds configured limit; carries the reply's `Status` and `Header`, never retried |
| `RetryExhaustedError`   | `ErrMaxRetriesExceeded`   | All retry attempts exhausted, wraps last error (see below) |
| `SSRFError`             | `ErrSSRFBlocked`          | Connection to private/local address blocked, or refused by an egress rule (`Rule`) |
| `NonRetryableError`     | `ErrNonRetryable`         | Error that must not be retried (context, TLS, SSRF) |
| --                      | `ErrAmbiguousIdempotencyKey` | Non-idempotent request with several idempotency key values, a blank one or one named by `Connection`, refused before any transmission |
| --                      | `ErrUninspectableCause`   | Stands for the causes of an error whose cause graph is too large to search (more than 1024 visits: causes shared exponentially, a cause unwrapping to itself); they are dropped |

A request whose retry loop stops on a retryable failure because no further attempt is allowed — the retries, the `WithRetryMaxElapsed` budget or
the delay policy ran out, the context still alive — fails with `RetryExhaustedError` (`Attempts`, `Method`, `URL` without query string or user
info). It wraps the last transport error, or, for a retryable status, the last reply's `UnexpectedStatusError`, so `IsUnexpectedStatusError` reports
the status either way. A failure that is not retried keeps its own error, and a context that ends while waiting for a retry returns the context
error. A `WithErrorHandler` handler receives the `RetryExhaustedError` as its error.

By default the limiter wraps the whole retry loop, so only the first attempt passes it; `WithLimiterPerAttempt()` moves it under the retry layer,
so every attempt waits on a pacing limiter (see [`limiters/hostpacer`](limiters/hostpacer/README.md)) or is refused by a budget — a refusal ends the
request without a retry. With `WithAttemptTimeout` that wait shares the attempt's deadline. A request denied by the `WithLimiter` limiter fails with
[`limiters.RateLimitError`](limiters/README.md)
(`errors.Is(err, limiters.ErrRateLimited)`), which wraps the limiter's error.

## Retry classification

Without `WithRetryPolicyHandler` every attempt is classified by the built-in policy, also exported as `DefaultRetryPolicy` in the
`RetryPolicyHandler` form so a custom policy can delegate to it. A transport error is retried unless another attempt cannot help: the context ended,
an SSRF refusal (an `SSRFError`, or any error matching `ErrSSRFBlocked`, such as a caller's dial policy), a limiter refusal, an open circuit breaker,
an oversized reply (`ResponseSizeError`), an unsupported URL scheme, a rejected server certificate (`x509.UnknownAuthorityError`,
`x509.HostnameError`, `x509.CertificateInvalidError` or any `tls.CertificateVerificationError`), a refused connection, or too many redirects
reported by a transport that follows redirects itself. These errors are matched by type in the bare form a round tripper receives, not only inside a
`*url.Error`; `net/http`'s `Client` enforces its redirect limit above the round tripper, so that failure is never retried. A reply
with a retryable status is retried — `DefaultRetryableStatuses()` (408, 429, 502, 503, 504), or the set of `WithRetryableStatuses` — any other status
of 400 and above fails with `UnexpectedStatusError`, and the rest is returned. `DefaultRetryPolicy` always uses `DefaultRetryableStatuses()`.

```go
c := httpclient.New(httpclient.WithRetryableStatuses(408, 429, 500, 502, 503, 504))
```

The built-in classification replays only requests that are safe to repeat: an idempotent method of RFC 9110
(GET, HEAD, OPTIONS, TRACE, PUT, DELETE; method names are case-sensitive, so `post` or `put` is not idempotent, and an empty method is GET) or a
request carrying exactly one non-blank idempotency key. The values of `Idempotency-Key` and `X-Idempotency-Key` are counted together, under every
header map key that matches either name ASCII case-insensitively (no Unicode folding); the total must be one and the value non-empty after
trimming spaces and tabs. A request therefore has one of three outcomes, the same under any `WithRetryPolicyHandler` policy:

- **eligible** (an idempotent method, or exactly one valid key): it may be retried;
- **non-idempotent without a key**: it is attempted once — a server that processed it before failing never sees it twice — and a retryable
  failure is returned as a `RetryExhaustedError` after that single attempt; a policy only classifies that attempt. To replay a POST the
  server deduplicates, give it exactly one key;
- **non-idempotent with an ambiguous key** — several values (under one name, both names or differently cased map keys), a present but blank
  one, or a single key whose carrying header a `Connection` header names (any value, comma-separated, case-insensitive; hop-by-hop, so an
  intermediary drops it; a token naming the other key header is harmless): it is refused with `ErrAmbiguousIdempotencyKey` (match it with
  `errors.Is`) before any transmission, the limiter, the policy and the `ErrorHandler`. net/http's transport replays a request carrying
  either header whatever its values, and the server may dedupe on another value than the caller meant, so such a request can be sent
  neither once reliably nor safely twice. Idempotent methods are not checked.

```go
req.Header.Set("Idempotency-Key", orderID) // the POST is now retried like a GET
```

**Snapshot isolation.** What is sent is a private snapshot of the request — method, URL, Host, header, `ContentLength`, `TransferEncoding`,
taken before the first transmission — copied afresh for every attempt. Policies, the `ErrorHandler` and the caller get the reply with a
metadata-only view of its request: no `Body`, `GetBody` or `Response` (the redirect history stays with `http.Client`; redirect cookie
filtering uses the cookie names each reply set as received, recorded on that view's context, so `http.Client.Timeout` body wrapping and
writable 101 bodies are untouched), its own header, URL and `TransferEncoding`, and trailers copied from the final
snapshot or, while the upload may still be writing them (an early or full-duplex reply), from the declaration made before sending — never
from the live map. Editing the view changes nothing being or to be sent; telemetry and logs report the snapshot. Transport hooks — a `WithProxyFunc` resolver or one on a caller transport, custom round trippers and dialers — receive the
request being transmitted and must treat it as read-only, as in net/http; go-atlas does not isolate them. Cookies are looked up and stored
for the snapshot's origin, starting from its `Cookie` header. A body without `GetBody` is buffered privately for replay; the caller's `Body`,
`GetBody` and `ContentLength` are never assigned, and every attempt keeps the original framing (an unknown length is sent chunked each time).
Trailers: every attempt hands the transport its own trailer map — a copy of the final trailers once known, else of the declaration made
before the first transmission — never the caller's. A caller body (the original or a `GetBody` result, the transport's rewinds included)
fills the caller's map as it is read; at its end a hook records those values as final and updates the attempt's map in place — only the
values of the keys declared before sending, only where they differ (static trailers are never written) — before the transport writes the
trailers. An end met by what may be the probe's first Read waits for the next Read: net/http may probe a body of unknown length (GET, HEAD,
DELETE, ...) on its own goroutine while it writes the headers that list the trailer keys, and reads the body again only after them. A body
closed before or during a Read captures and publishes nothing, so an aborted attempt never fixes the trailers a retry sends. Every such body is tracked for the whole call: before the caller's `GetBody` is asked for the next body, the
retry waits (bounded by the request context) until each earlier one is closed with no read in flight, so two never write the caller's map
at once. A buffered body is read to its end by buffering. The caller's request gets no `GetBody`, so `http.Client` does not follow a 307/308
redirect of a body without one. The caller's request body is closed by the round tripper, as `http.RoundTripper` requires: by buffering, which reads it to its end, or by
the transport that sends it; `http.Client` closes it once more after a redirect reply, exactly as with net/http's own transport.

**Change detection.** Before each retry the request handed to the retry layer is compared with its snapshot on Method, URL, Host, Header,
`ContentLength` and `TransferEncoding` (the URL field by field, so a Host change of an opaque URL counts); on a difference the loop stops
with an error and nothing more is sent. The request belongs to net/http while it is in flight: its URL must stay set (`http.Client` itself
fails on a nil one). It sees the request
`http.Client` hands its transport: with `http.Client.Timeout` set (or on a redirect hop) that is a shallow copy of the caller's request, so a
change to a field of the original (its `ContentLength`, say) is not detected, while a change to the shared header map is. Either way the
snapshot is what is sent.

`ContextWithoutRetry` opts a single request out of the retry loop: the retry layer makes at most one call to the next round tripper whatever
the method, key, the client's retry options or policy (`RetryDisabled` reports the mark). An eligible request still gets a replayable body
(buffered when it has no `GetBody`), so the transport can rewind it — except with no retries configured (`WithRetryMax(0)`,
`WithoutRetry`), where no body is ever buffered and the caller's is handed on as is. Its scope is the client's retry loop only; the
transport keeps its own retries, of two kinds:

- after a possible processing: on a reused HTTP/1.1 connection net/http may resend a request it already wrote when it is idempotent by
  method or carries an idempotency key (and has no body or a `GetBody`). The method or the single key makes that repeat safe; an unkeyed
  POST or PATCH is never resent once it may have been processed, and an ambiguous key is refused above.
- when no processing occurred: net/http may retry any request, unkeyed ones included, when nothing was written on a reused HTTP/1.1
  connection, or when HTTP/2 proves the stream unprocessed (REFUSED_STREAM, a GOAWAY below its stream ID).

```go
req, _ := http.NewRequestWithContext(httpclient.ContextWithoutRetry(ctx), http.MethodPost, url, body)
```

The Content-Length precheck of `WithMaxResponseSize` closes an oversized reply unread and fails with a `ResponseSizeError` that keeps its `Status` and
`Header`, so a caller can tell an oversized success (a POST that was processed) from an oversized rejection. The limit is its own round tripper
between the circuit breaker and the retry layer, so an oversized reply counts as a breaker success.

## Circuit breaker classification

`WithBreakerIsSuccessful(func(err error) bool)` sets gobreaker's `IsSuccessful` for every breaker: the shared fallback, lazily created per-authority
breakers, and hosts configured with `WithCircuitBreakerSettings`. There is one client-wide predicate; per-host settings do not override it.
Nil preserves the default: nil errors count as successes and every non-nil error counts as a failure. The breaker classifies transport outcomes,
before the retry layer classifies HTTP statuses or errors.

For example, when a transport detects an application refusal and returns a `NonRetryableError`, keep that refusal from opening the breaker while
still counting real transport failures:

```go
c := client.New(client.WithBreakerIsSuccessful(func(err error) bool {
    var refusal *client.NonRetryableError
    return err == nil || errors.As(err, &refusal)
}))
```

The predicate receives the original error from the wrapped `RoundTripper`, before `redactTransportError`, so it can inspect typed causes with
`errors.Is`/`errors.As`. An error whose cause graph exceeds the inspection bound (including cycles and exponentially shared causes) is replaced
before classification by a bounded error wrapping `ErrUninspectableCause`; a nil predicate counts it as a failure. Returning true counts the result
as a success; the error is still returned, with its text redacted as usual. The predicate also receives nil on successful requests. It must be safe
for concurrent calls across breakers and must not call breaker methods: gobreaker invokes it under the breaker's lock. Panics propagate according
to gobreaker's `Execute` behavior; its recovery may invoke the predicate again with an error describing the panic. The client does not swallow panics.

## Redaction

Request URLs may carry credentials and signed tokens in their query string. The client never puts the query string or user info into its own errors
and logs: `UnexpectedStatusError.URI` is the escaped path, `RetryExhaustedError.URL` and the retry log's `url` attribute are `scheme://host/path`.
A transport error leaves the retry layer with a message rendered from trusted parts only — this package's error types, fixed sentinel texts, host
names, socket addresses, system error numbers, TLS and certificate errors, `net/http`'s "stopped after N redirects" — because the text of an
arbitrary cause (a `*url.Error`, a custom dialer's error) may embed the full URL; the cause stays reachable, so `errors.Is`/`errors.As` (and
`url.Error.Timeout`) classify it as before. The retry log prints that redacted text. An error a `RetryPolicyHandler` or an `ErrorHandler` returns
(it may quote `resp.Request.URL`) and a failure to buffer or rewind the request body are rendered the same way before they are logged, stored or
returned.

`net/http`'s `Client.Do` wraps every failure in a `*url.Error` that quotes the full request URL, and its nested text may quote a server-supplied URL (an
unparsable redirect `Location`). `RedactError(err)` never modifies `err` (a transport may share it between requests). A `*url.Error` is returned as a
redacted copy: the URL loses its user info, query string and fragment, and the nested error renders trusted text. A wrapper around `*url.Error`s
(`fmt.Errorf` with `%w`, `errors.Join`, a caller's type) may have captured a URL in its own text, so it is returned inside an error whose text is the
redacted `*url.Error`s' only and through which `errors.As` finds the redacted copy; an error whose cause graph is too large to inspect fully gets a
fixed text and wraps `ErrUninspectableCause` instead of its causes. Otherwise causes stay reachable for `errors.Is`/`errors.As` and the `core/errors`
classifiers (`IsResourceRedirects`, `IsUnsupportedProtocolScheme`, `IsCertUnknownAuthority`, `IsConnectionRefused`, `IsRequestTimeoutError`). The
`HTTPClient` methods and `RequestBuilder.Send` apply it already; a caller of the `*http.Client` that `New` returns applies it before logging or
returning an error:

```go
resp, err := client.Get(signedURL)
if err != nil {
    return httpclient.RedactError(err)
}
```

## Interfaces

| Interface          | Description                                                                                                                                                                                                          |
|--------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `HTTPClient`       | What `NewHTTPClient` returns: the composition of `httpx.Doer`, `VerbClient`, `OptionsClient` and `RequestFactory`. Accept the narrowest of them a consumer needs, usually `httpx.Doer`                                |
| `VerbClient`       | Verb helpers: `Get`, `Post`, `PostJSON`, `Put`, `PutJSON`, `Patch`, `PatchJSON`, `Delete`, `Head`, `PostForm`                                                                                                        |
| `OptionsClient`    | Per-call options: `GetWithOptions`, `PostWithOptions`, `PutWithOptions`, `DeleteWithOptions` applying `RequestOption`s                                                                                              |
| `RequestFactory`   | `NewRequest()` returning a fluent `RequestBuilder` sent through the client; its header keys are interned per client (`NewRequestBuilder(doer)` keeps them as given)                                                 |
| `HTTPClientSetter` | Optional `SetHTTPClient(*http.Client)` hook a sub-component implements so a parent can hand it the same shared client (proxy, retry, breaker apply once).                                                           |

## Observer

The client records no metrics and reports no health itself. It delivers its telemetry events to the `Observer` set with `WithObserver` (default
`NoopObserver`, which embeds into partial implementations):

| Event                 | When                                                                                                     |
|-----------------------|----------------------------------------------------------------------------------------------------------|
| `Attach`              | once, from `New`, with a read-only `Breakers` view (`States`, `HostState`, `ConfiguredHosts`)            |
| `RequestDone`         | a request completed after all its attempts: method, host, status class, retries, failure, duration       |
| `Retry`               | a retry is about to be made, before its backoff sleep                                                    |
| `BreakerRejected`     | an attempt was rejected by an open (or saturated half-open) circuit breaker                              |
| `BreakerStateChanged` | a breaker changed state; runs with the breaker's lock held, so it must not read `Breakers` synchronously |

Embed `NoopObserver` to implement only the events of interest:

```go
type retryCounter struct {
    client.NoopObserver
    retries atomic.Int64
}

func (o *retryCounter) Retry(client.AttemptEvent) { o.retries.Add(1) }

c := client.New(client.WithObserver(&retryCounter{}))
```

## Subpackages

| Package                | Description                                                               |
|------------------------|---------------------------------------------------------------------------|
| [limiters](limiters)   | Pluggable rate limiting layer for HTTP round-trippers                     |

## SSRF and proxy policy

SSRF protection is enabled by default and blocks private, link-local and loopback destinations after DNS resolution. A NAT64 address in
`64:ff9b::/96` is judged by the IPv4 address it translates to, and the local-use NAT64 prefix `64:ff9b:1::/48` is blocked. Allow local development
explicitly with `WithSSRFAllowedCIDRs(netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128"))`.

Protected clients disable environment proxy lookup. An explicit proxy (`WithProxy`, `WithProxyURL`, `WithProxyFunc`) is allowed: the connection to the
proxy goes through the guarded dialer, so a proxy on a private address needs its network in `WithSSRFAllowedCIDRs`; the proxy resolves and dials the
target host, so a private target named by host name is not blocked by the client — enforce egress restrictions at the proxy. A target given as a literal
IP address in a blocked range is refused with an `SSRFError` before it reaches the proxy. A proxy TLS configuration (`WithProxyTLSConfig`), custom TLS
dialers, a proxy resolver set on a caller transport and custom round trippers cannot enforce the policy; `New` and `NewHTTPClient` panic with an error
wrapping `ErrSSRFUnsafeTransport` when given these configurations. Use `WithoutSSRFProtection()` for trusted proxy/custom-transport clients and enforce
destination restrictions in that transport or proxy. Caller-owned clients and transports are cloned before policy changes.

`SSRFDialControl(allowed...)` exports the dial guard (a `net.Dialer.Control` hook) for services that build their own transport: it rejects private,
loopback, link-local and reserved resolved addresses with an `SSRFError`, checks (and exempts) IPv4-mapped addresses as IPv4 only and ignores zones.

### Egress policy

**Security:** Never enable `policy.AllowPrivateDestinations()` for user-supplied destinations in production. It derives an immutable policy
that admits private, loopback, link-local and reserved addresses. Deny rules still win, followed by configured allow rules with their original
labels. Otherwise private addresses report `EgressAllowPrivate` (`allow_private`), an empty `Rule`, and a nil `Err()`; public addresses retain
`EgressPublic`. Invalid addresses remain refused. The original policy is unchanged.

```go
internalPolicy := policy.AllowPrivateDestinations()
c := client.New(client.WithEgressPolicy(internalPolicy))
```

The switch applies to `CheckHost`, resolved addresses at dial time, proxy addresses and literal proxy targets, including when
`WithSSRFAllowedCIDRs` extends the policy. It keeps transport safety validation and deny enforcement active. Host names resolved by an HTTP
proxy retain the proxy-resolution limitations described above.

`NewEgressPolicy(allow, deny []EgressRule)` compiles rules once; an `EgressRule` matches a host glob (`path.Match` syntax, case-insensitive, `*` also
matches dots), a `netip.Prefix` and a port, ANDed, zero matchers matching anything. A destination is refused when a deny rule matches (deny wins),
allowed when an allow rule matches, and otherwise refused only when its resolved address is private, loopback, link-local or reserved. Allow rules only
exempt addresses from that default denial, so each needs a CIDR; host and port narrow it. A deny rule needs at least one matcher. Invalid rules fail
with `ErrInvalidEgressRule`. An IPv4-mapped address (`::ffff:a.b.c.d`) is decided as the IPv4 address it connects to — net.Dialer and proxydial both
reach it over IPv4 — so IPv4 rules match it and IPv6 prefixes, `::/0` included, match IPv6 connections only; a policy decides an address alike in either
form. An IPv4-mapped prefix of length 96 or more is the equivalent IPv4 prefix, a shorter one is rejected; zones are ignored. Internationalized names
match in the ASCII (punycode) form net/http dials: a rule written `bücher.example` matches `xn--bcher-kva.example` and `bücher.example` alike, on a
direct dial and before a proxy; a Unicode label holding a glob metacharacter is rejected, write it in punycode. The Unicode full stops IDNA reads as
dots (U+3002, U+FF0E, U+FF61) separate labels in rules and hosts alike, a trailing one included.

The rule grammar lives in [`egressrule`](../../egressrule/README.md), so a configuration schema that uses it validates a rule exactly
as the engine compiles it. `ParseEgressPolicy(allow, deny []egressrule.Rule)` compiles rules in their textual
form (`name`, `host`, `cidr` string, `port` int), as configured or stored; it also rejects a CIDR that does not parse and a port outside 0 to 65535,
with errors wrapping `ErrInvalidEgressRule` and naming the rule (`allow[0].cidr`). `WithEgressPolicy` installs the compiled
policy.

| Install                                 | Where the check runs                                                                                                  |
|-----------------------------------------|-----------------------------------------------------------------------------------------------------------------------|
| `WithEgressPolicy(policy)`              | The client's dial control hook, on each resolved address actually connected to; `WithSSRFAllowedCIDRs` still applies |
| `policy.DialContext(dialer)`            | A transport the caller builds: a copy of `dialer` checks each resolved address, then runs the dialer's own hook       |
| `proxydial.WithSSRFGuard(policy.Check)` | Proxied dials: the destination is resolved locally, every address checked, and the proxy asked for the approved IP    |

For user-supplied targets, install `WithEgressPolicy(policy.ForUntrustedTargets())` on a direct client with SSRF protection enabled and no
`WithSSRFAllowedCIDRs` exemptions. The derived policy keeps the configured deny rules and admits only public addresses. A nil policy gives the
public-only default. The dial guard checks each resolved IP before connecting, including dials made when following redirects. For a transport you
build yourself, use `policy.ForUntrustedTargets().DialContext(dialer)`.

Every refusal is an `*SSRFError` matching `ErrSSRFBlocked` and is never retried; for a deny rule `SSRFError.Rule` names it (`deny[0] host=*.internal`).
`EgressRule.Name` replaces the positional name in that label (`deny[7]`, `allowPrivate`), so a caller compiling a subset of its own rules can keep its
numbering; it is not a matcher, and it must be 1 to 64 characters of `A-Z a-z 0-9 _ . - [ ]`, so the label survives the redaction of client errors.
`NormalizeEgressHostGlob(glob)` validates a host glob and returns the form the policy matches (lower case, punycode labels, Unicode full stops as dots);
the normalized form is validated again, so a glob such as `example.` plus a soft hyphen, which IDNA maps to `example.`, is rejected. Hand rules on to
another enforcer (a proxy, a browser) in this form. For a complete normalized textual rule, use `egressrule.Rule.Parse` then `Matcher.Rule`.
Use `egressrule.Label(list, originalIndex)` as an unnamed rule's `Name` to preserve its label when compiling a subset. `policy.Explain(host, dst)` returns the `EgressDecision` behind `Check`: `Allowed`, a `Reason`
(`EgressDenyRule`, `EgressAllowRule`, `EgressAllowPrivate`, `EgressPrivateDefault`, `EgressPublic`, `EgressInvalidAddress`; `String()` gives `deny_rule`, ...), the matching
rule's label for deny and allow rules (`allowedCIDRs[i]` for `WithSSRFAllowedCIDRs`), the host and the decided (unmapped) address; `Err()` is the
`Check` result. `policy.CheckHost(host, port)` decides a destination before its host is resolved: a host name against the deny rules without a CIDR, a
literal IP host (in any form net/http sends) in full. With an explicit client proxy, a target host name is resolved by the proxy and checked only
against the deny rules without a CIDR, while a literal IP target is checked in full. To also resolve and pin proxied targets, build the transport with
[`proxydial`](../../proxydial/README.md) and `WithSSRFGuard`.

```go
policy, err := client.NewEgressPolicy(
    []client.EgressRule{{CIDR: netip.MustParsePrefix("10.20.0.0/16"), Host: "*.corp.example"}},
    []client.EgressRule{{Host: "*.internal"}, {CIDR: netip.MustParsePrefix("169.254.0.0/16")}, {Port: 25}},
)
if err != nil {
    return err
}
c := client.New(client.WithEgressPolicy(policy))
```

## HTTPS transport drivers

A trusted driver can supply destination TLS, ALPN dispatch, connection pooling,
and HTTP framing while the client retains its connection guard and wrappers:

```go
base := client.DefaultPooledTransport()
base.TLSClientConfig = destinationTLS // roots, versions, client certificates, pinning
c := client.New(
    client.WithTransport(base),
    client.WithTransportDriver(driver), // implements client.TransportDriver
    client.WithDialTimeout(30*time.Second),
    client.WithoutRetry(), // optional: consumer owns retries
)
defer c.CloseIdleConnections()
```

`TransportDriver.NewTransport(DriverEnv)` receives a cloned TLS configuration,
connection/idle limits and handshake/header timeouts. Every connection must come
from `env.Dial`, including reconnects, fallback, and TLS session resumption. The
driver must honor every non-default TLS setting with `crypto/tls` semantics or
return a construction error. This includes roots, server name, TLS minimum and
maximum versions, ALPN, client certificates and both verification callbacks.
The core always rejects `InsecureSkipVerify`. Direct-route construction happens
in `New` and errors panic; lazy proxy-route construction errors reach the request.

Driver mode rejects base transport settings it cannot honor at construction,
with an error wrapping `ErrDriverUnsupportedTransport`: `Dial` without
`DialContext`, `ProxyConnectHeader` (including an empty non-nil map),
`GetProxyConnectHeader`, `OnProxyConnectResponse`, `DialTLS`, `DialTLSContext`,
`Protocols`, `HTTP2`, `TLSNextProto` (including an empty non-nil map), and nonzero
`MaxResponseHeaderBytes`. These restrictions apply even without SSRF protection
or a configured proxy. If both `Dial` and `DialContext` are set, `DialContext`
takes precedence. Without a driver, these settings retain their standard behavior.

Driver construction leaves the supplied transport unchanged, so a fresh base can
be reused across driver clients. In Go 1.27.4, using or cloning a standard
transport can populate `HTTP2` and `TLSNextProto` automatically. Such transports
are still rejected: the public API cannot distinguish an automatically populated
empty `HTTP2` configuration from an explicit one. Supply a fresh transport for
driver mode. Destination ALPN is captured before internal transport initialization
and copied independently for each route, including a nil `NextProtos` policy.

`TLSClientConfig` is cloned into `DriverEnv.TLS`; connection limits, idle,
TLS handshake, response header and expect-continue timeouts, `DisableKeepAlives`
and `DisableCompression` are passed in `DriverEnv`. `Proxy` and `DialContext`
are consumed by the core connection path (SSRF protection replaces the dialer).
`ForceAttemptHTTP2` controls the standard transport's automatic HTTP/2 setup;
drivers own protocol negotiation. `WriteBufferSize` and `ReadBufferSize` tune
standard transport buffers; drivers own their buffering. These three settings
apply only to the standard HTTP path and are not passed to drivers.

Drivers are **trusted in-process code**, not a sandbox. Go cannot prevent a driver
from opening its own sockets. Audit every connection-opening path in the driver
and its dependencies, and run the exported local-server regression suite:

```go
func TestDriver(t *testing.T) {
    drivertest.Run(t, func(t *testing.T) client.TransportDriver {
        return newDriver(t)
    })
}
```

For each HTTPS request, including retries and redirects, the configured
`ProxyFunc` and proxy policy guard run before transport selection. A bounded
64-entry LRU isolates direct connections and each proxy URL, including user
identity. Eviction and `CloseIdleConnections` close idle connections without
interrupting active requests. Drivers must implement `CloseIdleConnections`.
The core adds no transport replay; the existing retry layer remains above it.
Drivers must not replay requests that may have been processed, with the HTTP/1.1
exception inherited from `net/http`: after certain connection failures on a
**reused** connection, it may resend a request even after writing it if it has no
body (`nil` or `http.NoBody`) or `GetBody`, and uses GET, HEAD, OPTIONS, TRACE
or carries an `Idempotency-Key` or `X-Idempotency-Key` header. Unlike the client's
retry classification above, net/http does not classify PUT/DELETE as idempotent
without such a header; it checks only that the header is present, so a blank or
duplicate key would count — the client refuses such a non-idempotent request with
`ErrAmbiguousIdempotencyKey` before the limiter and the transport. The two scans
differ: net/http looks the header up under its canonical map keys only
(`Idempotency-Key`, `X-Idempotency-Key`), while go-atlas scans every map key ASCII
case-insensitively. A key stored under a non-canonical map key (`idempotency-key`)
therefore counts for go-atlas's eligibility and ambiguity rules but does not make
net/http replay the request on HTTP/1. There is no
transport option to disable this replay; it occurs below the client retry layer and
neither `WithoutRetry` nor `ContextWithoutRetry` prevents it.
This applies to the non-driver client, the conformance reference driver, and
drivers using the standard HTTP/1.1 transport.
An ordinary POST/PATCH without either header is never replayed after it may have
been processed. If nothing was written, net/http may retry it (any request) with no
body or `GetBody`: the server never saw the earlier transmission. Consumed non-rewindable bodies must not be replayed.
On HTTP/2, only requests proven unprocessed by HTTP/2 REFUSED_STREAM or GOAWAY below their stream ID may
be retried with a rewindable body, including when the client uses `WithoutRetry`.
These retries are bounded by the request, not a transmission count: persistent
refusal must return an error promptly when the request context expires or is
canceled, and retrying must stop when the request ends.
HTTP requests continue through the standard guarded transport.

With SSRF protection enabled, driver-mode CONNECT and SOCKS5 tunnels resolve and
check the destination locally and send an approved IP to the proxy. **This is
stricter than the default proxy mode**, where the proxy resolves destination
names: names visible only to a proxy will not resolve locally, and private
addresses need explicit exemptions. The proxy's own address is also guarded.
`WithProxyTLSConfig` configures `crypto/tls` to an HTTPS proxy independently of
destination TLS. `WithDialTimeout` bounds resolution, TCP, proxy TLS and tunnel
negotiation together (30 seconds by default; earlier context deadlines win).
Setup deadlines are cleared on success. `WithoutSSRFProtection` opts out of the
guard; direct and proxy TCP dials then use the base transport's dialer. Without a driver,
existing transport behavior is unchanged.

### Reusable keyed transport pool

`http/client/transportpool.New(selector, transportpool.WithMaxEntries(64))`
returns an `http.RoundTripper`. A `Selector` receives the request context and
returns a key plus a lazy `func() http.RoundTripper` builder. Include every policy
snapshot, route and profile identity in the key. Concurrent misses for one key
build once; builders run serially and must not reenter the pool. Nonpositive
limits use 64. Evicted requests finish on their original transport, with idle
cleanup repeated when their response bodies finish. Always close response bodies.
