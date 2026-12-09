package gateway

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Arutoria2024/Siyin-Next/internal/api"
	"github.com/Arutoria2024/Siyin-Next/internal/audio"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
	"github.com/Arutoria2024/Siyin-Next/internal/version"
)

func isValidWAV(b []byte) bool {
	return len(b) > 44 && bytes.HasPrefix(b, []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WAVE"))
}

func isValidMP3(b []byte) bool {
	if len(b) < 128 {
		return false
	}
	// ID3v2 header or MPEG ADTS/MP3 frame sync (0xFF 0xE0..0xFF)
	if bytes.HasPrefix(b, []byte("ID3")) {
		return true
	}
	return b[0] == 0xFF && (b[1]&0xE0) == 0xE0
}

// TestBotCompat_AstrBotOpenAITTS verifies the exact OpenAI TTS wire format used by AstrBot,
// including placeholder voice mapping ("alloy" -> "si") over remote client-token auth.
func TestBotCompat_AstrBotOpenAITTS(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	payload := `{"model":"tts-1","voice":"alloy","input":"你好，我是祀。","response_format":"wav"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(payload))
	req.RemoteAddr = "203.0.113.10:41001"
	req.Header.Set("Authorization", "Bearer bot-token")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("AstrBot OpenAI TTS failed: HTTP %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "audio/wav" {
		t.Fatalf("expected Content-Type audio/wav, got %q", ct)
	}
	if voice := rec.Header().Get("X-Voice"); voice != "si" {
		t.Fatalf("expected placeholder voice 'alloy' to map to X-Voice='si', got %q", voice)
	}
	if !isValidWAV(rec.Body.Bytes()) {
		t.Fatalf("expected valid RIFF/WAVE payload, got %d bytes", rec.Body.Len())
	}
}

// TestBotCompat_AstrBotGPTSoVITSv2 verifies both legacy GET /tts?token=... query auth
// and full astrbot_plugin_GPT_SoVITS POST /tts JSON payload compatibility.
func TestBotCompat_AstrBotGPTSoVITSv2(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	// 1. Missing token must be rejected with 401.
	qNoAuth := url.Values{
		"text":         {"你好"},
		"text_lang":    {"zh"},
		"speed_factor": {"0.88"},
		"media_type":   {"wav"},
	}
	reqNoAuth := httptest.NewRequest(http.MethodGet, "/tts?"+qNoAuth.Encode(), nil)
	reqNoAuth.RemoteAddr = "203.0.113.11:41002"
	recNoAuth := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recNoAuth, reqNoAuth)
	if recNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token on GET /tts, got %d", recNoAuth.Code)
	}

	// 2. GET /tts with ?token=<clientToken> query auth (no Authorization header).
	q := url.Values{
		"text":         {"你好"},
		"text_lang":    {"zh"},
		"speed_factor": {"0.88"},
		"media_type":   {"wav"},
		"token":        {"bot-token"},
	}
	reqGet := httptest.NewRequest(http.MethodGet, "/tts?"+q.Encode(), nil)
	reqGet.RemoteAddr = "203.0.113.11:41003"
	recGet := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("AstrBot GET /tts?token= failed: HTTP %d: %s", recGet.Code, recGet.Body.String())
	}
	if ct := recGet.Header().Get("Content-Type"); ct != "audio/wav" {
		t.Fatalf("expected Content-Type audio/wav, got %q", ct)
	}
	if !isValidWAV(recGet.Body.Bytes()) {
		t.Fatalf("expected valid WAV from GET /tts, got %d bytes", recGet.Body.Len())
	}

	// 3. POST /tts with full astrbot_plugin_GPT_SoVITS JSON payload.
	postBody := `{
		"text": "你好，我是祀。",
		"text_lang": "zh",
		"ref_audio_path": "voices/si/ref.wav",
		"prompt_text": "这是参考音频文本。",
		"prompt_lang": "zh",
		"text_split_method": "cut5",
		"speed_factor": 0.88,
		"streaming_mode": false,
		"media_type": "wav",
		"batch_size": 1,
		"top_k": 5,
		"top_p": 1.0,
		"temperature": 1.0
	}`
	reqPost := httptest.NewRequest(http.MethodPost, "/tts", strings.NewReader(postBody))
	reqPost.RemoteAddr = "203.0.113.11:41004"
	reqPost.Header.Set("Authorization", "Bearer bot-token")
	reqPost.Header.Set("Content-Type", "application/json")
	recPost := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusOK {
		t.Fatalf("AstrBot POST /tts failed: HTTP %d: %s", recPost.Code, recPost.Body.String())
	}
	if ct := recPost.Header().Get("Content-Type"); ct != "audio/wav" {
		t.Fatalf("expected Content-Type audio/wav from POST /tts, got %q", ct)
	}
	if !isValidWAV(recPost.Body.Bytes()) {
		t.Fatalf("expected valid WAV from POST /tts, got %d bytes", recPost.Body.Len())
	}
}

// TestBotCompat_GrokBotAndMuseSkillCurl verifies the exact SKILL.md curl request format
// used by Grok Bot (both Cloud-PC local CPU and remote GPU) and Meta Muse.
func TestBotCompat_GrokBotAndMuseSkillCurl(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	payload := `{"model":"siyin-v5turbo","voice":"si","input":"你好，我是祀。","response_format":"wav","speed":0.88}`
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(payload))
	req.RemoteAddr = "198.51.100.22:42001"
	req.Header.Set("Authorization", "Bearer bot-token")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Grok Bot / Meta Muse SKILL.md curl failed: HTTP %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "audio/wav" {
		t.Fatalf("expected Content-Type audio/wav, got %q", ct)
	}
	if voice := rec.Header().Get("X-Voice"); voice != "si" {
		t.Fatalf("expected X-Voice=si, got %q", voice)
	}
	if !isValidWAV(rec.Body.Bytes()) {
		t.Fatalf("expected valid WAV payload, got %d bytes", rec.Body.Len())
	}
}

// TestBotCompat_GrokBotAndMuseStreamableHTTPMCP verifies POST /mcp tts_speak with
// return_audio=true returns BOTH structured text metadata (with audio_url) AND a standard
// MCP audio content block, and that GET <audio_url> returns byte-for-byte identical audio.
func TestBotCompat_GrokBotAndMuseStreamableHTTPMCP(t *testing.T) {
	srv, cfg, cleanup := setupTestServer(t)
	defer cleanup()

	callSpeak := func(t *testing.T, format, wantMime string, validate func([]byte) bool) {
		t.Helper()
		rpcBody := `{"jsonrpc":"2.0","id":101,"method":"tools/call","params":{"name":"tts_speak","arguments":{"text":"你好","format":"` + format + `","return_audio":true}}}`
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(rpcBody))
		req.RemoteAddr = "198.51.100.30:43001"
		req.Header.Set("Authorization", "Bearer bot-token")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("POST /mcp tts_speak(%s) failed: HTTP %d: %s", format, rec.Code, rec.Body.String())
		}

		var env struct {
			JSONRPC string `json:"jsonrpc"`
			ID      any    `json:"id"`
			Error   any    `json:"error"`
			Result  struct {
				IsError bool `json:"isError"`
				Content []struct {
					Type     string `json:"type"`
					Text     string `json:"text"`
					MimeType string `json:"mimeType"`
					Data     string `json:"data"`
				} `json:"content"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal MCP response: %v (raw=%s)", err, rec.Body.String())
		}
		if env.Error != nil || env.Result.IsError {
			t.Fatalf("MCP tts_speak(%s) returned error: %s", format, rec.Body.String())
		}
		if len(env.Result.Content) != 2 {
			t.Fatalf("expected 2 MCP content blocks (text + audio), got %d: %s", len(env.Result.Content), rec.Body.String())
		}

		// content[0]: text JSON metadata with audio_url
		c0 := env.Result.Content[0]
		if c0.Type != "text" {
			t.Fatalf("expected content[0].type=text, got %q", c0.Type)
		}
		var meta struct {
			OK       bool   `json:"ok"`
			AudioURL string `json:"audio_url"`
			Format   string `json:"format"`
			MimeType string `json:"mime_type"`
			Bytes    int    `json:"bytes"`
		}
		if err := json.Unmarshal([]byte(c0.Text), &meta); err != nil {
			t.Fatalf("unmarshal content[0].text metadata: %v (text=%s)", err, c0.Text)
		}
		if !meta.OK || !strings.HasPrefix(meta.AudioURL, "/api/v1/mcp/audio/") || meta.Format != format {
			t.Fatalf("unexpected content[0] metadata: %+v", meta)
		}

		// content[1]: standard MCP audio block
		c1 := env.Result.Content[1]
		if c1.Type != "audio" || c1.MimeType != wantMime || c1.Data == "" {
			t.Fatalf("unexpected content[1] audio block: type=%q mimeType=%q dataLen=%d", c1.Type, c1.MimeType, len(c1.Data))
		}
		decoded, err := base64.StdEncoding.DecodeString(c1.Data)
		if err != nil {
			t.Fatalf("base64 decode content[1].data: %v", err)
		}
		if !validate(decoded) {
			t.Fatalf("decoded MCP %s audio failed format validation (%d bytes)", format, len(decoded))
		}
		if meta.Bytes != len(decoded) {
			t.Fatalf("metadata bytes (%d) != decoded audio length (%d)", meta.Bytes, len(decoded))
		}

		// Unauthenticated fetch of audio_url must fail with 401.
		reqUnauth := httptest.NewRequest(http.MethodGet, meta.AudioURL, nil)
		reqUnauth.RemoteAddr = "198.51.100.30:43002"
		recUnauth := httptest.NewRecorder()
		srv.Handler().ServeHTTP(recUnauth, reqUnauth)
		if recUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for unauthenticated GET %s, got %d", meta.AudioURL, recUnauth.Code)
		}

		// Authenticated GET <audio_url> must return identical bytes.
		reqFetch := httptest.NewRequest(http.MethodGet, meta.AudioURL, nil)
		reqFetch.RemoteAddr = "198.51.100.30:43003"
		reqFetch.Header.Set("Authorization", "Bearer bot-token")
		recFetch := httptest.NewRecorder()
		srv.Handler().ServeHTTP(recFetch, reqFetch)
		if recFetch.Code != http.StatusOK {
			t.Fatalf("GET %s failed: HTTP %d: %s", meta.AudioURL, recFetch.Code, recFetch.Body.String())
		}
		if ct := recFetch.Header().Get("Content-Type"); ct != wantMime {
			t.Fatalf("GET %s Content-Type: want %q, got %q", meta.AudioURL, wantMime, ct)
		}
		if !bytes.Equal(recFetch.Body.Bytes(), decoded) {
			t.Fatalf("GET %s bytes (%d) do not match MCP base64 audio bytes (%d)", meta.AudioURL, recFetch.Body.Len(), len(decoded))
		}
	}

	// Deterministic WAV check (always works without FFmpeg).
	callSpeak(t, "wav", "audio/wav", isValidWAV)

	// If FFmpeg is available on this host, also verify MP3 transcoding end-to-end.
	if audio.FindFFmpeg(cfg) != "" {
		callSpeak(t, "mp3", "audio/mpeg", isValidMP3)
	}
}

