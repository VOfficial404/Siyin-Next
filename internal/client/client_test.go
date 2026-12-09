package client

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/api"
)

func TestConnectCodeRoundTripAndInvalidInputs(t *testing.T) {
	code := EncodeConnectCode("书房主机", "http://192.168.1.42:9881/", "  siyin_tok_abc123+xyz  ")
	if !strings.HasPrefix(code, "siyin://connect?") {
		t.Fatalf("unexpected connect code prefix: %q", code)
	}

	prof, err := DecodeConnectCode("  " + code + "\n")
	if err != nil {
		t.Fatalf("DecodeConnectCode failed: %v", err)
	}
	if prof.Name != "书房主机" {
		t.Fatalf("name mismatch: got %q", prof.Name)
	}
	if prof.BaseURL != "http://192.168.1.42:9881" {
		t.Fatalf("baseURL mismatch (trailing slash should be stripped): got %q", prof.BaseURL)
	}
	if prof.Token != "siyin_tok_abc123+xyz" {
		t.Fatalf("token mismatch: got %q", prof.Token)
	}
	if prof.Voice != "si" {
		t.Fatalf("expected default voice 'si', got %q", prof.Voice)
	}

	// Empty name defaults to "remote".
	unnamed := EncodeConnectCode("", "https://tts.example.com:8443", "")
	prof2, err := DecodeConnectCode(unnamed)
	if err != nil {
		t.Fatalf("DecodeConnectCode unnamed failed: %v", err)
	}
	if prof2.Name != "remote" || prof2.BaseURL != "https://tts.example.com:8443" || prof2.Token != "" {
		t.Fatalf("unexpected unnamed profile: %+v", prof2)
	}

	// Invalid connect codes.
	invalidCases := []struct {
		name string
		code string
	}{
		{"empty", ""},
		{"wrong scheme", "http://127.0.0.1:9881?url=http://127.0.0.1:9881"},
		{"missing url param", "siyin://connect?name=studio&token=abc"},
		{"blank url param", "siyin://connect?url=%20%20"},
		{"malformed url", "://broken"},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DecodeConnectCode(tc.code); err == nil {
				t.Fatalf("expected error for invalid connect code %q", tc.code)
			}
		})
	}
}

func encodeS16LE(samples []int16) []byte {
	b := make([]byte, len(samples)*2)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(b[i*2:i*2+2], uint16(s))
	}
	return b
}

func TestLivePCMDecoderStreaming(t *testing.T) {
	// Default sample rate fallback when <= 0.
	def := NewLivePCMDecoder(0)
	if def.SampleRate() != 24000 || def.Channels() != 1 {
		t.Fatalf("unexpected defaults: rate=%d ch=%d", def.SampleRate(), def.Channels())
	}
	if def.Len() != -1 {
		t.Fatalf("expected Len()=-1 before Finish, got %d", def.Len())
	}

	dec := NewLivePCMDecoder(48000)
	if dec.SampleRate() != 48000 || dec.Channels() != 1 {
		t.Fatalf("unexpected decoder params: rate=%d ch=%d", dec.SampleRate(), dec.Channels())
	}

	// Producer pushes two chunks asynchronously, then calls Finish.
	chunk1 := []int16{0, 16384, -16384, -32768}
	chunk2 := []int16{8192, -8192}
	expected := []float32{0.0, 0.5, -0.5, -1.0, 0.25, -0.25}

	readDone := make(chan struct{})
	var collected []float32
	var gotEOF bool

	go func() {
		defer close(readDone)
		buf := make([]float32, 3)
		for {
			n, err := dec.Read(buf)
			if n > 0 {
				collected = append(collected, buf[:n]...)
			}
			if errors.Is(err, io.EOF) {
				gotEOF = true
				return
			}
			if err != nil {
				t.Errorf("unexpected Read error: %v", err)
				return
			}
		}
	}()

	// Give reader a moment to block on cond.Wait().
	time.Sleep(20 * time.Millisecond)

	// Push chunk1 plus an extra trailing odd byte (should be ignored cleanly since len/2 is used).
	raw1 := append(encodeS16LE(chunk1), 0xAB)
	dec.PushPCM(raw1)
	time.Sleep(20 * time.Millisecond)

	dec.PushPCM(encodeS16LE(chunk2))
	dec.Finish()

	select {
	case <-readDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for streaming LivePCMDecoder reader to finish")
	}

	if !gotEOF {
		t.Fatal("expected io.EOF after Finish")
	}
	if dec.Len() != int64(len(expected)) {
		t.Fatalf("expected Len()=%d after Finish, got %d", len(expected), dec.Len())
	}
	if len(collected) != len(expected) {
		t.Fatalf("sample count mismatch: got %d, want %d", len(collected), len(expected))
	}
	for i := range expected {
		if math.Abs(float64(collected[i]-expected[i])) > 1e-6 {
			t.Fatalf("sample[%d]=%f want %f", i, collected[i], expected[i])
		}
	}

	// Subsequent Read at EOF returns 0, io.EOF immediately.
	buf := make([]float32, 4)
	if n, err := dec.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("expected (0, io.EOF) after completion, got (%d, %v)", n, err)
	}

	// SetPosition allows seeking/replaying and clamps bounds.
	_ = dec.SetPosition(-5)
	n, err := dec.Read(buf[:2])
	if err != nil || n != 2 || buf[1] != 0.5 {
		t.Fatalf("seek to 0 failed: n=%d err=%v buf=%v", n, err, buf[:2])
	}
	_ = dec.SetPosition(9999)
	if n, err := dec.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after seeking past end, got (%d, %v)", n, err)
	}
}

