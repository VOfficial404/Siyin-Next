package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeOps struct {
	mu           sync.Mutex
	calls        []string
	lastArgs     map[string]map[string]any
	statusErr    error
	setParamsErr error
}

func newFakeOps() *fakeOps {
	return &fakeOps{lastArgs: map[string]map[string]any{}}
}

func (f *fakeOps) record(name string, args map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, name)
	if args != nil {
		cp := make(map[string]any, len(args))
		for k, v := range args {
			cp[k] = v
		}
		f.lastArgs[name] = cp
	}
}

func (f *fakeOps) callCount(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == name {
			n++
		}
	}
	return n
}

func (f *fakeOps) Status(ctx context.Context) (any, error) {
	f.record("tts_status", nil)
	if f.statusErr != nil {
		return nil, f.statusErr
	}
	return map[string]any{"engine_ok": true, "voice": "si", "queue": 0}, nil
}

func (f *fakeOps) ListVoices(ctx context.Context) (any, error) {
	f.record("tts_list_voices", nil)
	return map[string]any{"voices": []string{"si", "siq8"}}, nil
}

func (f *fakeOps) Speak(ctx context.Context, args map[string]any) (any, error) {
	f.record("tts_speak", args)
	return map[string]any{"path": "out/mcp_test.wav", "duration_s": 1.25}, nil
}

func (f *fakeOps) SetParams(ctx context.Context, args map[string]any) (any, error) {
	f.record("tts_set_params", args)
	if f.setParamsErr != nil {
		return nil, f.setParamsErr
	}
	return map[string]any{"updated": true, "speed_factor": args["speed_factor"]}, nil
}

func (f *fakeOps) SetReference(ctx context.Context, args map[string]any) (any, error) {
	f.record("tts_set_reference", args)
	return map[string]any{"voice": args["voice"], "updated": true}, nil
}

func (f *fakeOps) SwitchVoice(ctx context.Context, args map[string]any) (any, error) {
	f.record("tts_switch_voice", args)
	return map[string]any{"voice": args["name"], "switched": true}, nil
}

func (f *fakeOps) Warmup(ctx context.Context, args map[string]any) (any, error) {
	f.record("tts_warmup", args)
	return map[string]any{"elapsed_ms": 42}, nil
}

type decodedRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func decodeNDJSON(t *testing.T, raw []byte) []decodedRPCResponse {
	t.Helper()
	var out []decodedRPCResponse
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var r decodedRPCResponse
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("unmarshal response line %q: %v", line, err)
		}
		out = append(out, r)
	}
	return out
}

