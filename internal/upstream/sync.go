package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const DefaultRepo = "Arutoria2024/Siyin"

// Lock tracks the last synced state from upstream Arutoria2024/Siyin.
type Lock struct {
	Repo         string            `json:"repo"`
	Branch       string            `json:"branch"`
	Tag          string            `json:"tag"`
	Commit       string            `json:"commit"`
	SyncedAt     string            `json:"synced_at"`
	TrackedPaths map[string]string `json:"tracked_paths"`
}

// UpdateStatus describes whether upstream has newer commits or releases.
type UpdateStatus struct {
	Repo          string `json:"repo"`
	CurrentTag    string `json:"current_tag"`
	LatestTag     string `json:"latest_tag"`
	CurrentCommit string `json:"current_commit"`
	LatestCommit  string `json:"latest_commit"`
	CommitMessage string `json:"commit_message,omitempty"`
	HasUpdate     bool   `json:"has_update"`
	ReleaseURL    string `json:"release_url,omitempty"`
	CheckedAt     int64  `json:"checked_at"`
	Error         string `json:"error,omitempty"`
}

// SyncResult summarizes an applied upstream sync.
type SyncResult struct {
	PreviousCommit string   `json:"previous_commit"`
	NewCommit      string   `json:"new_commit"`
	Tag            string   `json:"tag"`
	CopiedPaths    []string `json:"copied_paths"`
	Changed        bool     `json:"changed"`
}

// DefaultTrackedPaths maps upstream Arutoria2024/Siyin paths to Siyin-Next paths.
func DefaultTrackedPaths() map[string]string {
	return map[string]string{
		"app/frontend":                        "sidecar",
		"packaging/staging/app/models/voices": "upstream/voices",
		"docs/runtime-lock.json":              "docs/runtime-lock.json",
		"docs/人声呼吸抑制与EQ处理规范.md":               "docs/人声呼吸抑制与EQ处理规范.md",
		"docs/licenses":                       "docs/licenses",
	}
}

// LoadLock reads upstream/lock.json under repoRoot.
func LoadLock(repoRoot string) (Lock, error) {
	p := filepath.Join(repoRoot, "upstream", "lock.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Lock{
				Repo:         DefaultRepo,
				Branch:       "main",
				TrackedPaths: DefaultTrackedPaths(),
			}, nil
		}
		return Lock{}, err
	}
	var l Lock
	if err := json.Unmarshal(raw, &l); err != nil {
		return Lock{}, err
	}
	if l.Repo == "" {
		l.Repo = DefaultRepo
	}
	if l.Branch == "" {
		l.Branch = "main"
	}
	if len(l.TrackedPaths) == 0 {
		l.TrackedPaths = DefaultTrackedPaths()
	}
	return l, nil
}

// SaveLock writes upstream/lock.json atomically.
func SaveLock(repoRoot string, l Lock) error {
	p := filepath.Join(repoRoot, "upstream", "lock.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// CheckUpdate queries GitHub API for the latest commit and release of Arutoria2024/Siyin.
func CheckUpdate(ctx context.Context, repoRoot string, apiBase string) (UpdateStatus, error) {
	lock, err := LoadLock(repoRoot)
	if err != nil {
		return UpdateStatus{}, err
	}
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	apiBase = strings.TrimRight(apiBase, "/")

	st := UpdateStatus{
		Repo:          lock.Repo,
		CurrentTag:    lock.Tag,
		CurrentCommit: lock.Commit,
		CheckedAt:     time.Now().Unix(),
	}

	httpClient := &http.Client{Timeout: 12 * time.Second}
	getJSON := func(u string, dst any) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "Siyin-Next/2.0")
		if tok := os.Getenv("GITHUB_TOKEN"); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
			return fmt.Errorf("GitHub API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return json.NewDecoder(resp.Body).Decode(dst)
	}

	var commitResp struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message string `json:"message"`
		} `json:"commit"`
	}
	if err := getJSON(fmt.Sprintf("%s/repos/%s/commits/%s", apiBase, lock.Repo, lock.Branch), &commitResp); err != nil {
		st.Error = err.Error()
		return st, err
	}
	st.LatestCommit = commitResp.SHA
	st.CommitMessage = strings.Split(strings.TrimSpace(commitResp.Commit.Message), "\n")[0]

	var relResp struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := getJSON(fmt.Sprintf("%s/repos/%s/releases/latest", apiBase, lock.Repo), &relResp); err == nil {
		st.LatestTag = relResp.TagName
		st.ReleaseURL = relResp.HTMLURL
	}

	st.HasUpdate = (st.LatestCommit != "" && st.LatestCommit != st.CurrentCommit) ||
		(st.LatestTag != "" && st.LatestTag != st.CurrentTag)
	return st, nil
}

