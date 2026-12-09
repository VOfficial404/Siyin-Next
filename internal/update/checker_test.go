package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/VOfficial404/Siyin-Next/internal/api"
	"github.com/VOfficial404/Siyin-Next/internal/config"
	"github.com/VOfficial404/Siyin-Next/internal/version"
)

func TestCheckerNewerVersionAndNotesTruncation(t *testing.T) {
	longNotes := strings.Repeat("更新说明内容测试🎉", 120) // > 600 runes
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/VOfficial404/Siyin-Next/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.3.0",
			"html_url": "https://github.com/VOfficial404/Siyin-Next/releases/tag/v0.3.0",
			"body":     longNotes,
		})
	}))
	defer ts.Close()

	var saved config.UpdateConfig
	chk := NewChecker(config.UpdateConfig{
		Enabled:            true,
		Repo:               "VOfficial404/Siyin-Next",
		CheckIntervalHours: 12,
	}, func(u config.UpdateConfig) {
		saved = u
	})
	chk.SetCurrentVersion("v0.1.0")
	chk.BaseAPIURL = ts.URL
	chk.HTTPClient = ts.Client()

	st := chk.Check(context.Background(), false)
	if st.Error != "" {
		t.Fatalf("unexpected error: %s", st.Error)
	}
	if !st.HasUpdate || st.Ignored {
		t.Fatalf("expected HasUpdate=true Ignored=false, got %+v", st)
	}
	if st.LatestVersion != "v0.3.0" || st.CurrentVersion != "v0.1.0" {
		t.Fatalf("unexpected versions: %+v", st)
	}
	if utf8.RuneCountInString(st.ReleaseNotes) > MaxReleaseNotesRunes {
		t.Fatalf("release notes exceeded %d runes: got %d", MaxReleaseNotesRunes, utf8.RuneCountInString(st.ReleaseNotes))
	}
	if !strings.HasSuffix(st.ReleaseNotes, "…") {
		t.Fatalf("expected truncated release notes to end with ellipsis: %q", st.ReleaseNotes)
	}
	if saved.CachedLatest != "v0.3.0" || saved.LastCheckedAt == "" {
		t.Fatalf("expected persistence callback to save cache, got %+v", saved)
	}
}

func TestCheckerEqualAndOlderVersion(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.2.0",
			"html_url": "https://github.com/VOfficial404/Siyin-Next/releases/tag/v0.2.0",
			"body":     "bugfixes",
		})
	}))
	defer ts.Close()

	// Equal version
	chk := NewChecker(config.UpdateConfig{Enabled: true, Repo: "VOfficial404/Siyin-Next"}, nil)
	chk.SetCurrentVersion("v0.2.0")
	chk.BaseAPIURL = ts.URL
	chk.HTTPClient = ts.Client()
	st := chk.Check(context.Background(), true)
	if st.HasUpdate {
		t.Fatalf("equal version should not have update: %+v", st)
	}

	// Newer local version (older remote release)
	chk.SetCurrentVersion("v0.3.0")
	st2 := chk.Check(context.Background(), true)
	if st2.HasUpdate {
		t.Fatalf("older remote release should not have update: %+v", st2)
	}
}

func TestCheckerIgnoredVersion(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.2.0",
			"html_url": "https://github.com/VOfficial404/Siyin-Next/releases/tag/v0.2.0",
		})
	}))
	defer ts.Close()

	chk := NewChecker(config.UpdateConfig{Enabled: true, Repo: "VOfficial404/Siyin-Next"}, nil)
	chk.SetCurrentVersion("v0.1.0")
	chk.BaseAPIURL = ts.URL
	chk.HTTPClient = ts.Client()

	st := chk.Check(context.Background(), true)
	if !st.HasUpdate || st.Ignored {
		t.Fatalf("expected HasUpdate=true Ignored=false, got %+v", st)
	}

	ign := "v0.2.0"
	st2, err := chk.UpdateConfig(api.UpdateConfigRequest{IgnoredVersion: &ign})
	if err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	if !st2.HasUpdate || !st2.Ignored || st2.IgnoredVersion != "v0.2.0" {
		t.Fatalf("expected HasUpdate=true Ignored=true, got %+v", st2)
	}

	// Clearing ignored version restores notification.
	empty := ""
	st3, err := chk.UpdateConfig(api.UpdateConfigRequest{IgnoredVersion: &empty})
	if err != nil {
		t.Fatalf("UpdateConfig clear failed: %v", err)
	}
	if !st3.HasUpdate || st3.Ignored {
		t.Fatalf("expected Ignored=false after clearing, got %+v", st3)
	}
}

