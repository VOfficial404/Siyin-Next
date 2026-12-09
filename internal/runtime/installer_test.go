package runtime

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/api"
	"github.com/VOfficial404/Siyin-Next/internal/config"
)

func buildMockPortableZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"Siyin-v1.1.0-portable/app/engine/gsv_server.exe":            "fake-engine-win",
		"Siyin-v1.1.0-portable/app/engine/gsv_server":                "fake-engine-unix",
		"Siyin-v1.1.0-portable/app/models/voices/si/manifest.json":   `{"name":"si"}`,
		"Siyin-v1.1.0-portable/app/python/pythonw.exe":               "fake-python-win",
		"Siyin-v1.1.0-portable/app/python/python3":                   "fake-python-unix",
		"Siyin-v1.1.0-portable/app/tools/ffmpeg/ffmpeg.exe":          "fake-ffmpeg",
		"Siyin-v1.1.0-portable/README.txt":                           "should-be-ignored",
		"Siyin-v1.1.0-portable/app/engine/../../zipslip-escape.txt":  "must-not-extract",
	}
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func waitForInstallDone(t *testing.T, ins *Installer, timeout time.Duration) api.InstallProgress {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st := ins.Status()
		if !st.Active && st.Phase != "idle" {
			return st
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for installer; last status=%+v", ins.Status())
	return api.InstallProgress{}
}

func TestValidateInstallOptionsAndRewriteURL(t *testing.T) {
	opts, err := ValidateInstallOptions(api.InstallOptions{
		MirrorPrefix: "  https://ghfast.top  ",
		ProxyURL:     "  http://127.0.0.1:7890 ",
	})
	if err != nil {
		t.Fatalf("expected valid options, got %v", err)
	}
	if opts.MirrorPrefix != "https://ghfast.top/" {
		t.Fatalf("expected normalized trailing slash, got %q", opts.MirrorPrefix)
	}
	if opts.ProxyURL != "http://127.0.0.1:7890" {
		t.Fatalf("unexpected proxy url %q", opts.ProxyURL)
	}

	raw := "https://github.com/Arutoria2024/Siyin/releases/download/v1.1.0/Siyin-portable.zip.001"
	got, err := RewriteDownloadURL(raw, "https://ghfast.top")
	if err != nil {
		t.Fatalf("RewriteDownloadURL failed: %v", err)
	}
	want := "https://ghfast.top/" + raw
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	// Must not double-prefix.
	got2, err := RewriteDownloadURL(got, "https://ghfast.top/")
	if err != nil || got2 != want {
		t.Fatalf("double prefix check failed: got=%q err=%v", got2, err)
	}

	// Unsafe mirror prefixes must be rejected.
	badMirrors := []string{
		"file:///etc/passwd",
		"javascript:alert(1)",
		"ftp://mirror.example.com/",
		"https://",
		"not-a-url",
		"https://ghfast.top/?inject=1",
		"https://ghfast.top/#frag",
		"https://ghfast.top/\nX-Evil: 1",
		"https:opaque.example/path",
	}
	for _, bad := range badMirrors {
		if _, err := RewriteDownloadURL(raw, bad); err == nil {
			t.Fatalf("expected mirror prefix %q to be rejected", bad)
		}
	}

	// Unsafe proxy URLs must be rejected.
	badProxies := []string{
		"ftp://127.0.0.1:21",
		"http://",
		"://broken",
		"http://127.0.0.1:7890\r\n",
	}
	for _, bad := range badProxies {
		if _, err := ValidateInstallOptions(api.InstallOptions{ProxyURL: bad}); err == nil {
			t.Fatalf("expected proxy url %q to be rejected", bad)
		}
	}
	// SOCKS5 proxy must be accepted.
	if _, err := ValidateInstallOptions(api.InstallOptions{ProxyURL: "socks5://127.0.0.1:1080"}); err != nil {
		t.Fatalf("expected socks5 proxy to be valid, got %v", err)
	}
}

func TestInstallerSplitZipDownloadAndSHA256(t *testing.T) {
	zipBytes := buildMockPortableZip(t)
	mid := len(zipBytes) / 2
	part1 := zipBytes[:mid]
	part2 := zipBytes[mid:]

	shaManifest := fmt.Sprintf("%s  Siyin-v1.1.0-portable.zip.001\n%s  Siyin-v1.1.0-portable.zip.002\n",
		sha256Hex(part1), sha256Hex(part2))

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v1.1.0",
				"assets": []map[string]any{
					{"name": "Siyin-v1.1.0-portable.zip.002", "size": len(part2), "browser_download_url": srvURL + "/dl/part2"},
					{"name": "Siyin-v1.1.0-portable.zip.001", "size": len(part1), "browser_download_url": srvURL + "/dl/part1"},
					{"name": "SHA256SUMS-portable.txt", "size": len(shaManifest), "browser_download_url": srvURL + "/dl/sha256"},
				},
			})
		case "/dl/part1":
			_, _ = w.Write(part1)
		case "/dl/part2":
			_, _ = w.Write(part2)
		case "/dl/sha256":
			_, _ = w.Write([]byte(shaManifest))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	appRoot := t.TempDir()
	cfg := config.Default(appRoot)
	mgr := NewManager(cfg)
	ins := NewInstaller(mgr)
	ins.releaseAPI = srv.URL + "/releases/latest"
	ins.allowNonWindows = true

	var completed atomic.Bool
	if err := ins.StartDownloadWithOptions(api.InstallOptions{}, func() {
		completed.Store(true)
	}); err != nil {
		t.Fatalf("StartDownloadWithOptions failed: %v", err)
	}

	st := waitForInstallDone(t, ins, 10*time.Second)
	if st.Phase != "done" || st.Error != "" {
		t.Fatalf("expected phase=done without error, got %+v", st)
	}
	if !completed.Load() {
		t.Fatal("expected onComplete callback to be invoked")
	}
	if !st.Ready {
		t.Fatalf("expected runtime Ready=true after extraction, missing=%v", st.Missing)
	}

	// Verify extracted files and zip-slip protection.
	if b, err := os.ReadFile(filepath.Join(appRoot, "models", "voices", "si", "manifest.json")); err != nil || !strings.Contains(string(b), `"si"`) {
		t.Fatalf("expected extracted voice manifest, got err=%v content=%q", err, string(b))
	}
	if _, err := os.Stat(filepath.Join(appRoot, "README.txt")); err == nil {
		t.Fatal("non-runtime README.txt should not be extracted")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(appRoot), "zipslip-escape.txt")); err == nil {
		t.Fatal("zip-slip file must not be extracted outside appRoot")
	}
	if _, err := os.Stat(filepath.Join(appRoot, ".download-cache", "v1.1.0")); err == nil {
		t.Fatal("download cache should be removed after successful extraction")
	}
}

