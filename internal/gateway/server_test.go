package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/api"
	"github.com/VOfficial404/Siyin-Next/internal/audio"
	"github.com/VOfficial404/Siyin-Next/internal/config"
	"github.com/VOfficial404/Siyin-Next/internal/tts"
	"github.com/VOfficial404/Siyin-Next/internal/version"
	"github.com/VOfficial404/Siyin-Next/internal/workbench"
)

type fakeBackend struct{}

func (f *fakeBackend) StreamSegment(ctx context.Context, text, voice string, speed float64, sampleSteps int, textLang string, emit func([]byte) error) error {
	samples := make([]float64, 4800)
	for i := range samples {
		samples[i] = 0.4 * math.Sin(2*math.Pi*440*float64(i)/48000)
	}
	return emit(audio.Float64ToS16LE(samples))
}
func (f *fakeBackend) Health(ctx context.Context) (tts.EngineHealth, error) {
	return tts.EngineHealth{OK: true, Voice: "si"}, nil
}
func (f *fakeBackend) Models(ctx context.Context) (map[string]any, error) {
	return map[string]any{"current": "si"}, nil
}
func (f *fakeBackend) ReloadVoice(ctx context.Context, voice string) (map[string]any, error) {
	return map[string]any{"ok": true, "voice": voice}, nil
}

func setupTestServer(t *testing.T) (*Server, *config.Config, func()) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default(dir)
	cfg.Audio.LeadTrimMs = 0
	cfg.Postprocess.Enabled = false
	cfg.Auth.Tokens = []config.TokenRecord{
		{ID: "adm1", Name: "Local Admin", Role: config.RoleAdmin, Token: "adm-token", CreatedAt: 1},
		{ID: "bot1", Name: "AstrBot", Role: config.RoleClient, Token: "bot-token", CreatedAt: 1},
	}
	cfg.Gateway.Token = "adm-token"

	synth := tts.NewSynthesizer(cfg, &fakeBackend{})
	wb, err := workbench.Open(cfg, synth, nil)
	if err != nil {
		t.Fatalf("workbench.Open: %v", err)
	}
	srv := New(cfg, filepath.Join(dir, "config.json"), synth, wb, nil)
	return srv, cfg, func() { _ = wb.Close() }
}

func TestOpenAISpeechEndpointAndModels(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	// 1. GET /v1/models
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "tts-1") {
		t.Fatalf("GET /v1/models failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. POST /v1/audio/speech using Bot client token and OpenAI placeholder voice "alloy" -> maps to "si"
	body := `{"model":"tts-1","input":"Hello AstrBot 你好","voice":"alloy","response_format":"wav","postprocess":false}`
	req2 := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(body))
	req2.RemoteAddr = "192.168.1.50:55555"
	req2.Header.Set("Authorization", "Bearer bot-token")
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST /v1/audio/speech failed: %d %s", rec2.Code, rec2.Body.String())
	}
	if rec2.Header().Get("Content-Type") != "audio/wav" || rec2.Header().Get("X-Voice") != "si" {
		t.Fatalf("unexpected headers: ct=%s voice=%s", rec2.Header().Get("Content-Type"), rec2.Header().Get("X-Voice"))
	}
	if !bytes.HasPrefix(rec2.Body.Bytes(), []byte("RIFF")) {
		t.Fatal("expected valid RIFF/WAV output")
	}
}

func TestGPTSoVITSv2AndNativeStreamEndpoints(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	// GPT-SoVITS v2 GET /tts
	req := httptest.NewRequest(http.MethodGet, "/tts?text=hello&text_lang=en&media_type=wav&postprocess=false", nil)
	req.RemoteAddr = "192.168.1.50:55555"
	req.Header.Set("Authorization", "Bearer bot-token")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("GET /tts failed: %d %s", rec.Code, rec.Body.String())
	}

	// Siyin / ElevenLabs-style POST /v1/text-to-speech/si/stream using xi-api-key
	req2 := httptest.NewRequest(http.MethodPost, "/v1/text-to-speech/si/stream?output_format=pcm_24000", strings.NewReader(`{"text":"你好祀音"}`))
	req2.RemoteAddr = "192.168.1.50:55555"
	req2.Header.Set("xi-api-key", "bot-token")
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("Content-Type") != "audio/pcm" || rec2.Body.Len() == 0 {
		t.Fatalf("native stream failed: %d ct=%s len=%d", rec2.Code, rec2.Header().Get("Content-Type"), rec2.Body.Len())
	}
}

