package runtime

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/api"
)

const upstreamReleaseAPI = "https://api.github.com/repos/Arutoria2024/Siyin/releases/latest"

// Installer handles one-click download, SHA-256 verification, split-zip assembly,
// and extraction of the upstream Arutoria2024/Siyin portable runtime (engine + models + python + ffmpeg).
type Installer struct {
	mu              sync.RWMutex
	mgr             *Manager
	progress        api.InstallProgress
	cancel          context.CancelFunc
	releaseAPI      string
	allowNonWindows bool
}

// NewInstaller binds an Installer to a runtime Manager.
func NewInstaller(mgr *Manager) *Installer {
	ins := &Installer{
		mgr:        mgr,
		progress:   api.InstallProgress{Phase: "idle"},
		releaseAPI: upstreamReleaseAPI,
	}
	ins.refreshReady()
	return ins
}

// Status returns the current runtime readiness and download progress.
func (ins *Installer) Status() api.InstallProgress {
	ins.refreshReady()
	ins.mu.RLock()
	defer ins.mu.RUnlock()
	return ins.progress
}

func (ins *Installer) refreshReady() {
	ins.mgr.mu.Lock()
	cfg := ins.mgr.cfg
	ins.mgr.mu.Unlock()

	eng, modelsDir, _, py := ins.mgr.resolvePaths(cfg)
	var missing []string
	if _, err := os.Stat(eng); err != nil {
		missing = append(missing, "推理引擎 (gsv_server)")
	}
	if _, err := os.Stat(filepath.Join(modelsDir, "voices", "si")); err != nil {
		missing = append(missing, "角色音色模型 (models/voices/si)")
	}
	if py == "" {
		missing = append(missing, "Python 运行时 (用于文本前端)")
	}
	ins.mu.Lock()
	ins.progress.Missing = missing
	ins.progress.Ready = len(missing) == 0
	if ins.progress.Ready && ins.progress.Phase == "idle" {
		ins.progress.Message = "本地推理引擎与「祀」音色模型已就绪"
	} else if !ins.progress.Ready && ins.progress.Phase == "idle" {
		ins.progress.Message = "尚未安装本地推理引擎与模型，可点击一键从上游 Release 下载（约 2.8 GB）或选择已有祀音目录"
	}
	ins.mu.Unlock()
}

// ValidateInstallOptions validates and normalizes optional mirror prefix and proxy URL.
func ValidateInstallOptions(opts api.InstallOptions) (api.InstallOptions, error) {
	if strings.ContainsAny(opts.MirrorPrefix, "\r\n") {
		return api.InstallOptions{}, errors.New("镜像前缀不能包含换行字符")
	}
	if strings.ContainsAny(opts.ProxyURL, "\r\n") {
		return api.InstallOptions{}, errors.New("代理地址不能包含换行字符")
	}
	out := api.InstallOptions{
		MirrorPrefix: strings.TrimSpace(opts.MirrorPrefix),
		ProxyURL:     strings.TrimSpace(opts.ProxyURL),
	}
	if out.MirrorPrefix != "" {
		if strings.ContainsAny(out.MirrorPrefix, " \t\r\n") {
			return api.InstallOptions{}, errors.New("镜像前缀不能包含空白或换行字符")
		}
		u, err := url.Parse(out.MirrorPrefix)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Opaque != "" {
			return api.InstallOptions{}, fmt.Errorf("无效镜像前缀 %q（需为 http:// 或 https:// 开头的完整地址，如 https://ghfast.top/）", out.MirrorPrefix)
		}
		if u.RawQuery != "" || u.Fragment != "" {
			return api.InstallOptions{}, fmt.Errorf("镜像前缀不能包含查询参数或锚点：%q", out.MirrorPrefix)
		}
		out.MirrorPrefix = strings.TrimRight(out.MirrorPrefix, "/") + "/"
	}
	if out.ProxyURL != "" {
		if strings.ContainsAny(out.ProxyURL, " \t\r\n") {
			return api.InstallOptions{}, errors.New("代理地址不能包含空白或换行字符")
		}
		u, err := url.Parse(out.ProxyURL)
		switch {
		case err != nil, u.Host == "", u.Opaque != "":
			return api.InstallOptions{}, fmt.Errorf("无效代理地址 %q（示例：http://127.0.0.1:7890 或 socks5://127.0.0.1:1080）", out.ProxyURL)
		case u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h":
			return api.InstallOptions{}, fmt.Errorf("不支持的代理协议 %q（仅支持 http/https/socks5）", u.Scheme)
		}
	}
	return out, nil
}