// SyncFromSource copies tracked upstream paths (sidecar, voice manifests, runtime-lock,
// postprocess spec, licenses) from a local upstream checkout directory into repoRoot,
// without ever touching Siyin-Next Go source, user config.json, or API tokens.
func SyncFromSource(repoRoot, upstreamDir, commitSHA, tag string) (SyncResult, error) {
	lock, err := LoadLock(repoRoot)
	if err != nil {
		return SyncResult{}, err
	}
	res := SyncResult{
		PreviousCommit: lock.Commit,
		NewCommit:      commitSHA,
		Tag:            tag,
	}

	// Short-circuit when upstream commit and tag are already locked so daily cron
	// syncs never churn tracked files or rewrite synced_at timestamps.
	sameCommit := lock.Commit != "" && (commitSHA == "" || commitSHA == lock.Commit)
	sameTag := tag == "" || tag == lock.Tag
	if sameCommit && sameTag {
		if res.NewCommit == "" {
			res.NewCommit = lock.Commit
		}
		if res.Tag == "" {
			res.Tag = lock.Tag
		}
		return res, nil
	}

	for srcRel, dstRel := range lock.TrackedPaths {
		src := filepath.Join(upstreamDir, filepath.FromSlash(srcRel))
		info, err := os.Stat(src)
		if err != nil {
			continue
		}
		dst := filepath.Join(repoRoot, filepath.FromSlash(dstRel))
		if info.IsDir() {
			if err := copyDirClean(src, dst); err != nil {
				return res, fmt.Errorf("sync dir %s -> %s: %w", srcRel, dstRel, err)
			}
		} else {
			if err := copyFile(src, dst); err != nil {
				return res, fmt.Errorf("sync file %s -> %s: %w", srcRel, dstRel, err)
			}
		}
		res.CopiedPaths = append(res.CopiedPaths, dstRel)
	}

	if commitSHA != "" && commitSHA != lock.Commit {
		res.Changed = true
		lock.Commit = commitSHA
	}
	if tag != "" && tag != lock.Tag {
		res.Changed = true
		lock.Tag = tag
	}
	lock.SyncedAt = time.Now().UTC().Format(time.RFC3339)
	if err := SaveLock(repoRoot, lock); err != nil {
		return res, err
	}
	return res, nil
}

// SyncFromGit clones upstream shallowly into a temp directory and applies SyncFromSource.
// When the GitHub API confirms the upstream branch commit and latest release tag already
// match upstream/lock.json, it short-circuits cleanly without cloning or touching files.
func SyncFromGit(ctx context.Context, repoRoot string) (SyncResult, error) {
	lock, err := LoadLock(repoRoot)
	if err != nil {
		return SyncResult{}, err
	}
	latestTag := lock.Tag
	if st, err := CheckUpdate(ctx, repoRoot, ""); err == nil {
		if st.LatestTag != "" {
			latestTag = st.LatestTag
		}
		if !st.HasUpdate {
			return SyncResult{
				PreviousCommit: lock.Commit,
				NewCommit:      lock.Commit,
				Tag:            lock.Tag,
				Changed:        false,
			}, nil
		}
	}

	tmp, err := os.MkdirTemp("", "siyin-upstream-*")
	if err != nil {
		return SyncResult{}, err
	}
	defer os.RemoveAll(tmp)

	repoURL := "https://github.com/" + lock.Repo + ".git"
	cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", "--branch", lock.Branch, repoURL, tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		return SyncResult{}, fmt.Errorf("git clone %s failed: %s (%w)", repoURL, strings.TrimSpace(string(out)), err)
	}
	shaBytes, err := exec.CommandContext(ctx, "git", "-C", tmp, "rev-parse", "HEAD").Output()
	if err != nil {
		return SyncResult{}, err
	}
	sha := strings.TrimSpace(string(shaBytes))

	return SyncFromSource(repoRoot, tmp, sha, latestTag)
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".sync.tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func copyDirClean(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		if d.Name() == ".git" || d.Name() == "__pycache__" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}
