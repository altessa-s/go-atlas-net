// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package limiters

import (
	"net/netip"

	"github.com/altessa-s/go-atlas-net/egressrule"
)

// HostKey returns the canonical limiter key of a request host, so that every
// spelling of one destination shares one budget. A host name is lower-cased,
// stripped of one trailing dot and, when internationalized, converted to its
// ASCII (punycode) form, as [egressrule.NormalizeHost] does; "Victim.COM",
// "victim.com." and an IDNA spelling of the same name map to one key. An IP
// literal is written in its canonical text form (brackets removed, IPv6
// lower-cased and compressed, the zone kept), and an IPv4 literal is returned
// unchanged. The argument is a host without a port, as returned by
// [net/url.URL.Hostname].
//
// [RoundTripper] keys every request with HostKey. Limiters that partition by
// host outside a RoundTripper should key with it too.
func HostKey(host string) string {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.String()
	}

	return egressrule.NormalizeHost(host)
}
