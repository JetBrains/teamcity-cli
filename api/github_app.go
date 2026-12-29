package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// ErrNoGitHubAppUserToken means the current user has not authorized the GitHub App connection yet.
var ErrNoGitHubAppUserToken = errors.New("no GitHub App user token for the current user")

// validTokenName matches what TeamCity rejects in stored token names; allowed are [A-Za-z0-9_-], at most 30 characters.
var validTokenName = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// IssueGitHubAppInstallationToken stores an installation token for repoURL on a GitHub App connection, scoped to projectID, and returns its token ID.
// The server derives it from the current user's stored token for the connection.
func (c *Client) IssueGitHubAppInstallationToken(projectID, connectionID, repoURL string) (string, error) {
	const endpoint = "/app/oauth/githubapp/installationToken"
	repo := strings.TrimSuffix(path.Base(strings.TrimSuffix(repoURL, "/")), ".git")
	tokenName := validTokenName.ReplaceAllString(repo, "-")
	tokenName = tokenName[:min(len(tokenName), 30)]
	form := url.Values{
		"projectId":      {projectID},
		"connectionId":   {connectionID},
		"repositoryName": {repo},
		"tokenName":      {tokenName},
	}
	netErr := func(err error) error {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrReadOnly) {
			return err
		}
		return &NetworkError{URL: c.BaseURL, Cause: err}
	}
	resp, err := c.doRequestFull(c.ctx(), "POST", endpoint, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", "application/json")
	if err != nil {
		return "", netErr(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", netErr(err)
	}
	var result struct {
		TokenID string `json:"tokenId"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &result)
	// Current servers answer 404, the public docs say 400; match the message, not the status.
	if strings.Contains(result.Message, "No personal access token") {
		return "", ErrNoGitHubAppUserToken
	}
	if resp.StatusCode != http.StatusOK {
		return "", c.TypedError(resp.StatusCode, body)
	}
	if mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); mediaType != "application/json" {
		return "", fmt.Errorf("%s answered with %q instead of JSON; a proxy in front of the server may require browser sign-in for it", endpoint, mediaType)
	}
	if result.TokenID == "" {
		return "", fmt.Errorf("installation token for %s: response has no tokenId", repo)
	}
	return result.TokenID, nil
}