// RewriteDownloadURL safely applies an optional validated mirror prefix to a download URL.
func RewriteDownloadURL(rawURL, mirrorPrefix string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Opaque != "" {
		return "", fmt.Errorf("无效下载地址：%q", rawURL)
	}
	if strings.TrimSpace(mirrorPrefix) == "" {
		return rawURL, nil
	}
	norm, err := ValidateInstallOptions(api.InstallOptions{MirrorPrefix: mirrorPrefix})
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(rawURL, norm.MirrorPrefix) {
		return rawURL, nil
	}
	return norm.MirrorPrefix + rawURL, nil
}

func buildInstallHTTPClient(opts api.InstallOptions) (*http.Client, error) {
	var tr *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok && base != nil {
		tr = base.Clone()
	} else {
		tr = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	if opts.ProxyURL != "" {
		pu, err := url.Parse(opts.ProxyURL)
		if err != nil {
			return nil, err
		}
		tr.Proxy = http.ProxyURL(pu)
	}
	return &http.Client{Transport: tr, Timeout: 0}, nil
}

// StartDownload launches asynchronous download & installation from upstream Release.
// Optional InstallOptions may be passed as a variadic second argument, or via StartDownloadWithOptions.
func (ins *Installer) StartDownload(onComplete func(), opts ...api.InstallOptions) error {
	var opt api.InstallOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	return ins.StartDownloadWithOptions(opt, onComplete)
}

// StartDownloadWithOptions launches asynchronous download & installation with optional mirror prefix / proxy URL.
func (ins *Installer) StartDownloadWithOptions(opts api.InstallOptions, onComplete func()) error {
	normOpts, err := ValidateInstallOptions(opts)
	if err != nil {
		return err
	}

	ins.mu.Lock()
	if ins.progress.Active {
		ins.mu.Unlock()
		return errors.New("下载安装正在进行中")
	}
	ctx, cancel := context.WithCancel(context.Background())
	ins.cancel = cancel
	ins.progress = api.InstallProgress{
		Active:  true,
		Phase:   "querying",
		Message: "正在查询上游 Arutoria2024/Siyin 最新便携版发布包…",
	}
	ins.mu.Unlock()

	go func() {
		defer func() {
			ins.mu.Lock()
			ins.progress.Active = false
			ins.cancel = nil
			ins.mu.Unlock()
			ins.refreshReady()
		}()
		if err := ins.runDownload(ctx, normOpts); err != nil {
			ins.mu.Lock()
			ins.progress.Phase = "error"
			ins.progress.Error = err.Error()
			ins.progress.Message = "安装未完成：" + err.Error()
			ins.mu.Unlock()
			return
		}
		ins.mu.Lock()
		ins.progress.Phase = "done"
		ins.progress.Percent = 100
		ins.progress.Message = "上游引擎与「祀」音色模型安装完成！"
		ins.mu.Unlock()
		if onComplete != nil {
			onComplete()
		}
	}()
	return nil
}

// Cancel aborts an in-progress download.
func (ins *Installer) Cancel() {
	ins.mu.Lock()
	c := ins.cancel
	ins.mu.Unlock()
	if c != nil {
		c()
	}
}

type releaseAsset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

func (ins *Installer) runDownload(ctx context.Context, opts api.InstallOptions) error {
	if !ins.allowNonWindows && goruntime.GOOS != "windows" {
		return fmt.Errorf("上游官方预编译便携包目前仅提供 Windows x64；%s 请按 docs/MODEL_AND_RUNTIME.md 准备 gsv_server 或连接局域网 Windows 主机", goruntime.GOOS)
	}

	ins.mgr.mu.Lock()
	appRoot := ins.mgr.cfg.AppRoot
	ins.mgr.mu.Unlock()

	httpClient, err := buildInstallHTTPClient(opts)
	if err != nil {
		return err
	}
	apiURL := ins.releaseAPI
	if apiURL == "" {
		apiURL = upstreamReleaseAPI
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Siyin-Next/2.0")
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("连接 GitHub 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub API 返回 HTTP %d", resp.StatusCode)
	}
	var rel struct {
		TagName string         `json:"tag_name"`
		Assets  []releaseAsset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return err
	}

	var parts []releaseAsset
	var shaAsset *releaseAsset
	for i := range rel.Assets {
		a := rel.Assets[i]
		lower := strings.ToLower(a.Name)
		if strings.Contains(lower, "portable") && (strings.HasSuffix(lower, ".zip") || strings.Contains(lower, ".zip.")) {
			parts = append(parts, a)
		}
		if lower == "sha256sums-portable.txt" {
			shaAsset = &rel.Assets[i]
		}
	}
	if len(parts) == 0 {
		return fmt.Errorf("未在 Release %s 中找到 portable 压缩包", rel.TagName)
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Name < parts[j].Name })

	var totalSize int64
	for _, p := range parts {
		totalSize += p.Size
	}
	ins.mu.Lock()
	ins.progress.ReleaseTag = rel.TagName
	ins.progress.TotalBytes = totalSize
	ins.progress.Phase = "downloading"
	ins.mu.Unlock()

	cacheDir := filepath.Join(appRoot, ".download-cache", rel.TagName)
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}

	// Optional SHA-256 manifest
	expectedSHA := map[string]string{}
	if shaAsset != nil {
		shaURL, rerr := RewriteDownloadURL(shaAsset.URL, opts.MirrorPrefix)
		if rerr != nil {
			return rerr
		}
		if raw, err := fetchSmall(ctx, httpClient, shaURL); err == nil {
			sc := bufio.NewScanner(strings.NewReader(string(raw)))
			for sc.Scan() {
				fields := strings.Fields(sc.Text())
				if len(fields) >= 2 {
					expectedSHA[fields[1]] = strings.ToLower(fields[0])
				}
			}
		}
	}

	// Download all split parts with HTTP Range resume support.
	var downloadedBefore int64
	partPaths := make([]string, 0, len(parts))
	for _, part := range parts {
		dlURL, rerr := RewriteDownloadURL(part.URL, opts.MirrorPrefix)
		if rerr != nil {
			return rerr
		}
		part.URL = dlURL
		dst := filepath.Join(cacheDir, part.Name)
		partPaths = append(partPaths, dst)
		if err := ins.downloadPart(ctx, httpClient, part, dst, downloadedBefore, totalSize); err != nil {
			return err
		}
		downloadedBefore += part.Size
	}

	// Verify SHA-256 checksums if provided.
	if len(expectedSHA) > 0 {
		ins.mu.Lock()
		ins.progress.Phase = "verifying"
		ins.progress.Message = "正在校验下载分卷 SHA-256 完整性…"
		ins.mu.Unlock()
		for i, part := range parts {
			if want, ok := expectedSHA[part.Name]; ok {
				got, err := fileSHA256(partPaths[i])
				if err != nil {
					return err
				}
				if got != want {
					_ = os.Remove(partPaths[i])
					return fmt.Errorf("%s 校验失败（文件可能损坏，已删除，请重试）", part.Name)
				}
			}
		}
	}

	// Concatenate split zip parts if > 1 part.
	zipPath := partPaths[0]
	if len(partPaths) > 1 {
		ins.mu.Lock()
		ins.progress.Phase = "extracting"
		ins.progress.Message = "正在合并便携版分卷…"
		ins.mu.Unlock()
		combined := filepath.Join(cacheDir, "combined.zip")
		if err := concatFiles(partPaths, combined); err != nil {
			return err
		}
		defer os.Remove(combined)
		zipPath = combined
	}

	// Extract runtime folders (engine, models, python, tools) directly into appRoot.
	ins.mu.Lock()
	ins.progress.Phase = "extracting"
	ins.progress.Message = "正在解压引擎、模型与运行环境到本机目录…"
	ins.mu.Unlock()
	if err := extractRuntimeFromZip(zipPath, appRoot); err != nil {
		return err
	}
	_ = os.RemoveAll(cacheDir)
	return nil
}