func TestServeStdioLifecycleAndPermissions(t *testing.T) {
	expectedTools := []string{
		"tts_status",
		"tts_list_voices",
		"tts_speak",
		"tts_set_params",
		"tts_set_reference",
		"tts_switch_voice",
		"tts_warmup",
	}

	// 1. allowAdmin = false: initialize, notification (no response), ping, tools/list,
	//    tools/call tts_status, and denied admin tools.
	ops := newFakeOps()
	srv := NewServer(ops)

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		``,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"tts_status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"tts_set_params","arguments":{"speed_factor":1.0}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"tts_set_reference","arguments":{"voice":"si","ref_audio_path":"a.wav","prompt_text":"hi"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"tts_switch_voice","arguments":{"name":"si"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"unknown_tool"}}`,
		`{"jsonrpc":"2.0","id":9,"method":"nonexistent/method"}`,
		`{not-valid-json`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out, false); err != nil {
		t.Fatalf("ServeStdio(allowAdmin=false) error: %v", err)
	}

	resps := decodeNDJSON(t, out.Bytes())
	// Notification produces no output, so 10 requests -> 10 responses.
	if len(resps) != 10 {
		t.Fatalf("expected 10 JSON-RPC responses, got %d: %s", len(resps), out.String())
	}

	// Response 0: initialize
	var initRes struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
		Capabilities map[string]any `json:"capabilities"`
	}
	if err := json.Unmarshal(resps[0].Result, &initRes); err != nil {
		t.Fatalf("unmarshal initialize result: %v", err)
	}
	if initRes.ProtocolVersion != ProtocolVersion || initRes.ServerInfo.Name != ServerName || initRes.ServerInfo.Version != ServerVersion {
		t.Fatalf("unexpected initialize payload: %+v", initRes)
	}

	// Response 1: ping
	if resps[1].Error != nil || string(resps[1].Result) != "{}" {
		t.Fatalf("unexpected ping response: %+v", resps[1])
	}

	// Response 2: tools/list returns all 7 canonical Siyin tools.
	var listRes struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(resps[2].Result, &listRes); err != nil {
		t.Fatalf("unmarshal tools/list result: %v", err)
	}
	if len(listRes.Tools) != 7 {
		t.Fatalf("expected 7 Siyin MCP tools, got %d", len(listRes.Tools))
	}
	gotNames := map[string]bool{}
	for _, tool := range listRes.Tools {
		gotNames[tool.Name] = true
	}
	for _, want := range expectedTools {
		if !gotNames[want] {
			t.Fatalf("missing expected MCP tool %q in tools/list", want)
		}
	}

	// Response 3: tools/call tts_status
	var statusToolRes struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(resps[3].Result, &statusToolRes); err != nil {
		t.Fatalf("unmarshal tts_status result: %v", err)
	}
	if statusToolRes.IsError || len(statusToolRes.Content) != 1 || !strings.Contains(statusToolRes.Content[0].Text, `"engine_ok":true`) {
		t.Fatalf("unexpected tts_status result: %+v", statusToolRes)
	}
	if ops.callCount("tts_status") != 1 {
		t.Fatalf("expected ops.Status called once, got %d", ops.callCount("tts_status"))
	}

	// Responses 4, 5, 6: admin tools denied when allowAdmin=false.
	for i, name := range []string{"tts_set_params", "tts_set_reference", "tts_switch_voice"} {
		resp := resps[4+i]
		if resp.Error != nil {
			t.Fatalf("expected tool-level isError for denied %s, got rpc error %+v", name, resp.Error)
		}
		var callRes struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		}
		if err := json.Unmarshal(resp.Result, &callRes); err != nil {
			t.Fatalf("unmarshal denied %s: %v", name, err)
		}
		if !callRes.IsError || len(callRes.Content) == 0 || !strings.Contains(callRes.Content[0].Text, "admin permission required") {
			t.Fatalf("expected admin permission error for %s, got %+v", name, callRes)
		}
		if ops.callCount(name) != 0 {
			t.Fatalf("admin op %s should NOT be called when allowAdmin=false", name)
		}
	}

	// Response 7: unknown tool -> -32602
	if resps[7].Error == nil || resps[7].Error.Code != -32602 {
		t.Fatalf("expected -32602 for unknown tool, got %+v", resps[7])
	}
	// Response 8: method not found -> -32601
	if resps[8].Error == nil || resps[8].Error.Code != -32601 {
		t.Fatalf("expected -32601 for unknown method, got %+v", resps[8])
	}
	// Response 9: parse error -> -32700
	if resps[9].Error == nil || resps[9].Error.Code != -32700 {
		t.Fatalf("expected -32700 for malformed json, got %+v", resps[9])
	}

	// 2. allowAdmin = true: admin tools and remaining non-admin tools succeed.
	opsAdmin := newFakeOps()
	srvAdmin := NewServer(opsAdmin)
	adminInput := strings.Join([]string{
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"tts_set_params","arguments":{"speed_factor":0.92}}}`,
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"tts_set_reference","arguments":{"voice":"si","ref_audio_path":"ref.wav","prompt_text":"测试"}}}`,
		`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"tts_switch_voice","arguments":{"name":"siq8"}}}`,
		`{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"tts_list_voices"}}`,
		`{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"tts_speak","arguments":{"text":"你好"}}}`,
		`{"jsonrpc":"2.0","id":15,"method":"tools/call","params":{"name":"tts_warmup","arguments":{"text":"暖机"}}}`,
	}, "\n") + "\n"

	var adminOut bytes.Buffer
	if err := srvAdmin.ServeStdio(context.Background(), strings.NewReader(adminInput), &adminOut, true); err != nil {
		t.Fatalf("ServeStdio(allowAdmin=true) error: %v", err)
	}
	adminResps := decodeNDJSON(t, adminOut.Bytes())
	if len(adminResps) != 6 {
		t.Fatalf("expected 6 responses for admin stdio run, got %d", len(adminResps))
	}
	for i, r := range adminResps {
		if r.Error != nil {
			t.Fatalf("response %d unexpected rpc error: %+v", i, r.Error)
		}
		var callRes struct {
			IsError bool `json:"isError"`
		}
		if err := json.Unmarshal(r.Result, &callRes); err != nil {
			t.Fatalf("unmarshal response %d: %v", i, err)
		}
		if callRes.IsError {
			t.Fatalf("response %d unexpected isError=true: %s", i, string(r.Result))
		}
	}
	for _, opName := range []string{"tts_set_params", "tts_set_reference", "tts_switch_voice", "tts_list_voices", "tts_speak", "tts_warmup"} {
		if opsAdmin.callCount(opName) != 1 {
			t.Fatalf("expected %s called once with allowAdmin=true, got %d", opName, opsAdmin.callCount(opName))
		}
	}
}