func TestInstallerSHA256MismatchDeletesCorruptPart(t *testing.T) {
	zipBytes := buildMockPortableZip(t)
	mid := len(zipBytes) / 2
	part1 := zipBytes[:mid]
	part2 := zipBytes[mid:]

	badManifest := fmt.Sprintf("%s  Siyin-v1.1.0-portable.zip.001\n%s  Siyin-v1.1.0-portable.zip.002\n",
		sha256Hex(part1), strings.Repeat("0", 64))

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v1.1.0",
				"assets": []map[string]any{
					{"name": "Siyin-v1.1.0-portable.zip.001", "size": len(part1), "browser_download_url": srvURL + "/dl/part1"},
					{"name": "Siyin-v1.1.0-portable.zip.002", "size": len(part2), "browser_download_url": srvURL + "/dl/part2"},
					{"name": "SHA256SUMS-portable.txt", "size": len(badManifest), "browser_download_url": srvURL + "/dl/sha256"},
				},
			})
		case "/dl/part1":
			_, _ = w.Write(part1)
		case "/dl/part2":
			_, _ = w.Write(part2)
		case "/dl/sha256":
			_, _ = w.Write([]byte(badManifest))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	appRoot := t.TempDir()
	ins := NewInstaller(NewManager(config.Default(appRoot)))
	ins.releaseAPI = srv.URL + "/releases/latest"
	ins.allowNonWindows = true

	if err := ins.StartDownloadWithOptions(api.InstallOptions{}, nil); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	st := waitForInstallDone(t, ins, 10*time.Second)
	if st.Phase != "error" || !strings.Contains(st.Error, "校验失败") {
		t.Fatalf("expected SHA256 verification failure, got %+v", st)
	}
	// Corrupted part2 should have been deleted.
	if _, err := os.Stat(filepath.Join(appRoot, ".download-cache", "v1.1.0", "Siyin-v1.1.0-portable.zip.002")); err == nil {
		t.Fatal("expected corrupted part2 to be removed on SHA256 mismatch")
	}
}

