// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package client_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sony/gobreaker/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/altessa-s/go-atlas-net/httpx"

	httpclient "github.com/altessa-s/go-atlas-net/http/client"
)

// recordingObserver records every event it receives.
type recordingObserver struct {
	mu       sync.Mutex
	breakers httpclient.Breakers
	done     []httpclient.RequestEvent
	retries  []httpclient.AttemptEvent
	rejected []httpclient.AttemptEvent
	states   []httpclient.BreakerStateEvent
}

func (o *recordingObserver) Attach(b httpclient.Breakers) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.breakers = b
}

func (o *recordingObserver) RequestDone(e httpclient.RequestEvent) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.done = append(o.done, e)
}

func (o *recordingObserver) Retry(e httpclient.AttemptEvent) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.retries = append(o.retries, e)
}

func (o *recordingObserver) BreakerRejected(e httpclient.AttemptEvent) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.rejected = append(o.rejected, e)
}

func (o *recordingObserver) BreakerStateChanged(e httpclient.BreakerStateEvent) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.states = append(o.states, e)
}

func statusTransport(status int) http.RoundTripper {
	return httpx.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	})
}

func observeGet(t *testing.T, c *http.Client, url string) error {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)

	resp, err := c.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	return err
}

func TestObserver_AttachAndRequestDone(t *testing.T) {
	t.Parallel()

	obs := &recordingObserver{}
	c := httpclient.New(
		httpclient.WithoutSSRFProtection(),
		httpclient.WithClient(&http.Client{Transport: statusTransport(http.StatusOK)}),
		httpclient.WithObserver(obs),
		httpclient.WithCircuitBreakerSettings("api.test", &httpclient.CircuitBreakerSettings{}),
	)
	require.NotNil(t, obs.breakers, "New must attach the breaker view")
	require.Equal(t, []string{"api.test"}, obs.breakers.ConfiguredHosts())

	require.NoError(t, observeGet(t, c, "http://api.test:8080/x"))

	require.Len(t, obs.done, 1)
	e := obs.done[0]
	require.Equal(t, http.MethodGet, e.Method)
	require.Equal(t, "api.test", e.Host)
	require.Equal(t, "2xx", e.StatusClass)
	require.Zero(t, e.Retries)
	require.False(t, e.Failed)
	require.Positive(t, e.Duration)
	require.Empty(t, obs.retries)
}

func TestObserver_RetriesAndFailure(t *testing.T) {
	t.Parallel()

	obs := &recordingObserver{}
	c := httpclient.New(
		httpclient.WithoutSSRFProtection(),
		httpclient.WithClient(&http.Client{Transport: statusTransport(http.StatusServiceUnavailable)}),
		httpclient.WithObserver(obs),
		httpclient.WithRetryMax(2),
		httpclient.WithRetryWait(time.Millisecond, time.Millisecond),
		// Keep the breaker out of the way: one failure ratio trip would stop retries.
		httpclient.WithCircuitBreakerSettings("api.test", &httpclient.CircuitBreakerSettings{
			ReadyToTrip: func(gobreaker.Counts) bool { return false },
		}),
	)

	require.Error(t, observeGet(t, c, "http://api.test/x"))

	require.Len(t, obs.retries, 2)
	require.Equal(t, httpclient.AttemptEvent{Method: http.MethodGet, Host: "api.test"}, obs.retries[0])
	require.Len(t, obs.done, 1)
	require.Equal(t, "5xx", obs.done[0].StatusClass)
	require.Equal(t, 2, obs.done[0].Retries)
	require.True(t, obs.done[0].Failed)
}

// TestObserver_WithoutRetryFailure checks that a request failing under the
// pass-through policy of WithoutRetry is reported as failed — a transport
// error and an oversized response alike — while an HTTP error status handed
// back unchanged is not.
func TestObserver_WithoutRetryFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		transport http.RoundTripper
		opts      []httpclient.Option
		wantErr   bool
		failed    bool
	}{
		{
			name: "transport error",
			transport: httpx.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("connection refused")
			}),
			wantErr: true,
			failed:  true,
		},
		{
			name: "oversized response",
			transport: httpx.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					Body:          io.NopCloser(strings.NewReader(strings.Repeat("x", 64))),
					ContentLength: 64,
					Request:       req,
				}, nil
			}),
			opts:    []httpclient.Option{httpclient.WithMaxResponseSize(8)},
			wantErr: true,
			failed:  true,
		},
		{
			name:      "error status passed through",
			transport: statusTransport(http.StatusServiceUnavailable),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			obs := &recordingObserver{}
			opts := append([]httpclient.Option{
				httpclient.WithoutSSRFProtection(),
				httpclient.WithClient(&http.Client{Transport: tt.transport}),
				httpclient.WithObserver(obs),
				httpclient.WithoutRetry(),
			}, tt.opts...)
			c := httpclient.New(opts...)

			err := observeGet(t, c, "http://api.test/x")
			require.Equal(t, tt.wantErr, err != nil, "err = %v", err)
			require.Len(t, obs.done, 1)
			require.Equal(t, tt.failed, obs.done[0].Failed, "the observer sees what the caller sees")
			require.Zero(t, obs.done[0].Retries)
		})
	}
}

