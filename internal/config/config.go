package config

import (
	"cmp"
	"errors"
	"fmt"
	"github.com/go-viper/mapstructure/v2"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/JetBrains/teamcity-cli/internal/atomicfile"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

const (
	EnvServerURL = "TEAMCITY_URL"
	EnvToken     = "TEAMCITY_TOKEN"
	EnvGuestAuth = "TEAMCITY_GUEST"
	EnvReadOnly  = "TEAMCITY_RO"
	EnvDSLDir    = "TEAMCITY_DSL_DIR"
	EnvProject   = "TEAMCITY_PROJECT"
	EnvJob       = "TEAMCITY_JOB"

	DefaultDSLDirTeamCity = ".teamcity"
	DefaultDSLDirTC       = ".tc"

	dslPluginsRepoSuffix = "/app/dsl-plugins-repository"
)

type ServerConfig struct {
	Token       string `mapstructure:"token" yaml:"token,omitempty"`
	User        string `mapstructure:"user" yaml:"user,omitempty"`
	Guest       bool   `mapstructure:"guest,omitempty" yaml:"guest,omitempty"`
	RO          bool   `mapstructure:"ro,omitempty" yaml:"ro,omitempty"`
	TokenExpiry string `mapstructure:"token_expiry,omitempty" yaml:"token_expiry,omitempty"`
	KeyringURL  string `mapstructure:"keyring_url,omitempty" yaml:"keyring_url,omitempty"` // legacy keyring name when it differs from the canonical URL
}

// keyringName is the keyring service holding this server's token.
func (s ServerConfig) keyringName(serverURL string) string {
	return keyringService(cmp.Or(s.KeyringURL, serverURL))
}

type Config struct {
	DefaultServer        string                  `mapstructure:"default_server"`
	Servers              map[string]ServerConfig `mapstructure:"servers"`
	Aliases              map[string]string       `mapstructure:"aliases"`
	Analytics            *bool                   `mapstructure:"analytics,omitempty"`
	AnalyticsNoticeShown bool                    `mapstructure:"analytics_notice_shown,omitempty"`
}

var (
	cfg        *Config
	configPath string

	// vi uses "::" as key delimiter to avoid Viper splitting URL map keys on dots
	vi = viper.NewWithOptions(viper.KeyDelimiter("::"))

	// injectable for testing
	userHomeDirFn = os.UserHomeDir
	getwdFn       = os.Getwd

	// cached DSL detection results
	dslDirOnce    sync.Once
	dslDirCached  string
	dslServerOnce sync.Once
	dslServerURL  string
)

// ConfigDir returns the teamcity-cli config directory ($XDG_CONFIG_HOME/tc or ~/.config/tc).
func ConfigDir() (string, error) {
	home, err := userHomeDirFn()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	return filepath.Join(configHome, "tc"), nil
}

func Init() error {
	configDir, err := ConfigDir()
	if err != nil {
		return err
	}
	configPath = filepath.Join(configDir, "config.yml")

	if err := os.MkdirAll(configDir, 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	vi.SetConfigFile(configPath)
	vi.SetConfigType("yaml")
	vi.SetDefault("servers", map[string]ServerConfig{})

	if err := vi.ReadInConfig(); err != nil {
		if _, ok := errors.AsType[viper.ConfigFileNotFoundError](err); !ok {
			if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("failed to read config: %w", err)
			}
		}
	}

	cfg = &Config{}
	if err := vi.Unmarshal(cfg); err != nil {
		return fmt.Errorf("failed to parse config: %w", err)
	}
	if err := loadCaseSensitiveMaps(cfg); err != nil {
		return fmt.Errorf("failed to parse config: %w", err)
	}

	return nil
}

// loadCaseSensitiveMaps re-reads servers and aliases with yaml.v3, since Viper lowercases map keys (URL paths and alias names are case-sensitive).
func loadCaseSensitiveMaps(c *Config) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var raw struct {
		Servers map[string]yaml.Node `yaml:"servers"`
		Aliases map[string]yaml.Node `yaml:"aliases"`
	}
	if yaml.Unmarshal(data, &raw) != nil {
		return nil // Viper already decoded it; keep its lowercased keys rather than failing every command
	}
	c.Servers, c.Aliases = restoreKeyCase(c.Servers, raw.Servers), restoreKeyCase(c.Aliases, raw.Aliases)
	if c.Servers == nil {
		c.Servers = map[string]ServerConfig{}
	}
	canonicalizeServers(c)
	return nil
}

