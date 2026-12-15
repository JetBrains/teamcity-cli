package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIssueGitHubAppInstallationTokenNetworkError(t *testing.T) {
	ts := httptest.NewServer(http.NotFoundHandler())
	ts.Close()

	_, err := NewClient(ts.URL, "token").WithContext(t.Context()).IssueGitHubAppInstallationToken("P", "PROJECT_EXT_1", "https://github.com/org/repo", "repo")

	var netErr *NetworkError
	assert.ErrorAs(t, err, &netErr)
}

func TestIssueGitHubAppInstallationTokenTruncatedBody(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte(`{"tokenId":`))
	}))
	defer ts.Close()

	_, err := NewClient(ts.URL, "token").WithContext(t.Context()).IssueGitHubAppInstallationToken("P", "PROJECT_EXT_1", "https://github.com/org/repo", "repo")

	var netErr *NetworkError
	assert.ErrorAs(t, err, &netErr)
}
