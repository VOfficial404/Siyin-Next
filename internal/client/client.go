package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/api"
	"github.com/VOfficial404/Siyin-Next/internal/config"
)

// Client is a strongly-typed HTTP + streaming client shared by the CLI (`cmd/siyin`)
// and the cross-platform MyGo Native UI application (`cmd/siyin-app`).
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// New constructs a Client for baseURL and bearer token.
func New(baseURL, token string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Token:   strings.TrimSpace(token),
		HTTP:    &http.Client{Timeout: 5 * time.Minute},
	}
}

// WorkbenchStatus mirrors GET /api/v1/status.
type WorkbenchStatus struct {
	EngineOK     bool                `json:"engine_ok"`
	Starting     bool                `json:"starting"`
	RuntimeReady bool                `json:"runtime_ready"`
	Install      api.InstallProgress `json:"install"`
	Voice        string              `json:"voice"`
	Speed        float64             `json:"speed"`
	SampleRate   int                 `json:"sample_rate"`
	Paused       bool                `json:"paused"`
	Hot          bool                `json:"hot"`
	Current      string              `json:"current"`
	GPU          *api.GPUInfo        `json:"gpu"`
	History      []api.LoadPoint     `json:"history"`
	Formats      []string            `json:"formats"`
	CanAdmin     bool                `json:"can_admin"`
	LANEnabled   bool                `json:"lan_enabled"`
	LANPort      int                 `json:"lan_port"`
	LANIPs       []api.LocalIPInfo   `json:"lan_ips"`
	AppVersion   string              `json:"app_version"`
	AppUpdate    api.AppUpdateStatus `json:"app_update"`
}

// TokenSummary mirrors masked token rows from GET /api/v1/admin/tokens.
type TokenSummary struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Role      config.Role `json:"role"`
	Preview   string      `json:"preview"`
	Revoked   bool        `json:"revoked"`
	CreatedAt int64       `json:"created_at"`
}

// NetworkStatus mirrors GET /api/v1/admin/network.
type NetworkStatus struct {
	Enabled        bool               `json:"enabled"`
	Port           int                `json:"port"`
	Listening      bool               `json:"listening"`
	Error          string             `json:"error"`
	TrustedProxies []string           `json:"trusted_proxies"`
	TLSEnabled     bool               `json:"tls_enabled"`
	Firewall       api.FirewallStatus `json:"firewall"`
}

func (c *Client) doJSON(ctx context.Context, method, path string, in any, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var er struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &er) == nil && er.Error != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, er.Error)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func (c *Client) Health(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	return out, c.doJSON(ctx, http.MethodGet, "/v1/health", nil, &out)
}

func (c *Client) Voices(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	return out, c.doJSON(ctx, http.MethodGet, "/v1/voices", nil, &out)
}

func (c *Client) Status(ctx context.Context) (WorkbenchStatus, error) {
	var out WorkbenchStatus
	return out, c.doJSON(ctx, http.MethodGet, "/api/v1/status", nil, &out)
}

func (c *Client) ListTasks(ctx context.Context, limit int) ([]api.TaskSummary, error) {
	var wrap struct {
		Tasks []api.TaskSummary `json:"tasks"`
	}
	q := ""
	if limit > 0 {
		q = fmt.Sprintf("?limit=%d", limit)
	}
	return wrap.Tasks, c.doJSON(ctx, http.MethodGet, "/api/v1/tasks"+q, nil, &wrap)
}

func (c *Client) GetTask(ctx context.Context, id string) (api.TaskDetail, error) {
	var out api.TaskDetail
	return out, c.doJSON(ctx, http.MethodGet, "/api/v1/tasks/"+url.PathEscape(id), nil, &out)
}

func (c *Client) SubmitTask(ctx context.Context, req api.SubmitRequest) (api.TaskSummary, error) {
	var out api.TaskSummary
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/tasks", req, &out)
}

func (c *Client) CancelTask(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(id)+"/cancel", map[string]any{}, nil)
}

func (c *Client) RetryTask(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(id)+"/retry", map[string]any{}, nil)
}

func (c *Client) DeleteTask(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/tasks/"+url.PathEscape(id), nil, nil)
}

func (c *Client) TogglePause(ctx context.Context) (bool, error) {
	var out struct {
		Paused bool `json:"paused"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/queue/pause", map[string]any{}, &out)
	return out.Paused, err
}

func (c *Client) ExportTask(ctx context.Context, id, format string) (string, error) {
	var out struct {
		URL  string `json:"url"`
		File string `json:"file"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(id)+"/export", map[string]any{"format": format}, &out)
	return out.File, err
}

func (c *Client) DownloadTaskAudio(ctx context.Context, id, filename string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.BaseURL+"/api/v1/tasks/"+url.PathEscape(id)+"/audio/"+url.PathEscape(filename), nil)
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	return io.ReadAll(resp.Body)
}

