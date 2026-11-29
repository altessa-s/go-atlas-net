// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package limiters_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/altessa-s/go-atlas-net/http/client/limiters"
	"github.com/altessa-s/go-atlas-net/httpx"
)

func TestHostKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		host string
		want string
	}{
		{"lower_case", "victim.com", "victim.com"},
		{"upper_case", "VICTIM.com", "victim.com"},
		{"mixed_case", "Victim.Com", "victim.com"},
		{"trailing_dot", "victim.com.", "victim.com"},
		{"upper_and_dot", "VICTIM.COM.", "victim.com"},
		{"idna_unicode", "bücher.example", "xn--bcher-kva.example"},
		{"idna_unicode_upper", "BÜCHER.example.", "xn--bcher-kva.example"},
		{"idna_punycode", "xn--bcher-kva.example", "xn--bcher-kva.example"},
		{"ipv4_unchanged", "203.0.113.7", "203.0.113.7"},
		{"ipv6_unchanged", "2001:db8::1", "2001:db8::1"},
		{"ipv6_upper", "2001:DB8::A", "2001:db8::a"},
		{"ipv6_expanded", "2001:0db8:0000:0000:0000:0000:0000:0001", "2001:db8::1"},
		{"ipv6_zone", "fe80::1%eth0", "fe80::1%eth0"},
		{"empty", "", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.want, limiters.HostKey(tc.host))
		})
	}
}

// recorder is a limiter that records the keys it is asked about.
type recorder struct {
	mu   sync.Mutex
	keys []string
}

func (r *recorder) Allow(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.keys = append(r.keys, key)

	return nil
}

func TestRoundTripper_HostVariantsShareKey(t *testing.T) {
	t.Parallel()

	rec := &recorder{}
	next := httpx.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK}, nil
	})
	client := &http.Client{Transport: limiters.NewRoundTripper(next, rec)}

	urls := []string{
		"http://victim.com/a",
		"http://VICTIM.com/a",
		"http://victim.com./a",
		"http://Victim.Com:8080/a",
		"https://VICTIM.COM./a",
	}

	for _, u := range urls {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
		require.NoError(t, err)

		resp, err := client.Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	}

	require.Len(t, rec.keys, len(urls))

	for _, key := range rec.keys {
		require.Equal(t, "victim.com", key)
	}
}

func TestRoundTripper_IPLiteralKeys(t *testing.T) {
	t.Parallel()

	rec := &recorder{}
	next := httpx.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK}, nil
	})
	client := &http.Client{Transport: limiters.NewRoundTripper(next, rec)}

	for _, u := range []string{"http://203.0.113.7/", "http://[2001:DB8::1]:8443/", "http://[2001:db8::1]/"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
		require.NoError(t, err)

		resp, err := client.Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	}

	require.Equal(t, []string{"203.0.113.7", "2001:db8::1", "2001:db8::1"}, rec.keys)
}
