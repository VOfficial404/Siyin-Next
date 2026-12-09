package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/audio"
	"github.com/VOfficial404/Siyin-Next/internal/config"
)

// EngineHealth models the upstream gsv.cpp /health response.
type EngineHealth struct {
	OK        bool   `json:"ok"`
	Voice     string `json:"voice,omitempty"`
	Sidecar   any    `json:"sidecar,omitempty"`
	Queue     int    `json:"queue,omitempty"`
	Reloading bool   `json:"reloading,omitempty"`
	Error     string `json:"error,omitempty"`
}

// EngineClient talks to the upstream gsv.cpp HTTP server (default 127.0.0.1:9880).
type EngineClient struct {
	cfg        *config.Config
	httpClient *http.Client
}

// MinEngineTimeout ensures slow CPU-only cloud hosts (e.g. 2-4 vCPU) never hit
// premature HTTP client timeouts during 30-60s+ voice synthesis.
const MinEngineTimeout = 10 * time.Minute

// NewEngineClient builds a client for the configured gsv.cpp engine.
func NewEngineClient(cfg *config.Config) *EngineClient {
	timeout := time.Duration(cfg.Engine.TimeoutSec) * time.Second
	if timeout < MinEngineTimeout {
		timeout = MinEngineTimeout
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 16
	transport.MaxIdleConnsPerHost = 16
	transport.IdleConnTimeout = 90 * time.Second
	transport.DisableCompression = true
	return &EngineClient{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
	}
}

func (e *EngineClient) baseURL() string {
	return fmt.Sprintf("http://%s:%d", e.cfg.Engine.Host, e.cfg.Engine.Port)
}

// VoiceParams resolves and validates voice metadata against config.
func (e *EngineClient) VoiceParams(voice string) (string, config.VoiceConfig, error) {
	name := voice
	if name == "" {
		name = e.cfg.DefaultVoice
	}
	meta, ok := e.cfg.Voices[name]
	if !ok {
		return "", config.VoiceConfig{}, fmt.Errorf("unknown voice: %s", name)
	}
	if meta.RefAudioPath == "" {
		base := e.cfg.Voices[e.cfg.DefaultVoice]
		meta.RefAudioPath = base.RefAudioPath
		if meta.PromptText == "" {
			meta.PromptText = base.PromptText
		}
	}
	if meta.RefAudioPath == "" || meta.PromptText == "" {
		return "", config.VoiceConfig{}, fmt.Errorf("voice %s has no reference audio configured", name)
	}
	return name, meta, nil
}

// BuildPayload constructs the exact gsv.cpp /tts JSON request payload.
func (e *EngineClient) BuildPayload(text, voice string, speed float64, stream bool, sampleSteps int, textLang string) (map[string]any, error) {
	name, meta, err := e.VoiceParams(voice)
	if err != nil {
		return nil, err
	}
	lang, err := ValidateLanguage(textLang)
	if err != nil {
		return nil, err
	}
	if lang == "" {
		lang = meta.TextLang
		if lang == "" {
			lang = "zh"
		}
	}
	// sample_steps MUST be >= 1: 0-step DiT replies HTTP 200 with an empty body.
	steps := sampleSteps
	if steps <= 0 {
		steps = meta.SampleSteps
	}
	if steps <= 0 {
		steps = 4
	}
	promptLang := meta.PromptLang
	if promptLang == "" {
		promptLang = "zh"
	}

	body := map[string]any{
		"text":              text,
		"text_lang":         lang,
		"ref_audio_path":    meta.RefAudioPath,
		"prompt_text":       meta.PromptText,
		"prompt_lang":       promptLang,
		"stream":            stream,
		"sample_steps":      steps,
		"text_split_method": "cut0",
		"seed":              e.cfg.Seed,
		"dit_window":        e.cfg.Engine.DitWindow,
		"dit_cfg_off_t":     e.cfg.Engine.DitCfgOffT,
	}

	if speed <= 0 {
		speed = e.cfg.DefaultSpeed(name)
	}
	if math.Abs(speed-1.0) > 1e-6 {
		if speed < 0.1 {
			speed = 0.1
		}
		if speed > 4.0 {
			speed = 4.0
		}
		body["speed_factor"] = speed
	}
	if e.cfg.Engine.AllowVoiceSwitch && name != e.cfg.DefaultVoice {
		body["voice"] = name
	}
	return body, nil
}

// StreamSegment calls POST /tts (stream=true), strips and validates the 48k/16bit/mono WAV header,
// and delivers raw PCM chunks to emit.
func (e *EngineClient) StreamSegment(ctx context.Context, text, voice string, speed float64, sampleSteps int, textLang string, emit func(raw48k []byte) error) error {
	payload, err := e.BuildPayload(text, voice, speed, true, sampleSteps, textLang)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL()+"/tts", bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("engine request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("engine HTTP %d: %s", resp.StatusCode, string(snippet))
	}

	// Accumulate bytes until we have a complete WAV header.
	var hdrBuf []byte
	var wf audio.WAVFormat
	parsed := false
	tmp := make([]byte, 4096)
	for len(hdrBuf) < 4096 {
		n, rerr := resp.Body.Read(tmp)
		if n > 0 {
			hdrBuf = append(hdrBuf, tmp[:n]...)
			if f, perr := audio.ParseWAVHeader(hdrBuf); perr == nil {
				if f.Channels != audio.SrcChannels || f.SampleRate != audio.SrcSampleRate || f.Bits != audio.SrcBits {
					return fmt.Errorf("unexpected engine format: %dHz/%dch/%dbit", f.SampleRate, f.Channels, f.Bits)
				}
				wf = f
				parsed = true
				break
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return rerr
		}
	}
	if !parsed {
		return errors.New("engine returned no valid WAV header")
	}

	totalPCM := 0
	if len(hdrBuf) > wf.DataOffset {
		tail := hdrBuf[wf.DataOffset:]
		totalPCM += len(tail)
		if err := emit(tail); err != nil {
			return err
		}
	}

	for {
		n, rerr := resp.Body.Read(tmp)
		if n > 0 {
			totalPCM += n
			if err := emit(tmp[:n]); err != nil {
				return err
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return rerr
		}
	}
	if totalPCM == 0 {
		return errors.New("engine returned no audio for segment; check text language and sidecar")
	}
	return nil
}

// Health queries GET /health on the gsv.cpp engine.
func (e *EngineClient) Health(ctx context.Context) (EngineHealth, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, e.baseURL()+"/health", nil)
	if err != nil {
		return EngineHealth{}, err
	}
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return EngineHealth{OK: false, Error: err.Error()}, err
	}
	defer resp.Body.Close()
	var h EngineHealth
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return EngineHealth{OK: false, Error: err.Error()}, err
	}
	return h, nil
}

// Models queries GET /models on the engine.
func (e *EngineClient) Models(ctx context.Context) (map[string]any, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, e.baseURL()+"/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// ReloadVoice instructs gsv.cpp to switch GPT weights.
func (e *EngineClient) ReloadVoice(ctx context.Context, voice string) (map[string]any, error) {
	if voice == "" {
		voice = e.cfg.DefaultVoice
	}
	reqCtx, cancel := context.WithTimeout(ctx, 300*time.Second)
	defer cancel()
	u := e.baseURL() + "/set_gpt_weights?weights_path=" + url.QueryEscape(voice)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("reload voice HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var out map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out, nil
}