func (c *Client) Waveform(ctx context.Context, id string) ([]float64, error) {
	var out struct {
		Peaks []float64 `json:"peaks"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/tasks/"+url.PathEscape(id)+"/waveform", nil, &out)
	return out.Peaks, err
}

// Synthesize calls POST /v1/audio/speech (OpenAI compatible) and returns encoded audio bytes.
func (c *Client) Synthesize(ctx context.Context, text, voice, format, lang string, speed float64, sampleRate int, postprocess *bool) ([]byte, string, error) {
	payload := map[string]any{
		"model":           "siyin-v5turbo",
		"input":           text,
		"voice":           voice,
		"response_format": format,
	}
	if speed > 0 {
		payload["speed"] = speed
	}
	if sampleRate > 0 {
		payload["sample_rate"] = sampleRate
	}
	if lang != "" {
		payload["text_lang"] = lang
	}
	if postprocess != nil {
		payload["postprocess"] = *postprocess
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/audio/speech", bytes.NewReader(b))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, resp.Header.Get("Content-Type"), nil
}

// StreamPCM streams raw s16le mono PCM chunks from POST /v1/text-to-speech/{voice}/stream.
func (c *Client) StreamPCM(ctx context.Context, text, voice, lang string, speed float64, sampleRate int, onChunk func([]byte) error) error {
	if voice == "" {
		voice = "si"
	}
	if sampleRate == 0 {
		sampleRate = 24000
	}
	payload := map[string]any{"text": text}
	if speed > 0 {
		payload["speed"] = speed
	}
	if lang != "" {
		payload["text_lang"] = lang
	}
	b, _ := json.Marshal(payload)
	u := fmt.Sprintf("%s/v1/text-to-speech/%s/stream?output_format=pcm&sample_rate=%d",
		c.BaseURL, url.PathEscape(voice), sampleRate)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	buf := make([]byte, 8192)
	var carry []byte
	total := 0
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if len(carry) > 0 {
				chunk = append(carry, chunk...)
				carry = nil
			}
			even := len(chunk) &^ 1
			if even < len(chunk) {
				carry = append([]byte(nil), chunk[even:]...)
			}
			if even > 0 {
				total += even
				if err := onChunk(chunk[:even]); err != nil {
					return err
				}
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return rerr
		}
	}
	if total == 0 || len(carry) > 0 {
		return errors.New("incomplete or empty PCM stream")
	}
	return nil
}

// ---- Admin APIs ----

func (c *Client) ListTokens(ctx context.Context) ([]TokenSummary, error) {
	var wrap struct {
		Tokens []TokenSummary `json:"tokens"`
	}
	return wrap.Tokens, c.doJSON(ctx, http.MethodGet, "/api/v1/admin/tokens", nil, &wrap)
}

func (c *Client) CreateToken(ctx context.Context, name string, role config.Role) (config.TokenRecord, error) {
	var out config.TokenRecord
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/admin/tokens", map[string]any{"name": name, "role": role}, &out)
}

func (c *Client) RevokeToken(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/admin/tokens/revoke", map[string]any{"id": id}, nil)
}

func (c *Client) GetNetwork(ctx context.Context) (NetworkStatus, error) {
	var out NetworkStatus
	return out, c.doJSON(ctx, http.MethodGet, "/api/v1/admin/network", nil, &out)
}

func (c *Client) SetNetwork(ctx context.Context, enabled bool, port int, trustedProxies []string) error {
	body := map[string]any{"enabled": enabled, "port": port}
	if trustedProxies != nil {
		body["trusted_proxies"] = trustedProxies
	}
	return c.doJSON(ctx, http.MethodPost, "/api/v1/admin/network", body, nil)
}

func (c *Client) GetFirewall(ctx context.Context) (api.FirewallStatus, error) {
	var out api.FirewallStatus
	return out, c.doJSON(ctx, http.MethodGet, "/api/v1/admin/network/firewall", nil, &out)
}

func (c *Client) ApplyFirewall(ctx context.Context, enabled bool) (api.FirewallStatus, error) {
	var out api.FirewallStatus
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/admin/network/firewall", map[string]any{"enabled": enabled}, &out)
}

func (c *Client) StartService(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/admin/service/start", map[string]any{}, nil)
}

func (c *Client) StopService(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/admin/service/stop", map[string]any{}, nil)
}

func (c *Client) SetParams(ctx context.Context, args map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/admin/params", args, &out)
}

func (c *Client) SetReference(ctx context.Context, args map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/admin/reference", args, &out)
}

func (c *Client) ImportAudio(ctx context.Context, filename string, data []byte) (api.TaskSummary, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.BaseURL+"/api/v1/tasks/import?filename="+url.QueryEscape(filename), bytes.NewReader(data))
	if err != nil {
		return api.TaskSummary{}, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Filename", filename)
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return api.TaskSummary{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return api.TaskSummary{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return api.TaskSummary{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out api.TaskSummary
	return out, json.Unmarshal(raw, &out)
}

func (c *Client) CheckUpstream(ctx context.Context) (api.UpstreamStatus, error) {
	var out api.UpstreamStatus
	return out, c.doJSON(ctx, http.MethodGet, "/api/v1/admin/upstream", nil, &out)
}

func (c *Client) SyncUpstream(ctx context.Context) (api.UpstreamSyncResult, error) {
	var out api.UpstreamSyncResult
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/admin/upstream/sync", map[string]any{}, &out)
}

func (c *Client) RescanVoices(ctx context.Context) (int, []string, error) {
	var out struct {
		Added  int      `json:"added"`
		Voices []string `json:"voices"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/admin/voices/rescan", map[string]any{}, &out)
	return out.Added, out.Voices, err
}

func (c *Client) StartRuntimeInstall(ctx context.Context) (api.InstallProgress, error) {
	return c.StartRuntimeInstallWithOptions(ctx, api.InstallOptions{})
}

func (c *Client) StartRuntimeInstallWithOptions(ctx context.Context, opts api.InstallOptions) (api.InstallProgress, error) {
	var out api.InstallProgress
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/admin/runtime/install", opts, &out)
}

func (c *Client) CancelRuntimeInstall(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/admin/runtime/install/cancel", map[string]any{}, nil)
}

func (c *Client) AttachRuntimeDir(ctx context.Context, path string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/admin/runtime/attach", map[string]any{"path": path}, nil)
}

func (c *Client) GetAppUpdate(ctx context.Context) (api.AppUpdateStatus, error) {
	var out api.AppUpdateStatus
	return out, c.doJSON(ctx, http.MethodGet, "/api/v1/update", nil, &out)
}

func (c *Client) CheckAppUpdate(ctx context.Context) (api.AppUpdateStatus, error) {
	var out api.AppUpdateStatus
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/admin/update/check", map[string]any{}, &out)
}

func (c *Client) SetUpdateConfig(ctx context.Context, req api.UpdateConfigRequest) (api.AppUpdateStatus, error) {
	var out api.AppUpdateStatus
	return out, c.doJSON(ctx, http.MethodPost, "/api/v1/admin/update/config", req, &out)
}

// TestBotConnection verifies that a given baseURL + token can reach OpenAI /v1/models and /v1/health.
func TestBotConnection(ctx context.Context, baseURL, token string) (bool, string) {
	testCli := New(baseURL, token)
	var models map[string]any
	if err := testCli.doJSON(ctx, http.MethodGet, "/v1/models", nil, &models); err != nil {
		return false, "无法连接 OpenAI TTS 接口 (/v1/models): " + err.Error()
	}
	h, err := testCli.Health(ctx)
	if err != nil {
		return false, "已连通网关，但健康检查失败: " + err.Error()
	}
	if ok, _ := h["ok"].(bool); !ok {
		return true, "网关鉴权与 OpenAI 接口连通正常！提醒：本地推理引擎尚未启动，请先在顶部或「性能监控」点击启动引擎。"
	}
	return true, "连接完全正常！鉴权通过，OpenAI / GPT-SoVITS / MCP 接口与「祀」推理引擎均已就绪。"
}

// EncodeConnectCode generates a compact one-line pairing URI (`siyin://connect?...`)
// that mobile/remote clients can paste in one click.
func EncodeConnectCode(name, baseURL, token string) string {
	q := url.Values{}
	if name != "" {
		q.Set("name", name)
	}
	q.Set("url", strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if token != "" {
		q.Set("token", strings.TrimSpace(token))
	}
	return "siyin://connect?" + q.Encode()
}

// DecodeConnectCode parses a `siyin://connect?...` pairing URI into a ClientProfile.
func DecodeConnectCode(code string) (config.ClientProfile, error) {
	code = strings.TrimSpace(code)
	u, err := url.Parse(code)
	if err != nil || !strings.EqualFold(u.Scheme, "siyin") {
		return config.ClientProfile{}, errors.New("无效连接码，应以 siyin://connect? 开头")
	}
	q := u.Query()
	base := strings.TrimRight(strings.TrimSpace(q.Get("url")), "/")
	if base == "" {
		return config.ClientProfile{}, errors.New("连接码缺少 url 参数")
	}
	name := strings.TrimSpace(q.Get("name"))
	if name == "" {
		name = "remote"
	}
	return config.ClientProfile{
		Name:    name,
		BaseURL: base,
		Token:   strings.TrimSpace(q.Get("token")),
		Voice:   "si",
	}, nil
}

// CallMCP forwards one JSON-RPC request to the server's /mcp endpoint (used by `siyin mcp`).
func (c *Client) CallMCP(ctx context.Context, payload []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/mcp", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusAccepted {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}