// TestObserver_BreakerEvents checks that a breaker rejection is reported
// exactly once whatever the retry policy, including those that pass the
// error through unclassified (WithoutRetry, a custom pass-through policy).
func TestObserver_BreakerEvents(t *testing.T) {
	t.Parallel()

	passThrough := func(context.Context, *http.Response, error) (bool, error) { return false, nil }

	policies := map[string]httpclient.Option{
		"default":      httpclient.WithRetryMax(0),
		"no retry":     httpclient.WithoutRetry(),
		"pass-through": httpclient.WithRetryPolicyHandler(passThrough),
	}
	for name, policy := range policies {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			obs := &recordingObserver{}
			c := httpclient.New(
				httpclient.WithoutSSRFProtection(),
				httpclient.WithClient(&http.Client{Transport: httpx.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
					return nil, errors.New("connection refused")
				})}),
				httpclient.WithObserver(obs),
				policy,
				httpclient.WithBreakerTimeout(time.Hour),
			)

			for range httpclient.DefaultBreakerMinRequests {
				require.Error(t, observeGet(t, c, "http://down.test/"))
			}

			err := observeGet(t, c, "http://down.test/")
			require.True(t, httpclient.IsCircuitBreakerOpen(err), "err = %v", err)

			obs.mu.Lock()
			defer obs.mu.Unlock()

			require.Equal(t, []httpclient.AttemptEvent{{Method: http.MethodGet, Host: "down.test"}}, obs.rejected,
				"one rejection, reported once")
			require.Len(t, obs.states, 1)
			require.Equal(t, "down.test", obs.states[0].Host)
			require.Equal(t, gobreaker.StateClosed, obs.states[0].From)
			require.Equal(t, gobreaker.StateOpen, obs.states[0].To)
			require.Equal(t, []gobreaker.State{gobreaker.StateOpen}, obs.breakers.States())
			require.True(t, obs.done[len(obs.done)-1].Failed, "the rejected request failed")
		})
	}
}

// TestWithoutCircuitBreaker sends every request to the transport however often it fails: no breaker rejects one, not
// even a host with explicit settings, the observer sees no breaker event, the breakers stay closed and transport errors
// keep their redaction. The same client with breakers rejects requests, which shows the failures do trip a breaker.
func TestWithoutCircuitBreaker(t *testing.T) {
	t.Parallel()

	const attempts = 20

	for _, disabled := range []bool{true, false} {
		var calls, predicateCalls, stateChanges atomic.Int64

		cause := &os.SyscallError{Syscall: "read", Err: io.ErrUnexpectedEOF}

		transport := httpx.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			calls.Add(1)

			if req.URL.Host == "replies.test" {
				return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader("busy")), Request: req}, nil
			}

			return nil, fmt.Errorf("read failed for secret-token: %w", cause)
		})
		observer := &recordingObserver{}
		opts := []httpclient.Option{
			httpclient.WithoutSSRFProtection(), httpclient.WithClient(&http.Client{Transport: transport}),
			httpclient.WithoutRetry(), httpclient.WithObserver(observer), httpclient.WithBreakerTimeout(time.Hour),
			httpclient.WithBreakerIsSuccessful(func(err error) bool {
				predicateCalls.Add(1)
				return err == nil
			}),
			httpclient.WithCircuitBreakerSettings("configured.test", &httpclient.CircuitBreakerSettings{
				Timeout:     time.Hour,
				ReadyToTrip: func(gobreaker.Counts) bool { return true },
				OnStateChange: func(string, gobreaker.State, gobreaker.State) {
					stateChanges.Add(1)
				},
			}),
		}

		if disabled {
			opts = append(opts, httpclient.WithoutCircuitBreaker())
		}

		c := httpclient.New(opts...)

		var rejected int

		for i := range attempts {
			host := []string{"down.test", "configured.test"}[i%2]
			err := observePost(t, c, "http://"+host+"/")
			require.Error(t, err)
			require.NotContains(t, err.Error(), "secret-token")

			if disabled {
				require.ErrorIs(t, err, cause)

				var got *os.SyscallError

				require.ErrorAs(t, err, &got)
				require.Same(t, cause, got)
			}

			if httpclient.IsCircuitBreakerOpen(err) {
				rejected++
			}
		}

		if !disabled {
			require.Positive(t, rejected, "the failures trip a breaker")
			require.Less(t, calls.Load(), int64(attempts))
			require.Positive(t, predicateCalls.Load())
			require.Positive(t, stateChanges.Load())

			continue
		}

		require.Zero(t, rejected)
		require.Equal(t, int64(attempts), calls.Load())
		require.Zero(t, predicateCalls.Load())
		require.Zero(t, stateChanges.Load())

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://replies.test/", nil)
		require.NoError(t, err)

		resp, err := c.Do(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, "busy", string(body))
		require.NoError(t, resp.Body.Close())

		observer.mu.Lock()
		defer observer.mu.Unlock()

		require.Empty(t, observer.rejected)
		require.Empty(t, observer.states)
		require.Len(t, observer.done, attempts+1)
		require.NotNil(t, observer.breakers)

		require.Equal(t, []gobreaker.State{gobreaker.StateClosed}, observer.breakers.States())
		require.Equal(t, gobreaker.StateClosed, observer.breakers.HostState("configured.test"))
		require.Empty(t, observer.breakers.ConfiguredHosts())
	}
}