// canonicalizeServers keys servers by NormalizeURL (lowercase host, case-sensitive path); a renamed entry keeps its old keyring name.
func canonicalizeServers(c *Config) {
	servers := make(map[string]ServerConfig, len(c.Servers))
	for k, sc := range c.Servers {
		canon := NormalizeURL(k)
		if canon != k {
			if _, taken := c.Servers[canon]; taken {
				continue // the canonical spelling already has its own entry
			}
			sc.KeyringURL = cmp.Or(sc.KeyringURL, k)
		}
		servers[canon] = sc
	}
	c.Servers = servers
	d := c.DefaultServer
	if d == "" {
		return
	}
	canon := NormalizeURL(d)
	c.DefaultServer = canon
	key := canon
	if _, ok := servers[canon]; !ok {
		// Older versions wrote keys fully lowercased; recover only an unambiguous case-insensitive match.
		var match []string
		for k := range servers {
			if strings.EqualFold(k, canon) {
				match = append(match, k)
			}
		}
		if len(match) != 1 {
			return
		}
		key = match[0]
	}
	sc := servers[key]
	if d != key {
		sc.KeyringURL = cmp.Or(sc.KeyringURL, d) // the old default_server spelling is the keyring name
	}
	delete(servers, key)
	servers[canon] = sc
}

// restoreKeyCase re-keys entries with their spelling in the file; keys Viper merged by case get their own value, decoded with Viper's weak, case-insensitive rules.
func restoreKeyCase[V any](m map[string]V, raw map[string]yaml.Node) map[string]V {
	if m == nil || raw == nil {
		return m
	}
	folded := map[string]int{}
	for k := range raw {
		folded[strings.ToLower(k)]++
	}
	out := make(map[string]V, len(raw))
	for k, node := range raw {
		v, ok := m[strings.ToLower(k)]
		var raw any
		var own V
		if folded[strings.ToLower(k)] > 1 && node.Decode(&raw) == nil && mapstructure.WeakDecode(raw, &own) == nil {
			v, ok = own, true
		}
		if ok {
			out[k] = v
		}
	}
	return out
}

// Get returns the current config
func Get() *Config {
	if cfg == nil {
		cfg = &Config{
			Servers: make(map[string]ServerConfig),
		}
	}
	return cfg
}

// SortedServerURLs returns configured server URLs with the default server first, then the rest alphabetically.
func SortedServerURLs(c *Config) []string {
	urls := slices.Collect(maps.Keys(c.Servers))
	slices.SortFunc(urls, func(a, b string) int {
		if ad, bd := a == c.DefaultServer, b == c.DefaultServer; ad != bd {
			if ad {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})
	return urls
}

// NormalizeURL canonicalizes a user-supplied URL to lowercase scheme + host + port + case-preserved context path (e.g. /BS), adding https:// if no scheme and dropping any query, fragment, and trailing slashes.
//
//goland:noinspection HttpUrlsUsage
func NormalizeURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return ""
	}
	if !schemeRegex.MatchString(u) {
		u = "https://" + u
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		return u // unparseable: leave as-is so normalization stays idempotent
	}
	return parsed.Scheme + "://" + strings.ToLower(parsed.Host) + strings.TrimRight(parsed.Path, "/")
}

var schemeRegex = regexp.MustCompile(`(?i)^https?://`)

func keyringService(serverURL string) string {
	return "tc:" + serverURL
}

// GetServerURL resolves the target server from TEAMCITY_URL, then the configured default; never from DSL (avoids routing a stored token to an untrusted repo's .teamcity/pom.xml — opt in via `auth login`).
func GetServerURL() string {
	if serverUrl := os.Getenv(EnvServerURL); serverUrl != "" {
		return NormalizeURL(serverUrl)
	}
	return cfg.DefaultServer
}

// ResolveServerURL is GetServerURL with a build-level auth fallback (BUILD_URL), matching the client; use it for UI URLs built before a client exists.
func ResolveServerURL() string {
	if serverURL := GetServerURL(); serverURL != "" {
		return serverURL
	}
	if buildAuth, ok := GetBuildAuth(); ok {
		return buildAuth.ServerURL
	}
	return ""
}

func GetToken() string {
	token, _, _ := GetTokenWithSource()
	return token
}

func GetTokenWithSource() (token, source string, keyringErr error) {
	if token := os.Getenv(EnvToken); token != "" {
		return token, "env", nil
	}

	serverURL := GetServerURL()
	if serverURL == "" {
		return "", "", nil
	}

	server, ok := cfg.Servers[serverURL]
	if ok && server.User != "" {
		t, err := keyringGet(server.keyringName(serverURL), server.User)
		if err == nil && t != "" {
			return t, "keyring", nil
		}
		if err != nil && !errors.Is(err, errKeyringNotFound) {
			keyringErr = err
		}
	}

	if ok && server.Token != "" {
		return server.Token, "config", nil
	}
	return "", "", keyringErr
}

