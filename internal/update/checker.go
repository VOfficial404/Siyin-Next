package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Arutoria2024/Siyin-Next/internal/api"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
	"github.com/Arutoria2024/Siyin-Next/internal/version"
)

const (
	DefaultAPIURL        = "https://api.github.com"
	DefaultCheckHours    = 12
	MaxReleaseNotesRunes = 600
)

var repoSegmentRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// ValidateRepo ensures repo is a safe "<owner>/<name>" GitHub repository slug.
func ValidateRepo(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("GitHub 仓库不能为空（格式应为 owner/repo）")
	}
	if strings.ContainsAny(s, " \t\r\n?#\\@:") {
		return "", fmt.Errorf("无效的 GitHub 仓库格式 %q（应为 owner/repo）", raw)
	}
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return "", fmt.Errorf("无效的 GitHub 仓库格式 %q（应为 owner/repo）", raw)
	}
	owner, name := parts[0], parts[1]
	if owner == "." || owner == ".." || name == "." || name == ".." {
		return "", fmt.Errorf("无效的 GitHub 仓库格式 %q", raw)
	}
	if !repoSegmentRe.MatchString(owner) || !repoSegmentRe.MatchString(name) {
		return "", fmt.Errorf("无效的 GitHub 仓库格式 %q（仅允许字母、数字、._-）", raw)
	}
	return owner + "/" + name, nil
}

// TruncateNotes normalizes line endings and truncates release notes to <= maxRunes.
func TruncateNotes(raw string, maxRunes int) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if maxRunes == 1 {
		return "…"
	}
	return strings.TrimRight(string(runes[:maxRunes-1]), " \t\n") + "…"
}

// Checker queries GitHub Releases with caching, semver comparison, and graceful offline fallback.
type Checker struct {
	mu             sync.RWMutex
	cfg            config.UpdateConfig
	currentVersion string
	lastError      string
	onSave         func(config.UpdateConfig)

	// Configurable for testing and proxy/mirror environments.
	BaseAPIURL string
	HTTPClient *http.Client
	Now        func() time.Time
}

// NewChecker initializes a Checker backed by the given UpdateConfig and optional persistence callback.
func NewChecker(cfg config.UpdateConfig, onSave func(config.UpdateConfig)) *Checker {
	if strings.TrimSpace(cfg.Repo) == "" {
		cfg.Repo = version.DefaultRepo
	} else {
		cfg.Repo = strings.TrimSpace(cfg.Repo)
	}
	cfg.IgnoredVersion = strings.TrimSpace(cfg.IgnoredVersion)
	if cfg.CheckIntervalHours <= 0 {
		cfg.CheckIntervalHours = DefaultCheckHours
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyFromEnvironment
	return &Checker{
		cfg:            cfg,
		currentVersion: version.Version,
		onSave:         onSave,
		BaseAPIURL:     DefaultAPIURL,
		HTTPClient:     &http.Client{Timeout: 10 * time.Second, Transport: tr},
		Now:            time.Now,
	}
}

// SetCurrentVersion overrides the current application version (primarily for unit tests).
func (c *Checker) SetCurrentVersion(v string) {
	c.mu.Lock()
	c.currentVersion = strings.TrimSpace(v)
	c.mu.Unlock()
}

// SetProxyURL configures an explicit HTTP/HTTPS/SOCKS5 proxy on the checker's transport.
func (c *Checker) SetProxyURL(proxyURL string) error {
	proxyURL = strings.TrimSpace(proxyURL)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if proxyURL == "" {
		tr.Proxy = http.ProxyFromEnvironment
	} else {
		u, err := url.Parse(proxyURL)
		if err != nil || u.Host == "" {
			return fmt.Errorf("invalid proxy URL %q", proxyURL)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	c.mu.Lock()
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 10 * time.Second, Transport: tr}
	} else {
		c.HTTPClient.Transport = tr
	}
	c.mu.Unlock()
	return nil
}

// Status returns the current cached AppUpdateStatus without making any network calls.
func (c *Checker) Status() api.AppUpdateStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.buildStatusLocked(c.lastError)
}

func (c *Checker) buildStatusLocked(errMsg string) api.AppUpdateStatus {
	cur := c.currentVersion
	if cur == "" {
		cur = version.Version
	}
	latest := strings.TrimSpace(c.cfg.CachedLatest)
	hasUpdate := false
	if latest != "" {
		hasUpdate = version.CompareSemver(cur, latest) < 0
	}
	ignored := false
	if hasUpdate && c.cfg.IgnoredVersion != "" {
		if version.CompareSemver(c.cfg.IgnoredVersion, latest) == 0 {
			ignored = true
		}
	}
	return api.AppUpdateStatus{
		CurrentVersion: cur,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		Ignored:        ignored,
		IgnoredVersion: c.cfg.IgnoredVersion,
		Repo:           c.cfg.Repo,
		ReleaseURL:     c.cfg.CachedURL,
		ReleaseNotes:   c.cfg.CachedNotes,
		CheckedAt:      c.cfg.LastCheckedAt,
		Error:          errMsg,
	}
}

// CheckAsync launches a non-blocking background update check when update checking is enabled.
func (c *Checker) CheckAsync(ctx context.Context) {
	c.mu.RLock()
	enabled := c.cfg.Enabled
	c.mu.RUnlock()
	if !enabled {
		return
	}
	go func() {
		checkCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		_ = c.Check(checkCtx, false)
	}()
}

