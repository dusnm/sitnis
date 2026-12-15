// Package netguard keeps outgoing requests to addresses a user or a
// third party chose (price list files, subscriptions' websites) away
// from the server's own networks: loopback, private and link-local
// addresses, carrier-grade NAT, and anything that isn't global unicast.
// It checks the address actually dialed, after DNS resolution, so a name
// that resolves to 127.0.0.1 is refused too.
package netguard

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"syscall"
)

// ErrPrivate means an address inside the server's own networks was
// refused.
var ErrPrivate = errors.New("not a public address")

// cgnat is the carrier-grade NAT range, not public either.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Public reports whether ip is a public address.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()

	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !cgnat.Contains(ip)
}

// RefusePrivate is a net.Dialer Control that refuses addresses that
// aren't Public, with an error wrapping ErrPrivate.
func RefusePrivate(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}

	ip, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("%w: %q is not an IP address", ErrPrivate, host)
	}

	if !Public(ip) {
		return fmt.Errorf("%w: %s", ErrPrivate, ip.Unmap())
	}

	return nil
}
