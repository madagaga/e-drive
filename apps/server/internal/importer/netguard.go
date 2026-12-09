package importer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// ErrBlockedAddress is returned when a download would reach a private, loopback, link-local or otherwise
// non-public address (PLAN 7.10: SSRF).
var ErrBlockedAddress = fmt.Errorf("the address is not a public one: %w", domain.ErrInvalid)

// Resolver looks a host name up (net.DefaultResolver when nil in Config); tests replace it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// blockedPrefixes are the ranges that netip.Addr does not classify itself.
var blockedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8",       // "this network"
		"100.64.0.0/10",   // carrier-grade NAT, also Tailscale
		"192.0.0.0/24",    // IETF protocol assignments
		"192.0.2.0/24",    // documentation
		"198.18.0.0/15",   // benchmarking
		"198.51.100.0/24", // documentation
		"203.0.113.0/24",  // documentation
		"240.0.0.0/4",     // reserved
		"64:ff9b::/96",    // NAT64: checked through the embedded address below as well
		"100::/64",        // discard-only
		"2001:db8::/32",   // documentation
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// PublicOnly is the default address policy: it refuses everything that is not a public unicast address.
func PublicOnly(a netip.Addr) error {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsMulticast() || a.IsUnspecified() || a.IsInterfaceLocalMulticast() {
		return fmt.Errorf("%s: %w", a, ErrBlockedAddress)
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return fmt.Errorf("%s: %w", a, ErrBlockedAddress)
		}
	}
	if a.Is6() { // 6to4 and NAT64 addresses embed an IPv4 address: it must be public too
		b := a.As16()
		if b[0] == 0x20 && b[1] == 0x02 {
			if e := netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}); PublicOnly(e) != nil {
				return fmt.Errorf("%s: %w", a, ErrBlockedAddress)
			}
		}
	}
	return nil
}

// guardedDialer resolves a host and connects to one of its addresses, after checking all of them. The address that
// was checked is the one dialed: no second resolution that could answer differently.
type guardedDialer struct {
	resolver Resolver
	policy   func(netip.Addr) error
	dialer   net.Dialer
}

func (g *guardedDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	var addrs []netip.Addr
	if ip, perr := netip.ParseAddr(host); perr == nil {
		addrs = []netip.Addr{ip}
	} else {
		addrs, err = g.resolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", host, err)
		}
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("resolve %s: no address", host)
	}
	// Every address must be acceptable: a name that also points inside the network is refused as a whole.
	for _, a := range addrs {
		if err := g.policy(a); err != nil {
			return nil, err
		}
	}
	var last error
	for _, a := range addrs {
		c, err := g.dialer.DialContext(ctx, network, net.JoinHostPort(a.Unmap().String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, last
}

// maxRedirects is how many redirections a download follows.
const maxRedirects = 5

// ValidateURL checks an address the user gave for a download: an absolute https URL (http when allowHTTP is set)
// with a host, without credentials.
func ValidateURL(raw string, allowHTTP bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("the address is not valid: %w", domain.ErrInvalid)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !allowHTTP {
			return nil, fmt.Errorf("only https addresses are accepted: %w", domain.ErrInvalid)
		}
	default:
		return nil, fmt.Errorf("only https addresses are accepted: %w", domain.ErrInvalid)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("the address has no host: %w", domain.ErrInvalid)
	}
	if u.User != nil {
		return nil, fmt.Errorf("the address must not contain a user name or a password: %w", domain.ErrInvalid)
	}
	return u, nil
}

// newClient builds the HTTP client of the downloads: no proxy (it would bypass the address checks), the guarded
// dialer for every connection (so every redirection is checked again), a bounded number of redirections that may
// not leave https, and timeouts for everything but the transfer itself (stalls are caught by the reader).
func newClient(resolver Resolver, policy func(netip.Addr) error, allowHTTP bool) *http.Client {
	gd := &guardedDialer{resolver: resolver, policy: policy, dialer: net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}}
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           gd.DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 45 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          2,
	}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("too many redirections")
			}
			if _, err := ValidateURL(req.URL.String(), allowHTTP); err != nil {
				return err
			}
			if strings.EqualFold(via[0].URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
				return errors.New("a redirection to http is refused")
			}
			return nil
		},
	}
}
