package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIssueGitHubAppInstallationTokenNetworkError(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	truncated := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte(`{"tokenId":`))
	}))
	defer truncated.Close()

	for name, url := range map[string]string{"connection refused": closed.URL, "truncated body": truncated.URL} {
		t.Run(name, func(t *testing.T) {
			_, err := NewClient(url, "token").WithContext(t.Context()).IssueGitHubAppInstallationToken("P", "PROJECT_EXT_1", "https://github.com/org/repo")

			var netErr *NetworkError
			assert.ErrorAs(t, err, &netErr)
		})
	}
}