func TestLivePCMDecoderCloseUnblocksReader(t *testing.T) {
	dec := NewLivePCMDecoder(24000)
	done := make(chan error, 1)
	go func() {
		buf := make([]float32, 16)
		_, err := dec.Read(buf)
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)

	if err := dec.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	// Pushing after Close is ignored.
	dec.PushPCM(encodeS16LE([]int16{1000, 2000}))

	select {
	case err := <-done:
		if !errors.Is(err, io.EOF) {
			t.Fatalf("expected io.EOF on Close, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not unblock waiting Read")
	}
}

func TestTestBotConnection(t *testing.T) {
	const validToken = "bot-secret-token"
	var engineReady atomic.Bool
	engineReady.Store(true)
	var healthStatus atomic.Int32
	healthStatus.Store(http.StatusOK)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+validToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"id": "tts-1"}}})
		case "/v1/health":
			st := int(healthStatus.Load())
			w.WriteHeader(st)
			if st == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": engineReady.Load()})
			} else {
				_, _ = w.Write([]byte(`{"error":"internal error"}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	// 1. Valid token + engine ready.
	ok, msg := TestBotConnection(context.Background(), ts.URL, validToken)
	if !ok || !strings.Contains(msg, "连接完全正常") {
		t.Fatalf("expected full success, got ok=%v msg=%q", ok, msg)
	}

	// 2. Valid token + gateway reachable but engine not started (health ok=false).
	engineReady.Store(false)
	ok, msg = TestBotConnection(context.Background(), ts.URL, validToken)
	if !ok || !strings.Contains(msg, "推理引擎尚未启动") {
		t.Fatalf("expected warning-success when engine stopped, got ok=%v msg=%q", ok, msg)
	}

	// 3. Invalid token -> /v1/models returns 401 -> failure.
	ok, msg = TestBotConnection(context.Background(), ts.URL, "wrong-token")
	if ok || !strings.Contains(msg, "401") {
		t.Fatalf("expected 401 failure for wrong token, got ok=%v msg=%q", ok, msg)
	}

	// 4. Health endpoint HTTP 500 -> failure.
	healthStatus.Store(http.StatusInternalServerError)
	ok, msg = TestBotConnection(context.Background(), ts.URL, validToken)
	if ok || !strings.Contains(msg, "健康检查失败") {
		t.Fatalf("expected health check failure, got ok=%v msg=%q", ok, msg)
	}

	// 5. Closed/unreachable server -> failure.
	ts.Close()
	ok, msg = TestBotConnection(context.Background(), ts.URL, validToken)
	if ok || msg == "" {
		t.Fatalf("expected failure for closed server, got ok=%v msg=%q", ok, msg)
	}
}

func TestClientUpdateMethods(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer adm" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/update":
			_ = json.NewEncoder(w).Encode(api.AppUpdateStatus{
				CurrentVersion: "v0.1.0",
				LatestVersion:  "v0.2.0",
				HasUpdate:      true,
				Repo:           "VOfficial404/Siyin-Next",
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/update/check":
			_ = json.NewEncoder(w).Encode(api.AppUpdateStatus{
				CurrentVersion: "v0.1.0",
				LatestVersion:  "v0.3.0",
				HasUpdate:      true,
				Repo:           "VOfficial404/Siyin-Next",
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/update/config":
			var req api.UpdateConfigRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			ign := ""
			if req.IgnoredVersion != nil {
				ign = *req.IgnoredVersion
			}
			_ = json.NewEncoder(w).Encode(api.AppUpdateStatus{
				CurrentVersion: "v0.1.0",
				LatestVersion:  "v0.3.0",
				HasUpdate:      true,
				Ignored:        ign == "v0.3.0",
				IgnoredVersion: ign,
				Repo:           "VOfficial404/Siyin-Next",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	c := New(ts.URL, "adm")
	st, err := c.GetAppUpdate(context.Background())
	if err != nil || !st.HasUpdate || st.LatestVersion != "v0.2.0" {
		t.Fatalf("GetAppUpdate failed: %+v err=%v", st, err)
	}
	st2, err := c.CheckAppUpdate(context.Background())
	if err != nil || st2.LatestVersion != "v0.3.0" {
		t.Fatalf("CheckAppUpdate failed: %+v err=%v", st2, err)
	}
	ign := "v0.3.0"
	st3, err := c.SetUpdateConfig(context.Background(), api.UpdateConfigRequest{IgnoredVersion: &ign})
	if err != nil || !st3.Ignored || st3.IgnoredVersion != "v0.3.0" {
		t.Fatalf("SetUpdateConfig failed: %+v err=%v", st3, err)
	}
}
