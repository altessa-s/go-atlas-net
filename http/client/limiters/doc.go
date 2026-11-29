// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package limiters provides a pluggable rate limiting layer for HTTP clients.
//
// Implement the [RequestsLimiter] interface with any rate limiting strategy
// (token bucket, sliding window, etc.) and wrap an existing
// [net/http.RoundTripper] with [NewRoundTripper] to enforce per-host request
// limits at the transport level. The resulting [RoundTripper] is safe for
// concurrent use and integrates transparently with the resilient client in the
// parent [github.com/altessa-s/go-atlas-net/http/client] package via
// [client.WithLimiter].
//
// Requests are keyed by the canonical host ([HostKey]), so every spelling of a
// destination (case, trailing dot, IDNA form) shares one budget.
//
// A denial is returned as a [*RateLimitError] wrapping the limiter's error;
// it matches [ErrRateLimited] through errors.Is.
//
// [Func] adapts a plain function and [Chain] combines limiters (consulted in
// order, stopping at the first refusal). The hostpacer subpackage provides a
// waiting per-host limiter.
//
// Example:
//
//	rt := limiters.NewRoundTripper(http.DefaultTransport, myLimiter)
//	client := &http.Client{Transport: rt}
package limiters