// UpdateConfig validates and applies repo / ignored_version / enabled updates, persisting via callback.
func (c *Checker) UpdateConfig(req api.UpdateConfigRequest) (api.AppUpdateStatus, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if req.Repo != nil {
		trimmed := strings.TrimSpace(*req.Repo)
		if trimmed == "" {
			trimmed = version.DefaultRepo
		}
		validRepo, err := ValidateRepo(trimmed)
		if err != nil {
			return c.buildStatusLocked(err.Error()), err
		}
		if validRepo != c.cfg.Repo {
			c.cfg.Repo = validRepo
			// Clear stale cache when switching repository.
			c.cfg.CachedLatest = ""
			c.cfg.CachedURL = ""
			c.cfg.CachedNotes = ""
			c.cfg.LastCheckedAt = ""
			c.lastError = ""
		}
	}
	if req.IgnoredVersion != nil {
		c.cfg.IgnoredVersion = strings.TrimSpace(*req.IgnoredVersion)
	}
	if req.Enabled != nil {
		c.cfg.Enabled = *req.Enabled
	}
	if c.cfg.CheckIntervalHours <= 0 {
		c.cfg.CheckIntervalHours = DefaultCheckHours
	}
	cfgCopy := c.cfg
	onSave := c.onSave
	st := c.buildStatusLocked(c.lastError)

	// Invoke persistence callback outside lock if needed, or safely via copy.
	if onSave != nil {
		c.mu.Unlock()
		onSave(cfgCopy)
		c.mu.Lock()
	}
	return st, nil
}

// Check queries GitHub Releases for the configured repository unless a fresh cache hit applies.
// When force is true, the cache TTL is bypassed. Errors are captured in AppUpdateStatus.Error
// rather than panicking or clearing previously cached release info.
func (c *Checker) Check(ctx context.Context, force bool) api.AppUpdateStatus {
	c.mu.RLock()
	cfg := c.cfg
	curVer := c.currentVersion
	baseURL := c.BaseAPIURL
	httpClient := c.HTTPClient
	nowFn := c.Now
	c.mu.RUnlock()

	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn().UTC()

	repo, err := ValidateRepo(cfg.Repo)
	if err != nil {
		c.mu.Lock()
		c.lastError = err.Error()
		st := c.buildStatusLocked(c.lastError)
		c.mu.Unlock()
		return st
	}

	if !force {
		if !cfg.Enabled {
			return c.Status()
		}
		interval := time.Duration(cfg.CheckIntervalHours) * time.Hour
		if interval <= 0 {
			interval = DefaultCheckHours * time.Hour
		}
		if cfg.LastCheckedAt != "" {
			if checkedAt, perr := time.Parse(time.RFC3339, cfg.LastCheckedAt); perr == nil {
				if now.Sub(checkedAt) < interval && now.Sub(checkedAt) >= -5*time.Minute {
					return c.Status()
				}
			}
		}
	}

	if baseURL == "" {
		baseURL = DefaultAPIURL
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	if curVer == "" {
		curVer = version.Version
	}

	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", baseURL, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return c.recordError(fmt.Sprintf("构造更新检查请求失败: %v", err))
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Siyin-Next/"+curVer)
	if ghTok := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); ghTok != "" {
		req.Header.Set("Authorization", "Bearer "+ghTok)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return c.recordError(fmt.Sprintf("无法连接 GitHub Releases: %v", err))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return c.recordError(fmt.Sprintf("读取 GitHub Release 响应失败: %v", err))
	}

	switch resp.StatusCode {
	case http.StatusOK:
		// continue below
	case http.StatusNotFound:
		return c.recordError(fmt.Sprintf("仓库 %s 暂未发布 GitHub Release（404）", repo))
	case http.StatusForbidden, http.StatusTooManyRequests:
		return c.recordError("GitHub API 请求频率受限，请稍后重试")
	default:
		return c.recordError(fmt.Sprintf("GitHub API 返回异常状态 HTTP %d", resp.StatusCode))
	}

	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Name    string `json:"name"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return c.recordError(fmt.Sprintf("解析 GitHub Release JSON 失败: %v", err))
	}
	latest := strings.TrimSpace(rel.TagName)
	if latest == "" {
		return c.recordError("GitHub Release 缺少 tag_name 字段")
	}
	relURL := strings.TrimSpace(rel.HTMLURL)
	if relURL == "" {
		relURL = fmt.Sprintf("https://github.com/%s/releases/tag/%s", repo, url.PathEscape(latest))
	}
	notes := TruncateNotes(rel.Body, MaxReleaseNotesRunes)

	c.mu.Lock()
	c.cfg.Repo = repo
	c.cfg.CachedLatest = latest
	c.cfg.CachedURL = relURL
	c.cfg.CachedNotes = notes
	c.cfg.LastCheckedAt = now.Format(time.RFC3339)
	c.lastError = ""
	cfgCopy := c.cfg
	onSave := c.onSave
	st := c.buildStatusLocked("")
	c.mu.Unlock()

	if onSave != nil {
		onSave(cfgCopy)
	}
	return st
}

func (c *Checker) recordError(msg string) api.AppUpdateStatus {
	c.mu.Lock()
	c.lastError = msg
	st := c.buildStatusLocked(msg)
	c.mu.Unlock()
	return st
}