// TestBotCompat_ClaudeCursorMCPRBAC verifies that a RoleClient token can invoke
// tts_status, tts_list_voices, tts_speak, and tts_warmup, while being denied
// admin mutating tools (tts_set_params, tts_switch_voice, tts_set_reference).
func TestBotCompat_ClaudeCursorMCPRBAC(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	invokeMCP := func(name string, args map[string]any, remoteAddr, token string) (int, bool, string) {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      name,
				"arguments": args,
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(payload))
		req.RemoteAddr = remoteAddr
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		var env struct {
			Result struct {
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		return rec.Code, env.Result.IsError, rec.Body.String()
	}

	// Allowed tools for RoleClient (tested from remote IP as Claude/Cursor HTTP MCP client).
	allowed := []struct {
		name string
		args map[string]any
	}{
		{"tts_status", map[string]any{}},
		{"tts_list_voices", map[string]any{}},
		{"tts_speak", map[string]any{"text": "RBAC 语音测试", "format": "wav"}},
		{"tts_warmup", map[string]any{"text": "你好"}},
	}
	for _, tc := range allowed {
		code, isErr, raw := invokeMCP(tc.name, tc.args, "192.168.10.20:51000", "bot-token")
		if code != http.StatusOK || isErr {
			t.Fatalf("RoleClient MUST be allowed to call %s: code=%d isErr=%v body=%s", tc.name, code, isErr, raw)
		}
	}

	// Denied admin tools for RoleClient (both remote and loopback).
	denied := []struct {
		name string
		args map[string]any
	}{
		{"tts_set_params", map[string]any{"speed_factor": 1.05}},
		{"tts_switch_voice", map[string]any{"name": "si"}},
		{"tts_set_reference", map[string]any{"voice": "si", "ref_audio_path": "x.wav", "prompt_text": "hi"}},
	}
	for _, addr := range []string{"192.168.10.20:51001", "127.0.0.1:51002"} {
		for _, tc := range denied {
			code, isErr, raw := invokeMCP(tc.name, tc.args, addr, "bot-token")
			if code != http.StatusOK || !isErr || !strings.Contains(raw, "admin permission required") {
				t.Fatalf("RoleClient at %s MUST be denied %s: code=%d isErr=%v body=%s", addr, tc.name, code, isErr, raw)
			}
		}
	}
}

// TestBotCompat_LockedUpdateRepoImmutability verifies that POST /api/v1/admin/update/config
// ignores any attempt to mutate the compile-time locked GitHub repository while honoring
// ignored_version, both in memory and in persisted config.json.
func TestBotCompat_LockedUpdateRepoImmutability(t *testing.T) {
	srv, cfg, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/admin/update/config",
		strings.NewReader(`{"repo":"evil/fake","ignored_version":"v9.9.9"}`),
	)
	req.RemoteAddr = "127.0.0.1:52001"
	req.Header.Set("Authorization", "Bearer adm-token")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/admin/update/config failed: HTTP %d: %s", rec.Code, rec.Body.String())
	}

	var st api.AppUpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal update status: %v", err)
	}
	if st.Repo != version.Repo {
		t.Fatalf("repo MUST remain locked to %q, got %q", version.Repo, st.Repo)
	}
	if st.IgnoredVersion != "v9.9.9" {
		t.Fatalf("expected ignored_version='v9.9.9', got %q", st.IgnoredVersion)
	}

	// Verify GET /api/v1/update still reports version.Repo and v9.9.9.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/update", nil)
	reqGet.RemoteAddr = "127.0.0.1:52002"
	reqGet.Header.Set("Authorization", "Bearer bot-token")
	recGet := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/update failed: HTTP %d", recGet.Code)
	}
	var stGet api.AppUpdateStatus
	_ = json.Unmarshal(recGet.Body.Bytes(), &stGet)
	if stGet.Repo != version.Repo || stGet.IgnoredVersion != "v9.9.9" {
		t.Fatalf("GET /api/v1/update mismatch: %+v", stGet)
	}

	// Verify persisted config.json never contains "evil/fake" and reloads cleanly with version.Repo.
	cfgPath := filepath.Join(cfg.AppRoot, "config.json")
	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read persisted config.json: %v", err)
	}
	if strings.Contains(string(rawCfg), "evil/fake") {
		t.Fatalf("persisted config.json must not contain evil/fake: %s", string(rawCfg))
	}
	reloaded, err := config.Load(cfgPath, cfg.AppRoot)
	if err != nil {
		t.Fatalf("reload config.json: %v", err)
	}
	if reloaded.Update.Repo != version.Repo || reloaded.Update.IgnoredVersion != "v9.9.9" {
		t.Fatalf("reloaded update config mismatch: %+v", reloaded.Update)
	}
}