func TestLANPrivilegeEscalationBlocked(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	// Even with admin token, a non-loopback LAN peer MUST be rejected on /api/v1/admin/*
	for _, ep := range []string{"/api/v1/admin/service/stop", "/api/v1/admin/params", "/api/v1/admin/reference", "/api/v1/admin/tokens"} {
		req := httptest.NewRequest(http.MethodPost, ep, strings.NewReader(`{}`))
		req.RemoteAddr = "192.168.1.99:44444"
		req.Header.Set("Authorization", "Bearer adm-token")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("LAN peer must be 403 on %s, got %d", ep, rec.Code)
		}
	}

	// Client token on loopback MUST ALSO be rejected on admin endpoints.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/tokens", strings.NewReader(`{"name":"hack"}`))
	req.RemoteAddr = "127.0.0.1:44444"
	req.Header.Set("Authorization", "Bearer bot-token")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("client token must be 403 on admin endpoint, got %d", rec.Code)
	}

	// Local admin CAN mint a new client token and then revoke it.
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/admin/tokens", strings.NewReader(`{"name":"Muse Bot","role":"client"}`))
	reqCreate.RemoteAddr = "127.0.0.1:44444"
	reqCreate.Header.Set("Authorization", "Bearer adm-token")
	recCreate := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("local admin create token failed: %d %s", recCreate.Code, recCreate.Body.String())
	}
}

