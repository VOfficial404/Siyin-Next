package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

const (
	ProtocolVersion = "2024-11-05"
	ServerName      = "gsv-tts"
	ServerVersion   = "2.0.0"
)

// Operations defines the 7 Siyin MCP tool handlers.
// Implementations can call the local synthesizer directly (in-process HTTP MCP)
// or talk to a Siyin server over HTTP (stdio `siyin mcp`).
type Operations interface {
	Status(ctx context.Context) (any, error)
	ListVoices(ctx context.Context) (any, error)
	Speak(ctx context.Context, args map[string]any) (any, error)
	SetParams(ctx context.Context, args map[string]any) (any, error)
	SetReference(ctx context.Context, args map[string]any) (any, error)
	SwitchVoice(ctx context.Context, args map[string]any) (any, error)
	Warmup(ctx context.Context, args map[string]any) (any, error)
}

// RichResult lets a tool return structured text metadata alongside an optional
// standard MCP audio content block (for cloud agents like Grok Bot / Meta Muse).
type RichResult struct {
	Text          any
	AudioBase64   string
	AudioMimeType string
}

// Server serves JSON-RPC 2.0 MCP over stdio and Streamable HTTP.
type Server struct {
	ops Operations
}

// NewServer constructs an MCP server wired to ops.
func NewServer(ops Operations) *Server {
	return &Server{ops: ops}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// MutatingTools require admin privileges when invoked over remote HTTP MCP.
func IsAdminTool(name string) bool {
	switch name {
	case "tts_set_params", "tts_set_reference", "tts_switch_voice":
		return true
	default:
		return false
	}
}

// ToolSchemas returns the 7 canonical Siyin MCP tool definitions.
func ToolSchemas() []map[string]any {
	langEnum := []string{"zh", "en", "auto", "auto_yue", "ja", "ko", "yue", "all_zh", "all_ja", "all_ko", "all_yue"}
	return []map[string]any{
		{
			"name":        "tts_status",
			"description": "Report engine + gateway health, GPU VRAM/temp, queue depth and the currently loaded voice.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		},
		{
			"name":        "tts_list_voices",
			"description": "List configured voices with their per-voice parameters (lang, speed_factor, sample_steps, reference audio).",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		},
		{
			"name":        "tts_speak",
			"description": "Synthesize text into audio via the gateway; returns local path, authenticated download audio_url, duration, and optionally an MCP audio content block (when return_audio=true).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text":         map[string]any{"type": "string", "description": "Text to synthesize (<=2000 chars)."},
					"voice":        map[string]any{"type": "string", "description": "Voice name; defaults to default_voice (si)."},
					"speed_factor": map[string]any{"type": "number", "description": "Speech speed; defaults to the voice's speed_factor (0.88)."},
					"out_path":     map[string]any{"type": "string", "description": "Optional output file path; defaults to out/mcp_<ts>_<id>.<format>."},
					"format":       map[string]any{"type": "string", "enum": []string{"wav", "mp3", "opus", "ogg", "flac", "m4a"}, "description": "Output audio format; defaults to wav (mp3/ogg recommended for voice memos)."},
					"text_lang":    map[string]any{"type": "string", "enum": langEnum, "description": "Text language; English uses en, mixed uses auto."},
					"postprocess":  map[string]any{"type": "boolean", "description": "Offline breath suppression and EQ; default true."},
					"return_audio": map[string]any{"type": "boolean", "description": "Include base64 MCP audio content block in response for cloud Agents (Grok Bot / Meta Muse); default false."},
				},
				"required":             []string{"text"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "tts_set_params",
			"description": "Update synthesis defaults in config (atomic write). Admin privilege required.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"speed_factor":     map[string]any{"type": "number", "description": "0.1..4.0"},
					"sample_steps":     map[string]any{"type": "integer", "description": "1..48 (default 4)"},
					"default_voice":    map[string]any{"type": "string"},
					"segment_pause_ms": map[string]any{"type": "integer", "description": "0..5000"},
				},
				"additionalProperties": false,
			},
		},
		{
			"name":        "tts_set_reference",
			"description": "Set the reference audio path and prompt text for a voice. Admin privilege required.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"voice":          map[string]any{"type": "string"},
					"ref_audio_path": map[string]any{"type": "string"},
					"prompt_text":    map[string]any{"type": "string"},
				},
				"required":             []string{"voice", "ref_audio_path", "prompt_text"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "tts_switch_voice",
			"description": "Switch the engine's loaded GPT weights via /set_gpt_weights. Admin privilege required.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string", "description": "Voice/weights name, e.g. si."},
				},
				"required":             []string{"name"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "tts_warmup",
			"description": "Send one tiny synthesis to warm the reference cache; returns elapsed time.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "Optional warmup phrase."},
				},
				"additionalProperties": false,
			},
		},
	}
}