func TestInstallerHTTPRangeResume(t *testing.T) {
	zipBytes := buildMockPortableZip(t)
	shaManifest := fmt.Sprintf("%s  Siyin-v1.1.0-portable.zip\n", sha256Hex(zipBytes))

	var sawRange atomic.Bool
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v1.1.0",
				"assets": []map[string]any{
					{"name": "Siyin-v1.1.0-portable.zip", "size": len(zipBytes), "browser_download_url": srvURL + "/dl/all"},
					{"name": "SHA256SUMS-portable.txt", "size": len(shaManifest), "browser_download_url": srvURL + "/dl/sha256"},
				},
			})
		case "/dl/sha256":
			_, _ = w.Write([]byte(shaManifest))
		case "/dl/all":
			rng := r.Header.Get("Range")
			if strings.HasPrefix(rng, "bytes=") && strings.HasSuffix(rng, "-") {
				off, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(rng, "bytes="), "-"))
				if err == nil && off > 0 && off < len(zipBytes) {
					sawRange.Store(true)
					w.WriteHeader(http.StatusPartialContent)
					_, _ = w.Write(zipBytes[off:])
					return
				}
			}
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	appRoot := t.TempDir()
	cacheDir := filepath.Join(appRoot, ".download-cache", "v1.1.0")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	partial := len(zipBytes) / 3
	if err := os.WriteFile(filepath.Join(cacheDir, "Siyin-v1.1.0-portable.zip"), zipBytes[:partial], 0o644); err != nil {
		t.Fatal(err)
	}

	ins := NewInstaller(NewManager(config.Default(appRoot)))
	ins.releaseAPI = srv.URL + "/releases/latest"
	ins.allowNonWindows = true

	if err := ins.StartDownloadWithOptions(api.InstallOptions{}, nil); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	st := waitForInstallDone(t, ins, 10*time.Second)
	if st.Phase != "done" || st.Error != "" {
		t.Fatalf("expected done after range resume, got %+v", st)
	}
	if !sawRange.Load() {
		t.Fatal("expected HTTP Range header on resumed download")
	}
}