// GetTokenForServer retrieves the token for a specific server URL.
// Unlike GetTokenWithSource, it does not use GetServerURL() — the caller
// provides the server URL directly. Returns the token and its source
// ("keyring" or "config"), or empty strings if none found.
func GetTokenForServer(serverURL string) (token, source string, keyringErr error) {
	server, ok := cfg.Servers[serverURL]
	if ok && server.User != "" {
		t, err := keyringGet(server.keyringName(serverURL), server.User)
		if err == nil && t != "" {
			return t, "keyring", nil
		}
		if err != nil && !errors.Is(err, errKeyringNotFound) {
			keyringErr = err
		}
	}
	if ok && server.Token != "" {
		return server.Token, "config", nil
	}
	return "", "", keyringErr
}

// GetCurrentUser returns the current user from config
func GetCurrentUser() string {
	serverURL := GetServerURL()
	if serverURL == "" {
		return ""
	}

	if server, ok := cfg.Servers[serverURL]; ok {
		return server.User
	}
	return ""
}

func SetServer(serverURL, token, user string) error {
	_, err := SetServerWithKeyring(serverURL, token, user, "", false)
	return err
}

func SetServerWithKeyring(serverURL, token, user, tokenExpiry string, insecureStorage bool) (insecureFallback bool, err error) {
	serverURL = NormalizeURL(serverURL)
	cfg.DefaultServer = serverURL

	if !insecureStorage {
		if krErr := keyringSet(keyringService(serverURL), user, token); krErr == nil {
			cfg.Servers[serverURL] = ServerConfig{User: user, TokenExpiry: tokenExpiry}
			return false, writeConfig()
		}
	}

	cfg.Servers[serverURL] = ServerConfig{Token: token, User: user, TokenExpiry: tokenExpiry}
	return true, writeConfig()
}

func GetTokenExpiry() string {
	if server, ok := cfg.Servers[GetServerURL()]; ok {
		return server.TokenExpiry
	}
	return ""
}

func serverConfigToMap(sc ServerConfig) map[string]any {
	m := map[string]any{}
	if sc.Token != "" {
		m["token"] = sc.Token
	}
	if sc.User != "" {
		m["user"] = sc.User
	}
	if sc.Guest {
		m["guest"] = true
	}
	if sc.RO {
		m["ro"] = true
	}
	if sc.TokenExpiry != "" {
		m["token_expiry"] = sc.TokenExpiry
	}
	if sc.KeyringURL != "" {
		m["keyring_url"] = sc.KeyringURL
	}
	return m
}

func writeConfig() error {
	// Plain map rather than Viper, which would lowercase server URL keys.
	out := map[string]any{"default_server": cfg.DefaultServer}

	servers := make(map[string]any, len(cfg.Servers))
	for serverUrl, sc := range cfg.Servers {
		servers[serverUrl] = serverConfigToMap(sc)
	}
	out["servers"] = servers
	if cfg.Aliases != nil {
		out["aliases"] = cfg.Aliases
	}
	if cfg.Analytics != nil {
		out["analytics"] = *cfg.Analytics
	}
	if cfg.AnalyticsNoticeShown {
		out["analytics_notice_shown"] = true
	}

	data, err := yaml.Marshal(out)
	if err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	if err := atomicfile.Write(resolveSymlink(configPath), data); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	return nil
}