func TestServeHTTP(t *testing.T) {
	ops := newFakeOps()
	srv := NewServer(ops)

	// 1. Non-POST rejected with 405 and Allow: POST.
	getReq := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	getRec := httptest.NewRecorder()
	srv.ServeHTTP(getRec, getReq, false)
	if getRec.Code != http.StatusMethodNotAllowed || getRec.Header().Get("Allow") != "POST" {
		t.Fatalf("expected 405 with Allow: POST, got %d Allow=%q", getRec.Code, getRec.Header().Get("Allow"))
	}

	// 2. Notification returns 202 Accepted with empty body.
	notifReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	notifRec := httptest.NewRecorder()
	srv.ServeHTTP(notifRec, notifReq, false)
	if notifRec.Code != http.StatusAccepted || notifRec.Body.Len() != 0 {
		t.Fatalf("expected 202 empty body for notification, got %d body=%q", notifRec.Code, notifRec.Body.String())
	}

	// 3. POST tools/list returns 200 JSON with no-store header and all 7 tools.
	listReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":"req-1","method":"tools/list"}`))
	listRec := httptest.NewRecorder()
	srv.ServeHTTP(listRec, listReq, false)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for tools/list, got %d %s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Header().Get("Content-Type"), "application/json") || listRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected headers: ct=%q cc=%q", listRec.Header().Get("Content-Type"), listRec.Header().Get("Cache-Control"))
	}
	if !strings.Contains(listRec.Body.String(), "tts_status") || !strings.Contains(listRec.Body.String(), "tts_warmup") {
		t.Fatalf("unexpected tools/list body: %s", listRec.Body.String())
	}

	// 4. POST admin tool denied when allowAdmin=false, allowed when allowAdmin=true.
	adminPayload := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"tts_set_params","arguments":{"sample_steps":6}}}`

	denyReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(adminPayload))
	denyRec := httptest.NewRecorder()
	srv.ServeHTTP(denyRec, denyReq, false)
	if denyRec.Code != http.StatusOK || !strings.Contains(denyRec.Body.String(), `"isError":true`) {
		t.Fatalf("expected denied admin tool over HTTP with allowAdmin=false: %d %s", denyRec.Code, denyRec.Body.String())
	}
	if ops.callCount("tts_set_params") != 0 {
		t.Fatalf("ops.SetParams should not be called when allowAdmin=false")
	}

	allowReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(adminPayload))
	allowRec := httptest.NewRecorder()
	srv.ServeHTTP(allowRec, allowReq, true)
	if allowRec.Code != http.StatusOK || strings.Contains(allowRec.Body.String(), `"isError":true`) {
		t.Fatalf("expected allowed admin tool over HTTP with allowAdmin=true: %d %s", allowRec.Code, allowRec.Body.String())
	}
	if ops.callCount("tts_set_params") != 1 {
		t.Fatalf("expected ops.SetParams called once when allowAdmin=true")
	}

	// 5. Underlying op error returns tool-level isError=true JSON payload.
	ops.statusErr = errors.New("engine offline")
	errReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"tts_status"}}`))
	errRec := httptest.NewRecorder()
	srv.ServeHTTP(errRec, errReq, false)
	if errRec.Code != http.StatusOK || !strings.Contains(errRec.Body.String(), `"isError":true`) || !strings.Contains(errRec.Body.String(), "engine offline") {
		t.Fatalf("expected tool error payload, got %d %s", errRec.Code, errRec.Body.String())
	}
}

func TestRichResultEmitsMCPAudioBlock(t *testing.T) {
	payload := textContent(RichResult{
		Text:          map[string]any{"ok": true, "audio_url": "/api/v1/mcp/audio/abc"},
		AudioBase64:   "UklGRg==",
		AudioMimeType: "audio/mpeg",
	}, false)
	content, ok := payload["content"].([]map[string]any)
	if !ok || len(content) != 2 {
		t.Fatalf("expected 2 MCP content blocks (text + audio), got %#v", payload)
	}
	if content[0]["type"] != "text" || !strings.Contains(content[0]["text"].(string), "/api/v1/mcp/audio/abc") {
		t.Fatalf("unexpected text block: %#v", content[0])
	}
	if content[1]["type"] != "audio" || content[1]["mimeType"] != "audio/mpeg" || content[1]["data"] != "UklGRg==" {
		t.Fatalf("unexpected audio block: %#v", content[1])
	}
}
