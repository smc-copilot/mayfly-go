package remote

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

const allowedCIDRsEnv = "MAYFLY_WEKNORA_ALLOWED_CIDRS"

var blockedRanges = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("100.100.100.200/32"),
	netip.MustParsePrefix("fd00:ec2::254/128"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

var (
	sharedIPv4 = netip.MustParsePrefix("100.64.0.0/10")
	publicIPv6 = netip.MustParsePrefix("2000::/3")
)

type destinationPolicy struct {
	allowed         []netip.Prefix
	requireExplicit bool
}

func newDestination(raw string) (url.URL, destinationPolicy, error) {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || parsed.Hostname() == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.User != nil || parsed.ForceQuery || parsed.RawQuery != "" ||
		strings.Contains(raw, "#") || parsed.RawPath != "" || parsed.Opaque != "" ||
		strings.ContainsAny(parsed.Path, "\\%?#") || strings.Contains(parsed.Host, "%") {
		return url.URL{}, destinationPolicy{}, errUnexpected
	}
	parsed.Path = strings.TrimSuffix(parsed.Path, "/")
	if parsed.Path != "" && path.Clean(parsed.Path) != parsed.Path {
		return url.URL{}, destinationPolicy{}, errUnexpected
	}
	if port := parsed.Port(); port != "" {
		n, parseErr := strconv.ParseUint(port, 10, 16)
		if parseErr != nil || n == 0 {
			return url.URL{}, destinationPolicy{}, errUnexpected
		}
	}
	policy := destinationPolicy{requireExplicit: parsed.Scheme == "http"}
	for cidr := range strings.SplitSeq(os.Getenv(allowedCIDRsEnv), ",") {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil || prefix.Addr().Is4In6() {
			return url.URL{}, destinationPolicy{}, errUnexpected
		}
		policy.allowed = append(policy.allowed, prefix.Masked())
	}
	if ip, err := netip.ParseAddr(parsed.Hostname()); err == nil && !policy.permits(ip) {
		return url.URL{}, destinationPolicy{}, errNetworkDenied
	}
	return *parsed, policy, nil
}

func (p destinationPolicy) permits(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.Zone() != "" {
		return false
	}
	for _, blocked := range blockedRanges {
		if blocked.Contains(ip) {
			return false
		}
	}
	for _, prefix := range p.allowed {
		if prefix.Contains(ip) {
			return true
		}
	}
	return !p.requireExplicit && !ip.IsPrivate() && !sharedIPv4.Contains(ip) &&
		(ip.Is4() || publicIPv6.Contains(ip))
}

func (p destinationPolicy) transport() *http.Transport {
	dialer := net.Dialer{Timeout: 5 * time.Second}
	return &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, errUnexpected
			}
			// Resolve once per connection and dial only the validated IP, so the
			// credential never follows a second DNS answer or an ambient proxy.
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, errFailed
			}
			for _, ip := range ips {
				if !p.permits(ip) {
					return nil, errNetworkDenied
				}
			}
			for _, ip := range ips {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
				if err == nil {
					return conn, nil
				}
			}
			return nil, errFailed
		},
		// Use the TLS defaults to verify both the public certificate chain and
		// the original destination host, even though we dial the resolved IP.
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  8 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		MaxConnsPerHost:        4,
		MaxIdleConnsPerHost:    2,
		IdleConnTimeout:        20 * time.Second,
	}
}
