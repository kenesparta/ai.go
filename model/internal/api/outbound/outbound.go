package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var (
	ErrSchemeNotHTTPS = errors.New("outbound url must use https")
	ErrHostNotAllowed = errors.New("outbound host is not in allowlist")
	ErrNonPublicIP    = errors.New("outbound address is not public unicast")
	ErrInvalidTarget  = errors.New("invalid outbound url")
)

var (
	prefixCGNAT      = netip.MustParsePrefix("100.64.0.0/10")
	prefixIETFProto  = netip.MustParsePrefix("192.0.0.0/24")
	prefixTestNet1   = netip.MustParsePrefix("192.0.2.0/24")
	prefixTestNet2   = netip.MustParsePrefix("198.51.100.0/24")
	prefixTestNet3   = netip.MustParsePrefix("203.0.113.0/24")
	prefixBenchmark  = netip.MustParsePrefix("198.18.0.0/15")
	prefixReservedV4 = netip.MustParsePrefix("240.0.0.0/4")
	prefixBroadcast  = netip.MustParsePrefix("255.255.255.255/32")
	prefixZeroNet    = netip.MustParsePrefix("0.0.0.0/8")

	prefixNAT64     = netip.MustParsePrefix("64:ff9b::/96")
	prefixNAT64Loc  = netip.MustParsePrefix("64:ff9b:1::/48")
	prefixDiscardV6 = netip.MustParsePrefix("100::/64")
	prefixDocV6     = netip.MustParsePrefix("2001:db8::/32")
	prefixBenchV6   = netip.MustParsePrefix("2001:2::/48")
	prefixOrchidV6  = netip.MustParsePrefix("2001:10::/28")
	prefixOrchid2V6 = netip.MustParsePrefix("2001:20::/28")
	prefixTeredoV6  = netip.MustParsePrefix("2001::/32")
	prefix6to4V6    = netip.MustParsePrefix("2002::/16")
	prefixGlobalV6  = netip.MustParsePrefix("2000::/3")
)

// IsPublicAddr applies a conservative IANA public-unicast policy, unmapping IPv4-mapped IPv6
// and checking embedded IPv4 addresses inside well-known NAT64 prefixes (VUL-36).
func IsPublicAddr(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	if addr.Is4() {
		if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
			return false
		}
		for _, blocked := range []netip.Prefix{
			prefixZeroNet, prefixCGNAT, prefixIETFProto,
			prefixTestNet1, prefixTestNet2, prefixTestNet3,
			prefixBenchmark, prefixReservedV4, prefixBroadcast,
		} {
			if blocked.Contains(addr) {
				return false
			}
		}
		return true
	}

	if prefixNAT64.Contains(addr) {
		raw := addr.As16()
		embedded := netip.AddrFrom4([4]byte{raw[12], raw[13], raw[14], raw[15]})
		return IsPublicAddr(embedded)
	}
	if !prefixGlobalV6.Contains(addr) {
		return false
	}
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	for _, blocked := range []netip.Prefix{
		prefixNAT64Loc, prefixDiscardV6, prefixDocV6,
		prefixBenchV6, prefixOrchidV6, prefixOrchid2V6,
		prefixTeredoV6, prefix6to4V6,
	} {
		if blocked.Contains(addr) {
			return false
		}
	}
	return true
}

// ValidateTarget checks that rawURL uses https, has no embedded userinfo, and targets an allowed host.
func ValidateTarget(rawURL string, allowedHosts map[string]struct{}) (*url.URL, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, ErrInvalidTarget
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, ErrSchemeNotHTTPS
	}
	host := strings.ToLower(u.Hostname())
	if _, ok := allowedHosts[host]; !ok {
		return nil, ErrHostNotAllowed
	}
	return u, nil
}

// NewSafeClient returns an HTTP client whose dialer enforces IsPublicAddr right before connect
// and never follows redirects (VUL-36, ADP-27).
func NewSafeClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("outbound split host/port: %w", err)
			}
			addr, err := netip.ParseAddr(host)
			if err != nil || !IsPublicAddr(addr) {
				return ErrNonPublicIP
			}
			return nil
		},
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          50,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		Proxy:                 nil,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// SendTrackingWebhook validates rawURL against allowedHosts and sends a bounded HTTPS request.
func SendTrackingWebhook(ctx context.Context, client *http.Client, rawURL string, allowedHosts map[string]struct{}) (*http.Response, error) {
	u, err := ValidateTarget(rawURL, allowedHosts)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), nil)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}
