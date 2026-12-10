package httpclient

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// InsecureTransport skips certificate verification only for the specified server origin.
func InsecureTransport(serverURL string, verified http.RoundTripper) http.RoundTripper {
	origin, _ := url.Parse(serverURL)
	if verified == nil {
		verified = http.DefaultTransport
	}
	base, ok := verified.(*http.Transport)
	if !ok {
		// Custom transports retain control of their own TLS policy and configuration.
		return verified
	}
	return &originTLSTransport{
		origin: origin, verified: verified, base: base.Clone(),
		transports: make(map[string]*http.Transport),
	}
}

type originTLSTransport struct {
	origin     *url.URL
	verified   http.RoundTripper
	base       *http.Transport
	mu         sync.Mutex
	transports map[string]*http.Transport
}

func (t *originTLSTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.origin != nil && req.URL.Scheme == t.origin.Scheme && strings.EqualFold(req.URL.Host, t.origin.Host) {
		var proxyURL *url.URL
		if t.base.Proxy != nil {
			var err error
			proxyURL, err = t.base.Proxy(req)
			if err != nil {
				return nil, err
			}
		}
		return t.transportFor(proxyURL).RoundTrip(req)
	}
	return t.verified.RoundTrip(req)
}

func (t *originTLSTransport) transportFor(proxyURL *url.URL) *http.Transport {
	key := ""
	if proxyURL != nil {
		key = proxyURL.String()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if transport := t.transports[key]; transport != nil {
		return transport
	}
	transport := t.base.Clone()
	transport.Proxy = http.ProxyURL(proxyURL)
	transport.TLSClientConfig = cloneTLSConfig(t.base.TLSClientConfig)
	transport.TLSClientConfig.InsecureSkipVerify = true // Explicit opt-in for the selected TeamCity origin.
	if proxyURL != nil && proxyURL.Scheme == "https" {
		proxyTLS := cloneTLSConfig(t.base.TLSClientConfig)
		proxyTLS.InsecureSkipVerify = false
		proxyTLS.ServerName = proxyURL.Hostname()
		proxyTLS.NextProtos = []string{"http/1.1"}
		// DialTLSContext handles the proxy; Transport handles TLS inside CONNECT separately.
		transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			dial := t.base.DialContext
			if dial == nil {
				dial = (&net.Dialer{}).DialContext
			}
			conn, err := dial(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			if timeout := t.base.TLSHandshakeTimeout; timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, timeout)
				defer cancel()
			}
			tlsConn := tls.Client(conn, proxyTLS)
			if err := tlsConn.HandshakeContext(ctx); err != nil {
				_ = conn.Close()
				return nil, err
			}
			return tlsConn, nil
		}
	}
	t.transports[key] = transport
	return transport
}

// CloseIdleConnections closes idle connections in both verified and origin-specific transports.
func (t *originTLSTransport) CloseIdleConnections() {
	if closer, ok := t.verified.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, transport := range t.transports {
		transport.CloseIdleConnections()
	}
}

func cloneTLSConfig(config *tls.Config) *tls.Config {
	if config == nil {
		return &tls.Config{}
	}
	return config.Clone()
}