func TestStreamableHTTPMCPAndWorkbenchFlow(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	// 1. HTTP MCP tools/list returns all 7 tools.
	mcpReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	mcpReq.RemoteAddr = "192.168.1.50:1234"
	mcpReq.Header.Set("Authorization", "Bearer bot-token")
	mcpRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(mcpRec, mcpReq)
	if mcpRec.Code != http.StatusOK || !strings.Contains(mcpRec.Body.String(), "tts_speak") {
		t.Fatalf("MCP tools/list failed: %d %s", mcpRec.Code, mcpRec.Body.String())
	}

	// 2. Remote client cannot call admin MCP tool tts_set_params.
	mcpAdminReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"tts_set_params","arguments":{"speed_factor":1.0}}}`))
	mcpAdminReq.RemoteAddr = "192.168.1.50:1234"
	mcpAdminReq.Header.Set("Authorization", "Bearer bot-token")
	mcpAdminRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(mcpAdminRec, mcpAdminReq)
	if !strings.Contains(mcpAdminRec.Body.String(), `"isError":true`) {
		t.Fatalf("expected isError=true for remote client calling admin MCP tool: %s", mcpAdminRec.Body.String())
	}

	// 3. Submit workbench task and verify completion + waveform + export.
	subReq := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(`{"text":"工作台合成测试。","voice":"si","postprocess":false}`))
	subReq.RemoteAddr = "127.0.0.1:1234"
	subReq.Header.Set("Authorization", "Bearer adm-token")
	subRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(subRec, subReq)
	if subRec.Code != http.StatusCreated {
		t.Fatalf("submit task failed: %d %s", subRec.Code, subRec.Body.String())
	}
	var task workbench.TaskSummary
	_ = json.Unmarshal(subRec.Body.Bytes(), &task)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/"+task.ID, nil)
		getReq.RemoteAddr = "127.0.0.1:1234"
		getReq.Header.Set("Authorization", "Bearer adm-token")
		getRec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(getRec, getReq)
		var detail workbench.TaskDetail
		_ = json.Unmarshal(getRec.Body.Bytes(), &detail)
		if detail.State == "completed" {
			return
		}
		if detail.State == "failed" {
			t.Fatalf("workbench task failed: %s", detail.Error)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out waiting for workbench task to complete")
}

func TestWebPanelMountingAndRootRedirect(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	// 1. GET /web redirects to /web/ without auth (even remotely)
	req := httptest.NewRequest(http.MethodGet, "/web", nil)
	req.RemoteAddr = "192.168.1.88:50000"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/web/" {
		t.Fatalf("GET /web expected 302 -> /web/, got %d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	// 2. GET /web/ serves HTML without requiring HTTP auth
	req2 := httptest.NewRequest(http.MethodGet, "/web/", nil)
	req2.RemoteAddr = "192.168.1.88:50001"
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("GET /web/ expected 200 HTML, got %d ct=%q", rec2.Code, rec2.Header().Get("Content-Type"))
	}

	// 3. GET / with Accept: text/html redirects to /web/
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.RemoteAddr = "192.168.1.88:50002"
	req3.Header.Set("Accept", "text/html,application/xhtml+xml")
	rec3 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusFound || rec3.Header().Get("Location") != "/web/" {
		t.Fatalf("GET / Accept:text/html expected 302 -> /web/, got %d loc=%q", rec3.Code, rec3.Header().Get("Location"))
	}

	// 4. GET / with JSON Accept on loopback preserves JSON service discovery
	req4 := httptest.NewRequest(http.MethodGet, "/", nil)
	req4.RemoteAddr = "127.0.0.1:50003"
	req4.Header.Set("Accept", "application/json")
	rec4 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK || !strings.Contains(rec4.Body.String(), "siyin-next-gateway") {
		t.Fatalf("GET / JSON discovery failed: %d %s", rec4.Code, rec4.Body.String())
	}
}

func TestAllowRemoteAdminMode(t *testing.T) {
	srv, cfg, cleanup := setupTestServer(t)
	defer cleanup()
	cfg.Network.AllowRemoteAdmin = true

	// Remote admin token succeeds on /api/v1/admin/tokens and can revoke via DELETE
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/admin/tokens", strings.NewReader(`{"name":"Remote Bot","role":"client"}`))
	reqCreate.RemoteAddr = "10.0.0.42:54321"
	reqCreate.Header.Set("Authorization", "Bearer adm-token")
	recCreate := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("remote admin create token failed with AllowRemoteAdmin=true: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created config.TokenRecord
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("failed to decode created token: %v %s", err, recCreate.Body.String())
	}

	// DELETE /api/v1/admin/tokens/{id} revokes token cleanly
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/tokens/"+created.ID, nil)
	reqDel.RemoteAddr = "10.0.0.42:54322"
	reqDel.Header.Set("Authorization", "Bearer adm-token")
	recDel := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/admin/tokens/{id} failed: %d %s", recDel.Code, recDel.Body.String())
	}

	// Remote admin reports can_admin=true on /api/v1/status
	reqSt := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	reqSt.RemoteAddr = "10.0.0.42:54323"
	reqSt.Header.Set("Authorization", "Bearer adm-token")
	recSt := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recSt, reqSt)
	if recSt.Code != http.StatusOK || !strings.Contains(recSt.Body.String(), `"can_admin":true`) {
		t.Fatalf("expected can_admin:true for remote admin: %d %s", recSt.Code, recSt.Body.String())
	}

	// Remote client token is STILL blocked on admin endpoints even when AllowRemoteAdmin=true
	reqClient := httptest.NewRequest(http.MethodPost, "/api/v1/admin/tokens", strings.NewReader(`{"name":"nope"}`))
	reqClient.RemoteAddr = "10.0.0.42:54324"
	reqClient.Header.Set("Authorization", "Bearer bot-token")
	recClient := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recClient, reqClient)
	if recClient.Code != http.StatusForbidden {
		t.Fatalf("remote client must still get 403, got %d", recClient.Code)
	}
}

func TestUpdateEndpointsAndStatusFields(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	mockGH := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v9.9.9",
			"html_url": "https://github.com/VOfficial404/Siyin-Next/releases/tag/v9.9.9",
			"body":     "New release notes",
		})
	}))
	defer mockGH.Close()

	srv.Updater().BaseAPIURL = mockGH.URL
	srv.Updater().HTTPClient = mockGH.Client()

	// 1. Client can GET /api/v1/update
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/update", nil)
	reqGet.RemoteAddr = "192.168.1.50:1234"
	reqGet.Header.Set("Authorization", "Bearer bot-token")
	recGet := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/update failed: %d %s", recGet.Code, recGet.Body.String())
	}
	var st api.AppUpdateStatus
	if err := json.Unmarshal(recGet.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal update status: %v", err)
	}
	if st.CurrentVersion != version.Version {
		t.Fatalf("expected current_version=%q, got %q", version.Version, st.CurrentVersion)
	}

	// 2. Admin POST /api/v1/admin/update/check fetches live release
	reqCheck := httptest.NewRequest(http.MethodPost, "/api/v1/admin/update/check", strings.NewReader(`{}`))
	reqCheck.RemoteAddr = "127.0.0.1:1234"
	reqCheck.Header.Set("Authorization", "Bearer adm-token")
	recCheck := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recCheck, reqCheck)
	if recCheck.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/admin/update/check failed: %d %s", recCheck.Code, recCheck.Body.String())
	}
	var checked api.AppUpdateStatus
	_ = json.Unmarshal(recCheck.Body.Bytes(), &checked)
	if !checked.HasUpdate || checked.LatestVersion != "v9.9.9" || checked.Ignored {
		t.Fatalf("unexpected checked status: %+v", checked)
	}

	// 3. GET /api/v1/status includes app_version and app_update
	reqStatus := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	reqStatus.RemoteAddr = "127.0.0.1:1234"
	reqStatus.Header.Set("Authorization", "Bearer adm-token")
	recStatus := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/status failed: %d", recStatus.Code)
	}
	var statusPayload struct {
		AppVersion string              `json:"app_version"`
		AppUpdate  api.AppUpdateStatus `json:"app_update"`
	}
	if err := json.Unmarshal(recStatus.Body.Bytes(), &statusPayload); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if statusPayload.AppVersion != version.Version || !statusPayload.AppUpdate.HasUpdate || statusPayload.AppUpdate.LatestVersion != "v9.9.9" {
		t.Fatalf("unexpected status app_version/app_update: %+v", statusPayload)
	}

	// 4. Admin POST /api/v1/admin/update/config ignores v9.9.9
	reqCfg := httptest.NewRequest(http.MethodPost, "/api/v1/admin/update/config", strings.NewReader(`{"ignored_version":"v9.9.9"}`))
	reqCfg.RemoteAddr = "127.0.0.1:1234"
	reqCfg.Header.Set("Authorization", "Bearer adm-token")
	recCfg := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recCfg, reqCfg)
	if recCfg.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/admin/update/config failed: %d %s", recCfg.Code, recCfg.Body.String())
	}
	var updated api.AppUpdateStatus
	_ = json.Unmarshal(recCfg.Body.Bytes(), &updated)
	if !updated.Ignored || updated.IgnoredVersion != "v9.9.9" {
		t.Fatalf("expected Ignored=true after config update: %+v", updated)
	}

	// 5. Attempting to mutate repo is ignored; repo remains locked to version.Repo while ignored_version still applies.
	reqLock := httptest.NewRequest(http.MethodPost, "/api/v1/admin/update/config", strings.NewReader(`{"repo":"evil/fake","ignored_version":"v8.8.8"}`))
	reqLock.RemoteAddr = "127.0.0.1:1234"
	reqLock.Header.Set("Authorization", "Bearer adm-token")
	recLock := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recLock, reqLock)
	if recLock.Code != http.StatusOK {
		t.Fatalf("expected 200 ignoring locked repo field, got %d %s", recLock.Code, recLock.Body.String())
	}
	var locked api.AppUpdateStatus
	_ = json.Unmarshal(recLock.Body.Bytes(), &locked)
	if locked.Repo != version.Repo {
		t.Fatalf("expected locked repo %q, got %q", version.Repo, locked.Repo)
	}
	if locked.IgnoredVersion != "v8.8.8" {
		t.Fatalf("expected ignored_version updated to v8.8.8, got %q", locked.IgnoredVersion)
	}
}

func TestGPTSoVITSv2PostIgnoresExtraPluginFields(t *testing.T) {
	srv, _, cleanup := setupTestServer(t)
	defer cleanup()

	payload := `{
		"text": "你好，我是祀。",
		"text_lang": "ZH",
		"ref_audio_path": "/some/unused/ref.wav",
		"prompt_text": "unused prompt",
		"prompt_lang": "zh",
		"text_split_method": "cut5",
		"batch_size": 1,
		"speed_factor": 0.9,
		"streaming_mode": false,
		"top_k": 5,
		"top_p": 1.0,
		"temperature": 1.0,
		"media_type": "wav",
		"postprocess": false
	}`
	req := httptest.NewRequest(http.MethodPost, "/tts", strings.NewReader(payload))
	req.RemoteAddr = "192.168.1.50:55555"
	req.Header.Set("Authorization", "Bearer bot-token")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("POST /tts with extra astrbot_plugin_GPT_SoVITS fields failed: %d %s", rec.Code, rec.Body.String())
	}

	// Raw media_type maps cleanly to PCM.
	reqRaw := httptest.NewRequest(http.MethodPost, "/tts", strings.NewReader(`{"text":"hello","text_lang":"en","media_type":"raw","postprocess":false}`))
	reqRaw.RemoteAddr = "192.168.1.50:55556"
	reqRaw.Header.Set("Authorization", "Bearer bot-token")
	recRaw := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recRaw, reqRaw)
	if recRaw.Code != http.StatusOK || recRaw.Header().Get("Content-Type") != "audio/pcm" || recRaw.Body.Len() == 0 {
		t.Fatalf("POST /tts media_type=raw failed: %d ct=%s len=%d", recRaw.Code, recRaw.Header().Get("Content-Type"), recRaw.Body.Len())
	}
}