func TestChecker12HourCacheHitAndForceBypass(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.2.0",
			"html_url": "https://github.com/VOfficial404/Siyin-Next/releases/tag/v0.2.0",
		})
	}))
	defer ts.Close()

	baseTime := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	now := baseTime
	chk := NewChecker(config.UpdateConfig{
		Enabled:            true,
		Repo:               "VOfficial404/Siyin-Next",
		CheckIntervalHours: 12,
	}, nil)
	chk.SetCurrentVersion("v0.1.0")
	chk.BaseAPIURL = ts.URL
	chk.HTTPClient = ts.Client()
	chk.Now = func() time.Time { return now }

	// First check hits server.
	_ = chk.Check(context.Background(), false)
	if hits.Load() != 1 {
		t.Fatalf("expected 1 hit, got %d", hits.Load())
	}

	// 6 hours later: cache hit, no network call.
	now = baseTime.Add(6 * time.Hour)
	_ = chk.Check(context.Background(), false)
	if hits.Load() != 1 {
		t.Fatalf("expected cache hit within 12h, got %d hits", hits.Load())
	}

	// Force bypasses cache.
	_ = chk.Check(context.Background(), true)
	if hits.Load() != 2 {
		t.Fatalf("expected force=true to bypass cache, got %d hits", hits.Load())
	}

	// 13 hours after last check: TTL expired, hits server again.
	now = now.Add(13 * time.Hour)
	_ = chk.Check(context.Background(), false)
	if hits.Load() != 3 {
		t.Fatalf("expected expired cache to re-fetch, got %d hits", hits.Load())
	}
}

func TestCheckerLockedRepoCannotBeOverridden(t *testing.T) {
	badRepos := []string{
		"",
		"onlyowner",
		"a/b/c",
		"../etc/passwd",
		"owner/..",
		"https://github.com/owner/repo",
		"owner/repo?foo=bar",
		"owner/repo with space",
	}
	for _, r := range badRepos {
		if _, err := ValidateRepo(r); err == nil {
			t.Errorf("expected ValidateRepo(%q) to fail", r)
		}
	}

	var requestedPath string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.4.0",
			"html_url": "https://github.com/" + version.Repo + "/releases/tag/v0.4.0",
		})
	}))
	defer ts.Close()

	// Even if a tampered config passes a different repo, Checker always locks to version.Repo.
	chk := NewChecker(config.UpdateConfig{Enabled: true, Repo: "evil/hijack"}, nil)
	chk.SetCurrentVersion("v0.1.0")
	chk.BaseAPIURL = ts.URL
	chk.HTTPClient = ts.Client()

	st := chk.Check(context.Background(), true)
	if st.Repo != version.Repo {
		t.Fatalf("expected locked repo %q, got %q", version.Repo, st.Repo)
	}
	wantPath := "/repos/" + version.Repo + "/releases/latest"
	if requestedPath != wantPath {
		t.Fatalf("expected request path %q, got %q", wantPath, requestedPath)
	}
}

func TestChecker404AndNetworkErrorFallback(t *testing.T) {
	ts404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer ts404.Close()

	chk := NewChecker(config.UpdateConfig{
		Enabled:      true,
		Repo:         "VOfficial404/Siyin-Next",
		CachedLatest: "v0.2.0",
		CachedURL:    "https://github.com/VOfficial404/Siyin-Next/releases/tag/v0.2.0",
	}, nil)
	chk.SetCurrentVersion("v0.1.0")
	chk.BaseAPIURL = ts404.URL
	chk.HTTPClient = ts404.Client()

	st := chk.Check(context.Background(), true)
	if st.Error == "" || !strings.Contains(st.Error, "404") {
		t.Fatalf("expected 404 error message, got %+v", st)
	}
	// Cached latest should remain intact on transient failure.
	if st.LatestVersion != "v0.2.0" || !st.HasUpdate {
		t.Fatalf("expected cached release info preserved on 404 fallback, got %+v", st)
	}

	// Closed server simulates offline / network failure.
	tsClosed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	tsClosed.Close()
	chk.BaseAPIURL = tsClosed.URL
	stNet := chk.Check(context.Background(), true)
	if stNet.Error == "" {
		t.Fatalf("expected network error message, got %+v", stNet)
	}
	if stNet.LatestVersion != "v0.2.0" {
		t.Fatalf("expected cached release preserved on network failure, got %+v", stNet)
	}
}
