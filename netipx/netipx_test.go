// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package netipx

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsPrivate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		ip   string
		want bool
	}{
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"127.0.0.1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"198.18.0.1", true},      // RFC 2544 benchmarking, first /16
		{"198.19.255.254", true},  // RFC 2544 benchmarking, second /16
		{"198.20.0.1", false},     // just past the benchmarking block
		{"192.18.0.1", false},     // public, not the benchmarking block
		{"192.19.255.254", false}, // public, not the benchmarking block
		{"::1", true},
		{"2001:db8::1", true},
		{"2607:f8b0:4004:800::200e", false},
		{"::ffff:10.0.0.1", true},             // IPv4-mapped RFC 1918
		{"::ffff:127.0.0.1", true},            // IPv4-mapped loopback
		{"::ffff:8.8.8.8", false},             // IPv4-mapped public
		{"fe80::1%en0", true},                 // zoned link-local
		{"fd00::1%eth0", true},                // zoned unique-local
		{"2607:f8b0:4004:800::200e%1", false}, // zoned public
	}

	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			t.Parallel()

			addr := netip.MustParseAddr(tt.ip)
			got := IsPrivate(addr)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestIsTrusted(t *testing.T) {
	t.Parallel()

	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}

	tests := []struct {
		ip   string
		want bool
	}{
		{"10.0.0.1", true},
		{"192.168.1.1", false},
		{"8.8.8.8", false},
	}

	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			t.Parallel()

			addr := netip.MustParseAddr(tt.ip)
			got := IsTrusted(addr, trusted)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestInList(t *testing.T) {
	t.Parallel()
	require.False(t, InList(netip.MustParseAddr("1.2.3.4"), nil), "InList with nil prefixes should return false")
}

func TestIsPrivate_SpecialPurposeIPv6(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		addr string
		want bool
	}{
		{"64:ff9b::a9fe:a9fe", true},   // NAT64 well-known prefix → 169.254.169.254
		{"64:ff9b::a00:1", true},       // NAT64 → 10.0.0.1
		{"64:ff9b::7f00:1", true},      // NAT64 → 127.0.0.1
		{"64:ff9b::808:808", false},    // NAT64 → 8.8.8.8
		{"64:ff9b:1::a9fe:a9fe", true}, // RFC 8215 local-use NAT64
		{"64:ff9b:1:ffff::1", true},
		{"::a9fe:a9fe", true}, // deprecated IPv4-compatible
		{"::808:808", true},
		{"3fff::1", true}, // RFC 9637 documentation
		{"5f00::1", true}, // RFC 9602 SRv6 SIDs
		{"fec0::1", true}, // RFC 3879 deprecated site-local
		{"2606:4700:4700::1111", false},
	} {
		t.Run(tc.addr, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, IsPrivate(netip.MustParseAddr(tc.addr)))
		})
	}
}

func TestIsPrivate_SpecialPurposeBoundaries(t *testing.T) {
	t.Parallel()

	// Keep the registry entries explicit so that dropping a production prefix
	// cannot remove its test coverage. Include special-use multicast and
	// deprecated prefixes outside the registries.
	for _, tc := range []struct {
		prefix string
		first  string
		last   string
	}{
		{"0.0.0.0/8", "0.0.0.0", "0.255.255.255"},
		{"0.0.0.0/32", "0.0.0.0", "0.0.0.0"},
		{"10.0.0.0/8", "10.0.0.0", "10.255.255.255"},
		{"100.64.0.0/10", "100.64.0.0", "100.127.255.255"},
		{"127.0.0.0/8", "127.0.0.0", "127.255.255.255"},
		{"169.254.0.0/16", "169.254.0.0", "169.254.255.255"},
		{"172.16.0.0/12", "172.16.0.0", "172.31.255.255"},
		{"192.0.0.0/24", "192.0.0.0", "192.0.0.255"},
		{"192.0.0.0/29", "192.0.0.0", "192.0.0.7"},
		{"192.0.0.8/32", "192.0.0.8", "192.0.0.8"},
		{"192.0.0.170/32", "192.0.0.170", "192.0.0.170"},
		{"192.0.0.171/32", "192.0.0.171", "192.0.0.171"},
		{"192.0.2.0/24", "192.0.2.0", "192.0.2.255"},
		{"192.88.99.0/24", "192.88.99.0", "192.88.99.255"},
		{"192.88.99.2/32", "192.88.99.2", "192.88.99.2"},
		{"192.168.0.0/16", "192.168.0.0", "192.168.255.255"},
		{"198.18.0.0/15", "198.18.0.0", "198.19.255.255"},
		{"198.51.100.0/24", "198.51.100.0", "198.51.100.255"},
		{"203.0.113.0/24", "203.0.113.0", "203.0.113.255"},
		{"224.0.0.0/4", "224.0.0.0", "239.255.255.255"},
		{"240.0.0.0/4", "240.0.0.0", "255.255.255.255"},
		{"255.255.255.255/32", "255.255.255.255", "255.255.255.255"},
		{"::/128", "::", "::"},
		{"::1/128", "::1", "::1"},
		{"::/96", "::", "::ffff:ffff"},
		{"::ffff:0:0/96", "::ffff:0.0.0.0", "::ffff:255.255.255.255"},
		{"64:ff9b:1::/48", "64:ff9b:1::", "64:ff9b:1:ffff:ffff:ffff:ffff:ffff"},
		{"100::/64", "100::", "100::ffff:ffff:ffff:ffff"},
		{"100:0:0:1::/64", "100:0:0:1::", "100::1:ffff:ffff:ffff:ffff"},
		{"2001::/23", "2001::", "2001:1ff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"2001::/32", "2001::", "2001:0:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"2001:2::/48", "2001:2::", "2001:2:0:ffff:ffff:ffff:ffff:ffff"},
		{"2001:10::/28", "2001:10::", "2001:1f:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"2001:db8::/32", "2001:db8::", "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"2002::/16", "2002::", "2002:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"3fff::/20", "3fff::", "3fff:fff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"5f00::/16", "5f00::", "5f00:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"fc00::/7", "fc00::", "fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"fe80::/10", "fe80::", "febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"fec0::/10", "fec0::", "feff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"ff00::/8", "ff00::", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
	} {
		t.Run(tc.prefix, func(t *testing.T) {
			t.Parallel()

			for _, edge := range []string{tc.first, tc.last} {
				addr := netip.MustParseAddr(edge)
				require.True(t, IsPrivate(addr), "%s", addr)

				if addr.Is4() {
					require.True(t, IsPrivate(netip.MustParseAddr("::ffff:"+edge)), "mapped %s", addr)
					require.True(t, IsPrivate(netip.MustParseAddr("64:ff9b::"+edge)), "NAT64 %s", addr)
				}
			}
		})
	}
}