func textContent(payload any, isErr bool) map[string]any {
	var audioB64, audioMime string
	if rich, ok := payload.(RichResult); ok {
		payload = rich.Text
		audioB64 = rich.AudioBase64
		audioMime = rich.AudioMimeType
	} else if richPtr, ok := payload.(*RichResult); ok && richPtr != nil {
		payload = richPtr.Text
		audioB64 = richPtr.AudioBase64
		audioMime = richPtr.AudioMimeType
	}

	var text string
	if s, ok := payload.(string); ok {
		text = s
	} else {
		b, _ := json.Marshal(payload)
		text = string(b)
	}
	content := []map[string]any{{"type": "text", "text": text}}
	if audioB64 != "" {
		if audioMime == "" {
			audioMime = "audio/wav"
		}
		content = append(content, map[string]any{
			"type":     "audio",
			"data":     audioB64,
			"mimeType": audioMime,
		})
	}
	res := map[string]any{
		"content": content,
	}
	if isErr {
		res["isError"] = true
	}
	return res
}

// HandleMessage processes a single JSON-RPC 2.0 request.
// allowAdmin controls whether mutating admin tools may be called.
func (s *Server) HandleMessage(ctx context.Context, raw []byte, allowAdmin bool) (*rpcResponse, error) {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
		}, nil
	}
	// JSON-RPC notifications have no id and expect no reply.
	if req.ID == nil && len(req.Method) >= 14 && req.Method[:14] == "notifications/" {
		return nil, nil
	}

	ok := func(result any) *rpcResponse {
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}
	}
	errResp := func(code int, msg string) *rpcResponse {
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: code, Message: msg}}
	}

	switch req.Method {
	case "initialize":
		return ok(map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": ServerName, "version": ServerVersion},
		}), nil
	case "ping":
		return ok(map[string]any{}), nil
	case "tools/list":
		return ok(map[string]any{"tools": ToolSchemas()}), nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return errResp(-32602, "invalid params: "+err.Error()), nil
		}
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
		if IsAdminTool(p.Name) && !allowAdmin {
			return ok(textContent(map[string]any{"error": "admin permission required for " + p.Name}, true)), nil
		}
		var res any
		var err error
		switch p.Name {
		case "tts_status":
			res, err = s.ops.Status(ctx)
		case "tts_list_voices":
			res, err = s.ops.ListVoices(ctx)
		case "tts_speak":
			res, err = s.ops.Speak(ctx, p.Arguments)
		case "tts_set_params":
			res, err = s.ops.SetParams(ctx, p.Arguments)
		case "tts_set_reference":
			res, err = s.ops.SetReference(ctx, p.Arguments)
		case "tts_switch_voice":
			res, err = s.ops.SwitchVoice(ctx, p.Arguments)
		case "tts_warmup":
			res, err = s.ops.Warmup(ctx, p.Arguments)
		default:
			return errResp(-32602, "unknown tool: "+p.Name), nil
		}
		if err != nil {
			return ok(textContent(map[string]any{"error": err.Error()}, true)), nil
		}
		return ok(textContent(res, false)), nil
	default:
		if req.ID == nil {
			return nil, nil
		}
		return errResp(-32601, "method not found: "+req.Method), nil
	}
}

// ServeStdio runs newline-delimited JSON-RPC 2.0 over stdin/stdout (UTF-8 binary safe on Windows).
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer, allowAdmin bool) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		resp, err := s.HandleMessage(ctx, line, allowAdmin)
		if err != nil {
			return err
		}
		if resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// ServeHTTP handles Streamable HTTP MCP requests (POST JSON-RPC 2.0).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request, allowAdmin bool) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, `{"error":"use POST for Streamable HTTP MCP"}`, http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
	if err != nil {
		http.Error(w, `{"error":"read body failed"}`, http.StatusBadRequest)
		return
	}
	resp, err := s.HandleMessage(r.Context(), raw, allowAdmin)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
		return
	}
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(resp)
}
