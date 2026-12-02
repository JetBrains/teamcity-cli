package httpclient

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInsecureTLSWithProxy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		tls      bool
		trusted  bool
		wrongDNS bool
		wantErr  string
	}{
		{name: "HTTP proxy"},
		{name: "trusted HTTPS proxy", tls: true, trusted: true},
		{name: "untrusted HTTPS proxy", tls: true, wantErr: "certificate"},
		{name: "wrong HTTPS proxy hostname", tls: true, trusted: true, wrongDNS: true, wantErr: "certificate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			origin := newTLSTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, "teamcity")
			}))
			var connects, credentials atomic.Int32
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
			if tc.tls {
				proxy.TLS = &tls.Config{Certificates: []tls.Certificate{proxyCertificate(t, tc.wrongDNS)}}
				proxy.StartTLS()
			} else {
				proxy.Start()
			}
			t.Cleanup(proxy.Close)
			proxyURL, err := url.Parse(proxy.URL)
			require.NoError(t, err)
			proxyURL.User = url.UserPassword("test-user", "dummy-password")
			base := http.DefaultTransport.(*http.Transport).Clone()
			base.Proxy = http.ProxyURL(proxyURL)
			base.TLSClientConfig = &tls.Config{RootCAs: x509.NewCertPool()}
			if tc.trusted {
				base.TLSClientConfig.RootCAs.AddCert(proxy.Certificate())
			}
			// Both endpoints use 127.0.0.1 with different ports; hostname alone cannot distinguish them.
			client := &http.Client{Transport: InsecureTransport(origin.URL, base), Timeout: 5 * time.Second}
			t.Cleanup(client.CloseIdleConnections)
			resp, err := client.Get(origin.URL)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				assert.Zero(t, connects.Load())
				assert.Zero(t, credentials.Load())
				return
			}
			require.NoError(t, err)
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.Equal(t, "teamcity", string(body))
			assert.EqualValues(t, 1, connects.Load())
			assert.EqualValues(t, 1, credentials.Load())
			assert.False(t, base.TLSClientConfig.InsecureSkipVerify)
		})
	}
}

func TestInsecureTLSRespectsProxySelection(t *testing.T) {
	t.Parallel()
	origin := newTLSTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "teamcity")
	}))
	base := http.DefaultTransport.(*http.Transport).Clone()
	var selections atomic.Int32
	base.Proxy = func(*http.Request) (*url.URL, error) {
		selections.Add(1)
		return nil, nil // The same result as a NO_PROXY match.
	}
	client := &http.Client{Transport: InsecureTransport(origin.URL, base), Timeout: 5 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	var requests sync.WaitGroup
	for range 8 {
		requests.Go(func() {
			resp, err := client.Get(origin.URL)
			if assert.NoError(t, err) {
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
		})
	}
	requests.Wait()
	assert.EqualValues(t, 8, selections.Load())
}

func TestInsecureTLSRejectsCrossOrigin(t *testing.T) {
	t.Parallel()
	destination := newTLSTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("an untrusted cross-origin server must not receive requests")
	}))
	origin := newTLSTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusFound)
	}))
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.Proxy = nil
	client := &http.Client{Transport: InsecureTransport(origin.URL, base), Timeout: 5 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	_, err := client.Get(origin.URL)
	require.ErrorContains(t, err, "certificate")
}

func TestInsecureTLSProxyHandshakeTimeout(t *testing.T) {
	t.Parallel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			_, _ = io.Copy(io.Discard, conn) // Accept TCP but never complete the TLS handshake.
		}
	}()
	proxyURL, err := url.Parse("https://" + listener.Addr().String())
	require.NoError(t, err)
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.Proxy = http.ProxyURL(proxyURL)
	base.TLSHandshakeTimeout = 50 * time.Millisecond
	client := &http.Client{Transport: InsecureTransport("https://teamcity.test", base), Timeout: 5 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	start := time.Now()
	_, err = client.Get("https://teamcity.test")
	require.Error(t, err)
	timeout, ok := err.(net.Error)
	require.True(t, ok)
	assert.True(t, timeout.Timeout())
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestInsecureTLSReusesAndClosesIdleConnections(t *testing.T) {
	t.Parallel()
	var connections atomic.Int32
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "teamcity")
	}))
	origin.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.Proxy = nil
	client := &http.Client{Transport: InsecureTransport(origin.URL, base), Timeout: 5 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	for i := range 3 {
		resp, err := client.Get(origin.URL)
		require.NoError(t, err)
		_, err = io.Copy(io.Discard, resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		if i == 1 {
			assert.EqualValues(t, 1, connections.Load())
			client.CloseIdleConnections()
		}
	}
	assert.EqualValues(t, 2, connections.Load())
}

func newTLSTestServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func proxyCertificate(t *testing.T, wrongDNS bool) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	if wrongDNS {
		cert.IPAddresses = nil
		cert.DNSNames = []string{"other.test"}
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
