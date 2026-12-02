package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInsecureTLSIsExplicitAndClientScoped(t *testing.T) {
	t.Parallel()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"versionMajor":2026,"versionMinor":2}`)
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)

	for _, skip := range []bool{false, true, false} {
		client := NewClient(server.URL, "token", WithInsecureTLS(skip))
		defer client.HTTPClient.CloseIdleConnections()
		info, err := client.GetServer()
		if skip {
			require.NoError(t, err)
			assert.Equal(t, 2026, info.VersionMajor)
		} else {
			require.ErrorContains(t, err, "certificate")
		}
	}
}

func TestInsecureTLSDoesNotTrustCrossOriginRedirects(t *testing.T) {
	t.Parallel()
	destination := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("an unrelated server with an untrusted certificate must not receive the request")
	}))
	destination.Config.ErrorLog = log.New(io.Discard, "", 0)
	destination.StartTLS()
	t.Cleanup(destination.Close)
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusFound)
	}))
	t.Cleanup(origin.Close)

	client := NewClient(origin.URL, "token", WithInsecureTLS(true))
	defer client.HTTPClient.CloseIdleConnections()
	_, err := client.GetServer()
	require.ErrorContains(t, err, "certificate")
}

func TestInsecureTLSPreservesPEMFallback(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		alreadyActive bool
		untrusted     bool
	}{
		{name: "switches to PEM for proxy verification"},
		{name: "preserves active PEM fallback", alreadyActive: true},
		{name: "rejects proxy not trusted by either verifier", untrusted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"versionMajor":2026,"versionMinor":2}`)
			}))
			t.Cleanup(origin.Close)
			var connects, credentials atomic.Int32
			proxy := newTLSFallbackProxy(t, &connects, &credentials)
			proxyURL, err := url.Parse(proxy.URL)
			require.NoError(t, err)
			proxyURL.User = url.UserPassword("test-user", "dummy-password")
			base := http.DefaultTransport.(*http.Transport).Clone()
			base.Proxy = http.ProxyURL(proxyURL)
			base.TLSClientConfig = &tls.Config{RootCAs: x509.NewCertPool()}
			platform := base.Clone()
			var platformDials atomic.Int32
			platform.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				platformDials.Add(1)
				return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
			}
			pem := base.Clone()
			pem.TLSClientConfig.RootCAs = x509.NewCertPool()
			t.Cleanup(platform.CloseIdleConnections)
			t.Cleanup(pem.CloseIdleConnections)
			if !tc.untrusted {
				pem.TLSClientConfig.RootCAs.AddCert(proxy.Certificate())
			}
			fallback := &pemFallbackTransport{platform: platform, pem: pem}
			client := NewClient(origin.URL, "token", func(c *Client) {
				c.HTTPClient.Transport = fallback
				c.HTTPClient.Timeout = 5 * time.Second
			}).WithContext(t.Context())
			t.Cleanup(client.HTTPClient.CloseIdleConnections)
			if tc.alreadyActive {
				_, err := client.GetServer()
				require.NoError(t, err)
				require.True(t, fallback.usePEM.Load())
			}
			WithInsecureTLS(true)(client)
			info, err := client.GetServer()
			if tc.untrusted {
				require.ErrorContains(t, err, "certificate")
				assert.Zero(t, connects.Load())
				assert.Zero(t, credentials.Load())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, 2026, info.VersionMajor)
			wantConnects := int32(1)
			if tc.alreadyActive {
				wantConnects++
			}
			assert.Equal(t, wantConnects, connects.Load())
			assert.Equal(t, wantConnects, credentials.Load())
			assert.EqualValues(t, 1, platformDials.Load(), "an active fallback must not retry the platform verifier")
		})
	}
}

func TestInsecureTLSPreservesCustomTransport(t *testing.T) {
	t.Parallel()
	client := NewClient("https://127.0.0.1:1", "token", func(c *Client) {
		c.HTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"versionMajor":2026,"versionMinor":2}`)),
			}, nil
		})
	}, WithInsecureTLS(true)).WithContext(t.Context())
	info, err := client.GetServer()
	require.NoError(t, err)
	assert.Equal(t, 2026, info.VersionMajor)
}

func newTLSFallbackProxy(t *testing.T, connects, credentials *atomic.Int32) *httptest.Server {
	t.Helper()
	proxy := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "expected CONNECT", http.StatusBadRequest)
			return
		}
		connects.Add(1)
		if r.Header.Get("Proxy-Authorization") != "" {
			credentials.Add(1)
		}
		upstream, err := net.DialTimeout("tcp", r.Host, time.Second)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer upstream.Close()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		done := make(chan struct{})
		go func() {
			_, _ = io.Copy(upstream, conn)
			_ = upstream.Close()
			close(done)
		}()
		_, _ = io.Copy(conn, upstream)
		_ = conn.Close()
		<-done
	}))
	proxy.Config.ErrorLog = log.New(io.Discard, "", 0)
	proxy.StartTLS()
	t.Cleanup(proxy.Close)
	return proxy
}