func TestInstallerMirrorPrefixAndProxyURL(t *testing.T) {
	zipBytes := buildMockPortableZip(t)
	shaManifest := fmt.Sprintf("%s  Siyin-v1.1.0-portable.zip\n", sha256Hex(zipBytes))

	// 1. Test MirrorPrefix rewriting end-to-end.
	var mirrorHits atomic.Int32
	mirrorSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Mirror receives /https://github.com/... as request path.
		mirrorHits.Add(1)
		switch {
		case strings.HasSuffix(r.URL.Path, "/Siyin-v1.1.0-portable.zip"):
			_, _ = w.Write(zipBytes)
		case strings.HasSuffix(r.URL.Path, "/SHA256SUMS-portable.txt"):
			_, _ = w.Write([]byte(shaManifest))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mirrorSrv.Close()

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.1.0",
			"assets": []map[string]any{
				{"name": "Siyin-v1.1.0-portable.zip", "size": len(zipBytes), "browser_download_url": "https://github.com/Arutoria2024/Siyin/releases/download/v1.1.0/Siyin-v1.1.0-portable.zip"},
				{"name": "SHA256SUMS-portable.txt", "size": len(shaManifest), "browser_download_url": "https://github.com/Arutoria2024/Siyin/releases/download/v1.1.0/SHA256SUMS-portable.txt"},
			},
		})
	}))
	defer apiSrv.Close()

	appRoot1 := t.TempDir()
	ins1 := NewInstaller(NewManager(config.Default(appRoot1)))
	ins1.releaseAPI = apiSrv.URL
	ins1.allowNonWindows = true

	if err := ins1.StartDownloadWithOptions(api.InstallOptions{MirrorPrefix: mirrorSrv.URL}, nil); err != nil {
		t.Fatalf("mirror start failed: %v", err)
	}
	st1 := waitForInstallDone(t, ins1, 10*time.Second)
	if st1.Phase != "done" || st1.Error != "" {
		t.Fatalf("mirror download failed: %+v", st1)
	}
	if mirrorHits.Load() < 2 {
		t.Fatalf("expected mirror server to serve manifest + zip, got %d hits", mirrorHits.Load())
	}

	// 2. Test ProxyURL routing end-to-end via an HTTP forward proxy.
	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		// Forward HTTP request to the target server.
		outReq, err := http.NewRequestWithContext(r.Context(), r.Method, r.RequestURI, r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		resp, err := http.DefaultTransport.RoundTrip(outReq)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for k, vv := range resp.Header {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()

	// Note: Go's ProxyURL is used for non-loopback or explicit http:// hostnames; use local test host.
	var originURL string
	originSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v1.1.0",
				"assets": []map[string]any{
					{"name": "Siyin-v1.1.0-portable.zip", "size": len(zipBytes), "browser_download_url": originURL + "/dl/zip"},
					{"name": "SHA256SUMS-portable.txt", "size": len(shaManifest), "browser_download_url": originURL + "/dl/sha"},
				},
			})
		case "/dl/zip":
			_, _ = w.Write(zipBytes)
		case "/dl/sha":
			_, _ = w.Write([]byte(shaManifest))
		default:
			http.NotFound(w, r)
		}
	}))
	defer originSrv.Close()
	originURL = originSrv.URL

	appRoot2 := t.TempDir()
	ins2 := NewInstaller(NewManager(config.Default(appRoot2)))
	ins2.releaseAPI = originSrv.URL + "/releases/latest"
	ins2.allowNonWindows = true

	if err := ins2.StartDownloadWithOptions(api.InstallOptions{ProxyURL: proxySrv.URL}, nil); err != nil {
		t.Fatalf("proxy start failed: %v", err)
	}
	st2 := waitForInstallDone(t, ins2, 10*time.Second)
	if st2.Phase != "done" || st2.Error != "" {
		t.Fatalf("proxy download failed: %+v", st2)
	}
	if proxyHits.Load() < 3 {
		t.Fatalf("expected requests to route through proxy, got %d hits", proxyHits.Load())
	}

	// 3. Invalid options must fail synchronously without setting Active=true.
	if err := ins2.StartDownloadWithOptions(api.InstallOptions{MirrorPrefix: "file:///etc/passwd"}, nil); err == nil {
		t.Fatal("expected invalid mirror prefix to fail synchronously")
	}
}