func TestWithoutCircuitBreakerDownstreamRejection(t *testing.T) {
	t.Parallel()

	const retries = httpclient.DefaultBreakerMinRequests + 1

	policies := []struct {
		name   string
		option httpclient.Option
		calls  int
	}{
		{name: "without retry", option: httpclient.WithoutRetry(), calls: 1},
		{name: "built-in policy", calls: retries + 1},
		{name: "default handler", option: httpclient.WithRetryPolicyHandler(httpclient.DefaultRetryPolicy), calls: retries + 1},
		{
			name: "delegating handler",
			option: httpclient.WithRetryPolicyHandler(func(ctx context.Context, resp *http.Response, err error) (bool, error) {
				return httpclient.DefaultRetryPolicy(ctx, resp, err)
			}),
			calls: retries + 1,
		},
	}
	for _, sentinel := range []error{gobreaker.ErrOpenState, gobreaker.ErrTooManyRequests} {
		for _, policy := range policies {
			t.Run(fmt.Sprintf("%s/%s", sentinel, policy.name), func(t *testing.T) {
				var calls int

				cause := fmt.Errorf("downstream breaker: %w", sentinel)
				transport := httpx.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
					calls++
					return nil, cause
				})
				observer := &recordingObserver{}

				opts := []httpclient.Option{
					httpclient.WithoutSSRFProtection(), httpclient.WithClient(&http.Client{Transport: transport}),
					httpclient.WithoutCircuitBreaker(), httpclient.WithObserver(observer),
					httpclient.WithRetryMax(retries), httpclient.WithRetryWait(time.Nanosecond, time.Nanosecond),
				}
				if policy.option != nil {
					opts = append(opts, policy.option)
				}

				c := httpclient.New(opts...)
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://downstream.test/", nil)
				require.NoError(t, err)

				_, err = c.Do(req)
				require.Error(t, err)
				assert.Empty(t, observer.rejected)
				assert.ErrorIs(t, err, cause)
				assert.ErrorIs(t, err, sentinel)
				assert.True(t, httpclient.IsCircuitBreakerOpen(err))
				assert.Nil(t, httpclient.IsCircuitBreakerError(err))
				assert.Equal(t, policy.calls, calls)

				if policy.calls > 1 {
					var exhausted *httpclient.RetryExhaustedError

					assert.ErrorAs(t, err, &exhausted)
				}
			})
		}
	}
}

func TestWithoutCircuitBreakerBoundsTransportError(t *testing.T) {
	t.Parallel()

	causes := make([]error, 1025)
	for i := range causes {
		causes[i] = io.ErrUnexpectedEOF
	}

	cause := errors.Join(causes...)
	transport := httpx.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return nil, cause
	})
	c := httpclient.New(
		httpclient.WithoutSSRFProtection(), httpclient.WithClient(&http.Client{Transport: transport}),
		httpclient.WithoutCircuitBreaker(), httpclient.WithoutRetry(),
	)
	err := observePost(t, c, "http://downstream.test/")
	require.ErrorIs(t, err, httpclient.ErrUninspectableCause)
	require.NotErrorIs(t, err, io.ErrUnexpectedEOF)
}

func observePost(t *testing.T, c *http.Client, url string) error {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader("body"))
	require.NoError(t, err)

	resp, err := c.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	return err
}
