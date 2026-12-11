package upstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckUpdateAndSyncFromSource(t *testing.T) {
	repoRoot := t.TempDir()
	// Seed lock.json with an older commit
	if err := SaveLock(repoRoot, Lock{
		Repo:         DefaultRepo,
		Branch:       "main",
		Tag:          "v1.0.0",
		Commit:       "oldsha111",
		TrackedPaths: DefaultTrackedPaths(),
	}); err != nil {
		t.Fatal(err)
	}

	// Mock GitHub API returning a newer commit & release
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Arutoria2024/Siyin/commits/main":
			_, _ = w.Write([]byte(`{"sha":"newsha222","commit":{"message":"feat: add new voice"}}`))
		case "/repos/Arutoria2024/Siyin/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v1.2.0","html_url":"https://github.com/Arutoria2024/Siyin/releases/tag/v1.2.0"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	st, err := CheckUpdate(context.Background(), repoRoot, ts.URL)
	if err != nil {
		t.Fatalf("CheckUpdate failed: %v", err)
	}
	if !st.HasUpdate || st.LatestTag != "v1.2.0" || st.LatestCommit != "newsha222" {
		t.Fatalf("unexpected update status: %+v", st)
	}

	// Simulate an upstream checkout containing a new voice manifest & updated runtime-lock.json
	upDir := t.TempDir()
	voiceDir := filepath.Join(upDir, "packaging", "staging", "app", "models", "voices", "newchar")
	_ = os.MkdirAll(voiceDir, 0o755)
	_ = os.WriteFile(filepath.Join(voiceDir, "manifest.json"), []byte(`{"name":"newchar","version":"v5turbo"}`), 0o644)
	_ = os.MkdirAll(filepath.Join(upDir, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(upDir, "docs", "runtime-lock.json"), []byte(`{"version":"1.2.0"}`), 0o644)

	res, err := SyncFromSource(repoRoot, upDir, "newsha222", "v1.2.0")
	if err != nil {
		t.Fatalf("SyncFromSource failed: %v", err)
	}
	if !res.Changed || len(res.CopiedPaths) < 2 {
		t.Fatalf("unexpected sync result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(repoRoot, "upstream", "voices", "newchar", "manifest.json")); err != nil {
		t.Fatalf("expected synced newchar manifest: %v", err)
	}
	updatedLock, _ := LoadLock(repoRoot)
	if updatedLock.Commit != "newsha222" || updatedLock.Tag != "v1.2.0" {
		t.Fatalf("lock not updated: %+v", updatedLock)
	}
	origSyncedAt := updatedLock.SyncedAt

	// Calling SyncFromSource again with the exact same commit & tag must be a strict no-op
	// (no file copies, Changed=false, and lock.json synced_at untouched).
	res2, err := SyncFromSource(repoRoot, upDir, "newsha222", "v1.2.0")
	if err != nil {
		t.Fatalf("second SyncFromSource failed: %v", err)
	}
	if res2.Changed || len(res2.CopiedPaths) != 0 {
		t.Fatalf("expected no-op sync when unchanged, got: %+v", res2)
	}
	afterLock, _ := LoadLock(repoRoot)
	if afterLock.SyncedAt != origSyncedAt {
		t.Fatalf("expected synced_at unchanged on no-op sync, got %q want %q", afterLock.SyncedAt, origSyncedAt)
	}
}