func TestFirewallHelpers(t *testing.T) {
	rn1 := FirewallRuleName(`D:\AICode\Siyin-Next\siyin-app.exe`)
	rn2 := FirewallRuleName(`d:\aicode\siyin-next\siyin-app.exe`)
	if !strings.HasPrefix(rn1, "SiYinNext-LAN-") || len(rn1) != len("SiYinNext-LAN-")+12 {
		t.Fatalf("unexpected rule name format: %q", rn1)
	}
	if rn1 != rn2 {
		t.Fatalf("expected case-insensitive deterministic rule name: %q vs %q", rn1, rn2)
	}

	st := GetFirewallStatus(9890, false)
	if st.Port != 9890 {
		t.Fatalf("expected port 9890, got %d", st.Port)
	}
	if goruntime.GOOS == "windows" {
		if !strings.HasPrefix(st.RuleName, "SiYinNext-LAN-") {
			t.Fatalf("expected SiYinNext-LAN- rule name, got %q", st.RuleName)
		}
		if !strings.Contains(st.Command, "-RemoteAddress LocalSubnet") || !strings.Contains(st.Command, "-LocalPort 9890") {
			t.Fatalf("expected valid PowerShell firewall command, got %q", st.Command)
		}
		switch st.State {
		case "allowed", "disabled", "missing", "unknown":
		default:
			t.Fatalf("unexpected Windows firewall state: %q", st.State)
		}
	} else {
		if st.State != "unsupported" {
			t.Fatalf("expected unsupported state on %s, got %q", goruntime.GOOS, st.State)
		}
	}
}

func TestManagerResolvePathsSidecarFallbackAndDoctorFFmpeg(t *testing.T) {
	appRoot := t.TempDir()
	// Create runtime files in appRoot (engine, models, python, bundled tools/ffmpeg) WITHOUT appRoot/sidecar.
	engName := "gsv_server"
	pyName := "python3"
	ffName := "ffmpeg"
	if goruntime.GOOS == "windows" {
		engName = "gsv_server.exe"
		pyName = "pythonw.exe"
		ffName = "ffmpeg.exe"
	}
	for _, rel := range []string{
		filepath.Join("engine", engName),
		filepath.Join("models", "voices", "si", "manifest.json"),
		filepath.Join("python", pyName),
		filepath.Join("tools", "ffmpeg", ffName),
	} {
		p := filepath.Join(appRoot, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Create a fake repo working directory containing sidecar/text_sidecar.py and chdir into it.
	repoDir := t.TempDir()
	wantSidecar := filepath.Join(repoDir, "sidecar", "text_sidecar.py")
	if err := os.MkdirAll(filepath.Dir(wantSidecar), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wantSidecar, []byte("# sidecar"), 0o644); err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repoDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	mgr := NewManager(config.Default(appRoot))
	_, _, sidecarScript, _ := mgr.resolvePaths(mgr.cfg)
	// Resolve symlinks on macOS /tmp -> /private/tmp before comparing.
	evalWant, _ := filepath.EvalSymlinks(wantSidecar)
	evalGot, _ := filepath.EvalSymlinks(sidecarScript)
	if evalWant == "" {
		evalWant = wantSidecar
	}
	if evalGot == "" {
		evalGot = sidecarScript
	}
	if !strings.EqualFold(filepath.Clean(evalGot), filepath.Clean(evalWant)) {
		t.Fatalf("expected sidecar fallback %q, got %q", evalWant, evalGot)
	}

	items := mgr.Doctor()
	var foundSidecarOK, foundFFmpegOK bool
	wantFF := filepath.Join(appRoot, "tools", "ffmpeg", ffName)
	for _, it := range items {
		if strings.Contains(it.Name, "text_sidecar.py") && it.OK {
			foundSidecarOK = true
		}
		if it.Name == "FFmpeg" && it.OK && strings.EqualFold(filepath.Clean(it.Detail), filepath.Clean(wantFF)) {
			foundFFmpegOK = true
		}
	}
	if !foundSidecarOK {
		t.Fatalf("expected Doctor to find sidecar via cwd fallback, items=%+v", items)
	}
	if !foundFFmpegOK {
		t.Fatalf("expected Doctor to find bundled FFmpeg at %q, items=%+v", wantFF, items)
	}
}