// resolveSymlink returns the symlink target if path is a symlink, else path
// unchanged. Handles dangling links via Readlink so a pre-configured but
// never-written symlink is still preserved on first write.
func resolveSymlink(path string) string {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return path
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	target, err := os.Readlink(path)
	if err != nil {
		return path
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return target
}

func RemoveServer(serverURL string) error {
	if server, ok := cfg.Servers[serverURL]; ok && server.User != "" {
		_ = keyringDelete(server.keyringName(serverURL), server.User)
	}

	delete(cfg.Servers, serverURL)

	if cfg.DefaultServer == serverURL {
		cfg.DefaultServer = ""
		if urls := slices.Sorted(maps.Keys(cfg.Servers)); len(urls) > 0 {
			cfg.DefaultServer = urls[0]
		}
	}

	return writeConfig()
}

func ConfigPath() string {
	return configPath
}

// IsAnalyticsEnabled returns the user's persisted preference; defaults to true.
func IsAnalyticsEnabled() bool {
	if cfg == nil || cfg.Analytics == nil {
		return true
	}
	return *cfg.Analytics
}

func SetAnalyticsEnabled(enabled bool) error {
	cfg.Analytics = &enabled
	return writeConfig()
}

func IsAnalyticsNoticeShown() bool {
	if cfg == nil {
		return false
	}
	return cfg.AnalyticsNoticeShown
}

func MarkAnalyticsNoticeShown() error {
	if cfg.AnalyticsNoticeShown {
		return nil
	}
	cfg.AnalyticsNoticeShown = true
	return writeConfig()
}

// IsGuestAuth returns true if guest authentication is enabled via env var or server config
func IsGuestAuth() bool {
	if v := os.Getenv(EnvGuestAuth); v == "1" || v == "true" || v == "yes" {
		return true
	}
	serverURL := GetServerURL()
	if serverURL == "" || cfg == nil {
		return false
	}
	if server, ok := cfg.Servers[serverURL]; ok {
		return server.Guest
	}
	return false
}

// IsReadOnly returns true if read-only mode is enabled via env var or server config.
// When enabled, all non-GET API requests are blocked.
func IsReadOnly() bool {
	if v := os.Getenv(EnvReadOnly); v == "1" || v == "true" || v == "yes" {
		return true
	}
	serverURL := GetServerURL()
	if serverURL == "" || cfg == nil {
		return false
	}
	if server, ok := cfg.Servers[serverURL]; ok {
		return server.RO
	}
	return false
}

// SetGuestServer saves a server with guest auth enabled and no token
func SetGuestServer(serverURL string) error {
	serverURL = NormalizeURL(serverURL)
	cfg.DefaultServer = serverURL
	cfg.Servers[serverURL] = ServerConfig{Guest: true}
	return writeConfig()
}

// IsConfigured returns true if server URL and token are set, or guest auth is active
func IsConfigured() bool {
	if IsGuestAuth() && GetServerURL() != "" {
		return true
	}
	return GetServerURL() != "" && GetToken() != ""
}

func DetectTeamCityDir() string {
	dslDirOnce.Do(func() {
		dslDirCached = detectTeamCityDirUncached()
	})
	return dslDirCached
}

func detectTeamCityDirUncached() string {
	if envDir := os.Getenv(EnvDSLDir); envDir != "" {
		if abs, err := filepath.Abs(envDir); err == nil {
			if info, err := os.Stat(abs); err == nil && info.IsDir() {
				return abs
			}
		}
		return ""
	}

	cwd, err := getwdFn()
	if err != nil {
		return ""
	}

	dir := cwd
	for {
		for _, name := range []string{DefaultDSLDirTeamCity, DefaultDSLDirTC} {
			candidate := filepath.Join(dir, name)
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				return candidate
			}
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return ""
}

var teamcityServerRepoRegex = regexp.MustCompile(`<id>teamcity-server</id>\s*<url>([^<]+)</url>`)

func DetectServerFromDSL() string {
	dslServerOnce.Do(func() {
		dslServerURL = detectServerFromDSLUncached()
	})
	return dslServerURL
}

func detectServerFromDSLUncached() string {
	dslDir := DetectTeamCityDir()
	if dslDir == "" {
		return ""
	}

	pomPath := filepath.Join(dslDir, "pom.xml")
	data, err := os.ReadFile(pomPath)
	if err != nil {
		return ""
	}

	matches := teamcityServerRepoRegex.FindSubmatch(data)
	if len(matches) < 2 {
		return ""
	}

	repoURL := strings.TrimSpace(string(matches[1]))
	serverURL := strings.TrimSuffix(repoURL, "/")
	serverURL = strings.TrimSuffix(serverURL, dslPluginsRepoSuffix)
	return strings.TrimSuffix(serverURL, "/")
}

// ResetDSLCache resets the cached DSL detection results. Used by tests.
func ResetDSLCache() {
	dslDirOnce = sync.Once{}
	dslDirCached = ""
	dslServerOnce = sync.Once{}
	dslServerURL = ""
}

// SetUserForServer sets the user for a server URL in memory (does not persist to disk).
// This is useful for tests that need to set the user without modifying the config file.
func SetUserForServer(serverURL, user string) {
	if cfg == nil {
		cfg = &Config{
			Servers: make(map[string]ServerConfig),
		}
	}
	if cfg.Servers == nil {
		cfg.Servers = make(map[string]ServerConfig)
	}

	server := cfg.Servers[serverURL]
	server.User = user
	cfg.Servers[serverURL] = server
}

func SetConfigPathForTest(path string) {
	configPath = path
}

func ResetForTest() {
	cfg = &Config{
		Servers: make(map[string]ServerConfig),
		Aliases: make(map[string]string),
	}
	vi = viper.NewWithOptions(viper.KeyDelimiter("::"))
}