func (ins *Installer) downloadPart(ctx context.Context, cli *http.Client, part releaseAsset, dst string, baseDone, grandTotal int64) error {
	var existing int64
	if st, err := os.Stat(dst); err == nil {
		existing = st.Size()
		if existing == part.Size && part.Size > 0 {
			ins.mu.Lock()
			ins.progress.DownloadedBytes = baseDone + existing
			if grandTotal > 0 {
				ins.progress.Percent = float64(ins.progress.DownloadedBytes) / float64(grandTotal) * 100
			}
			ins.mu.Unlock()
			return nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, part.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Siyin-Next/2.0")
	if existing > 0 && existing < part.Size {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existing))
	}
	resp, err := cli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	flags := os.O_CREATE | os.O_WRONLY
	if resp.StatusCode == http.StatusPartialContent {
		flags |= os.O_APPEND
	} else if resp.StatusCode == http.StatusOK {
		flags |= os.O_TRUNC
		existing = 0
	} else {
		return fmt.Errorf("下载 %s 失败: HTTP %d", part.Name, resp.StatusCode)
	}

	f, err := os.OpenFile(dst, flags, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, 256*1024)
	written := existing
	lastTick := time.Now()
	var windowBytes int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			written += int64(n)
			windowBytes += int64(n)
			if dt := time.Since(lastTick); dt >= 300*time.Millisecond {
				speed := float64(windowBytes) / (1024 * 1024) / dt.Seconds()
				done := baseDone + written
				pct := 0.0
				if grandTotal > 0 {
					pct = float64(done) / float64(grandTotal) * 100
				}
				ins.mu.Lock()
				ins.progress.CurrentFile = part.Name
				ins.progress.DownloadedBytes = done
				ins.progress.Percent = pct
				ins.progress.SpeedMBps = speed
				ins.progress.Message = fmt.Sprintf("正在下载 %s (%.1f%% · %.1f MB/s)", part.Name, pct, speed)
				ins.mu.Unlock()
				lastTick = time.Now()
				windowBytes = 0
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return rerr
		}
	}
	done := baseDone + written
	pct := 0.0
	if grandTotal > 0 {
		pct = float64(done) / float64(grandTotal) * 100
	}
	ins.mu.Lock()
	ins.progress.CurrentFile = part.Name
	ins.progress.DownloadedBytes = done
	ins.progress.Percent = pct
	ins.mu.Unlock()
	return nil
}

