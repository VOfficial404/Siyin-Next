package webpanel

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesIndexAndAssets(t *testing.T) {
	h := Handler()
	stripped := http.StripPrefix("/web", h)

	cases := []struct {
		name        string
		handler     http.Handler
		path        string
		wantCode    int
		wantCT      string
		wantNoCache bool
	}{
		{"direct /web/", h, "/web/", http.StatusOK, "text/html; charset=utf-8", true},
		{"direct /", h, "/", http.StatusOK, "text/html; charset=utf-8", true},
		{"stripped /web/", stripped, "/web/", http.StatusOK, "text/html; charset=utf-8", true},
		{"direct /web/app.css", h, "/web/app.css", http.StatusOK, "text/css; charset=utf-8", true},
		{"stripped /web/app.css", stripped, "/web/app.css", http.StatusOK, "text/css; charset=utf-8", true},
		{"direct /web/app.js", h, "/web/app.js", http.StatusOK, "application/javascript; charset=utf-8", true},
		{"stripped /web/app.js", stripped, "/web/app.js", http.StatusOK, "application/javascript; charset=utf-8", true},
		{"direct /web/logo.png", h, "/web/logo.png", http.StatusOK, "image/png", false},
		{"stripped /web/logo.png", stripped, "/web/logo.png", http.StatusOK, "image/png", false},
		{"missing file", h, "/web/does-not-exist.js", http.StatusNotFound, "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			tc.handler.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("GET %s: status=%d, want %d", tc.path, rec.Code, tc.wantCode)
			}
			if tc.wantCT != "" && rec.Header().Get("Content-Type") != tc.wantCT {
				t.Fatalf("GET %s: Content-Type=%q, want %q", tc.path, rec.Header().Get("Content-Type"), tc.wantCT)
			}
			if tc.wantNoCache && rec.Header().Get("Cache-Control") != "no-cache" {
				t.Fatalf("GET %s: Cache-Control=%q, want no-cache", tc.path, rec.Header().Get("Cache-Control"))
			}
			if tc.wantCode == http.StatusOK && rec.Body.Len() == 0 {
				t.Fatalf("GET %s: empty body", tc.path)
			}
		})
	}

	// /web without trailing slash redirects cleanly to /web/
	req := httptest.NewRequest(http.MethodGet, "/web", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/web/" {
		t.Fatalf("GET /web: status=%d location=%q, want 302 -> /web/", rec.Code, rec.Header().Get("Location"))
	}

	// Non-GET/HEAD rejected with 405
	postReq := httptest.NewRequest(http.MethodPost, "/web/", nil)
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /web/: status=%d, want 405", postRec.Code)
	}
}

func TestLogoIsLeanPNG(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/web/logo.png", nil)
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("logo status=%d", rec.Code)
	}
	body := rec.Body.Bytes()
	pngMagic := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	if !bytes.HasPrefix(body, pngMagic) {
		t.Fatalf("logo.png missing PNG magic header")
	}
	if len(body) > 128*1024 {
		t.Fatalf("logo.png too large for embedded CLI binary: %d bytes", len(body))
	}
}

func TestOfflineZeroCDNAndUIAnchors(t *testing.T) {
	h := Handler()

	fetchStr := func(p string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d", p, rec.Code)
		}
		return rec.Body.String()
	}

	html := fetchStr("/web/")
	css := fetchStr("/web/app.css")
	js := fetchStr("/web/app.js")
	combined := html + "\n" + css + "\n" + js

	forbiddenCDNs := []string{
		"https://cdn.",
		"http://cdn.",
		"unpkg.com",
		"fonts.googleapis.com",
		"fonts.gstatic.com",
		"cdn.jsdelivr.net",
		"cdnjs.cloudflare.com",
	}
	for _, bad := range forbiddenCDNs {
		if strings.Contains(strings.ToLower(combined), bad) {
			t.Fatalf("found forbidden external CDN reference %q in embedded webpanel assets", bad)
		}
	}

	// GitHub update repo must be strictly locked (no editable repo input or save button).
	forbiddenRepoEditControls := []string{
		"upd-repo-input",
		"upd-save-repo-btn",
		"保存仓库",
	}
	for _, bad := range forbiddenRepoEditControls {
		if strings.Contains(html, bad) || strings.Contains(js, bad) {
			t.Fatalf("found forbidden editable update repo control %q in embedded webpanel assets", bad)
		}
	}

	htmlAnchors := []string{
		`id="login-form"`,
		`id="login-token"`,
		`id="tab-studio"`,
		`id="tab-library"`,
		`id="tab-bot"`,
		`id="tab-monitor"`,
		`id="tab-settings"`,
		`id="topbar-update-pill"`,
		`id="audio-player"`,
		`id="mon-chart-svg"`,
		"实时试听",
		"加入队列合成",
		"AstrBot",
		"Grok Bot",
		"Meta Muse",
		"Claude / Cursor",
		"手机 / 远程设备",
		"角色扮演 (RP)",
		"GPU 温度",
		"显存占用",
		"GPU 负载",
		"应用版本与 GitHub 更新",
		`id="upd-repo-readonly"`,
		"固定官方源",
		"docker compose pull",
		"关于与致谢",
		"https://github.com/Arutoria2024/Siyin",
		"访问原项目 Arutoria2024/Siyin",
	}
	for _, anchor := range htmlAnchors {
		if !strings.Contains(html, anchor) {
			t.Errorf("index.html missing expected UI anchor %q", anchor)
		}
	}

	cssTokens := []string{
		"#111214",
		"#181A1D",
		"#F6F6F4",
		"#387868",
		"#5AB29C",
		"prefers-color-scheme: dark",
	}
	for _, tok := range cssTokens {
		if !strings.Contains(css, tok) {
			t.Errorf("app.css missing expected palette/theme token %q", tok)
		}
	}

	jsAnchors := []string{
		"siyin_token",
		"/api/v1/status",
		"/v1/audio/speech",
		"/api/v1/tasks",
		"/audio/master.wav",
		"/export",
		"/api/v1/queue/pause",
		"/api/v1/admin/tokens",
		"/api/v1/admin/tokens/revoke",
		"/api/v1/admin/update/check",
		"/api/v1/admin/update/config",
		"/api/v1/admin/upstream",
		"/api/v1/admin/params",
		"/api/v1/admin/service/start",
		"upd-repo-readonly",
		"云电脑本机 CPU",
		"setup-cloud-cpu.sh",
		"127.0.0.1:9881",
		"--max-time 180",
		"SKILL-local-cpu.md",
		"SKILL-roleplay.md",
		"复制发语音附加规则",
		"siyin-voice-addon",
		"siyin-voice-addon-cpu",
	}
	for _, anchor := range jsAnchors {
		if !strings.Contains(js, anchor) {
			t.Errorf("app.js missing expected API/feature anchor %q", anchor)
		}
	}
}