func fetchSmall(ctx context.Context, cli *http.Client, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Siyin-Next/2.0")
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256*1024))
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func concatFiles(srcs []string, dst string) error {
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 1024*1024)
	for _, s := range srcs {
		in, err := os.Open(s)
		if err != nil {
			return err
		}
		_, cerr := io.CopyBuffer(out, in, buf)
		in.Close()
		if cerr != nil {
			return cerr
		}
	}
	return nil
}

func extractRuntimeFromZip(zipPath, appRoot string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("打开压缩包失败：%w", err)
	}
	defer zr.Close()

	cleanRoot := filepath.Clean(appRoot)
	for _, f := range zr.File {
		norm := filepath.ToSlash(f.Name)
		// Locate `/app/(engine|models|python|tools)/...` inside any top-level portable folder.
		idx := strings.Index(norm, "/app/")
		var rel string
		if idx >= 0 {
			rel = norm[idx+len("/app/"):]
		} else if strings.HasPrefix(norm, "app/") {
			rel = strings.TrimPrefix(norm, "app/")
		} else {
			continue
		}
		allowed := strings.HasPrefix(rel, "engine/") ||
			strings.HasPrefix(rel, "models/") ||
			strings.HasPrefix(rel, "python/") ||
			strings.HasPrefix(rel, "tools/")
		if !allowed || rel == "" {
			continue
		}
		target := filepath.Join(cleanRoot, filepath.FromSlash(rel))
		if !strings.HasPrefix(filepath.Clean(target), cleanRoot+string(os.PathSeparator)) {
			continue // guard zip-slip
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		_, cerr := io.Copy(out, rc)
		out.Close()
		rc.Close()
		if cerr != nil {
			return cerr
		}
	}
	return nil
}

// LocalIPv4Addresses returns usable non-loopback IPv4 addresses sorted with private LAN IPs first.
func LocalIPv4Addresses() []api.LocalIPInfo {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []api.LocalIPInfo
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsUnspecified() {
				continue
			}
			out = append(out, api.LocalIPInfo{Interface: iface.Name, Address: ip4.String()})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		pi := net.ParseIP(out[i].Address).IsPrivate()
		pj := net.ParseIP(out[j].Address).IsPrivate()
		if pi != pj {
			return pi
		}
		return out[i].Interface < out[j].Interface
	})
	return out
}
