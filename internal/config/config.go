package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/version"
)

// Role defines access level for API and workbench endpoints.
type Role string

const (
	RoleAdmin  Role = "admin"
	RoleClient Role = "client"
)

// TokenRecord represents an API token with explicit role and revocation state.
type TokenRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      Role   `json:"role"`
	Token     string `json:"token"`
	Revoked   bool   `json:"revoked,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

// EngineConfig configures the upstream gsv.cpp HTTP inference server.
type EngineConfig struct {
	Host             string  `json:"host"`
	Port             int     `json:"port"`
	SidecarHost      string  `json:"sidecar_host,omitempty"`
	SidecarPort      int     `json:"sidecar_port,omitempty"`
	TimeoutSec       int     `json:"timeout"`
	AllowVoiceSwitch bool    `json:"allow_voice_switch"`
	Device           string  `json:"device,omitempty"`
	Threads          int     `json:"threads,omitempty"`
	DitWindow        int     `json:"dit_window,omitempty"`
	DitCfgOffT       float64 `json:"dit_cfg_off_t,omitempty"`
}

// VoiceConfig holds synthesis parameters for a single voice (default: "si").
type VoiceConfig struct {
	DisplayName  string  `json:"display_name,omitempty"`
	ModelLabel   string  `json:"model_label,omitempty"`
	RefAudioPath string  `json:"ref_audio_path"`
	PromptText   string  `json:"prompt_text"`
	TextLang     string  `json:"text_lang"`
	PromptLang   string  `json:"prompt_lang"`
	SampleSteps  int     `json:"sample_steps"`
	SpeedFactor  float64 `json:"speed_factor"`
}

// SegmentConfig controls sentence/chunk splitting for low-latency streaming.
type SegmentConfig struct {
	FirstMin  int `json:"first_min"`
	FirstMax  int `json:"first_max"`
	ChunkMin  int `json:"chunk_min"`
	ChunkMax  int `json:"chunk_max"`
	TailSlack int `json:"tail_slack"`
}

// AudioConfig controls streaming PCM pipeline defaults.
type AudioConfig struct {
	SampleRate     int     `json:"sample_rate"`
	SegmentPauseMs int     `json:"segment_pause_ms"`
	LeadTrimMs     int     `json:"lead_trim_ms"`
	FadeMs         int     `json:"fade_ms"`
	SeamFadeMs     int     `json:"seam_fade_ms"`
	MaxInflight    int     `json:"max_inflight"`
	MaxQueuedBytes int     `json:"max_queued_bytes"`
	CharsPerSec    float64 `json:"chars_per_sec"`
	Warmup         bool    `json:"warmup"`
	WarmupText     string  `json:"warmup_text"`
}

// PostprocessOptions configures bounded CPU-only FFmpeg speech finishing.
type PostprocessOptions struct {
	Enabled     bool    `json:"enabled"`
	BreathGuard bool    `json:"breath_guard"`
	EQ          bool    `json:"eq"`
	Threshold   float64 `json:"threshold"`
	Ratio       float64 `json:"ratio"`
	Attack      float64 `json:"attack"`
	Release     float64 `json:"release"`
	Range       float64 `json:"range"`
	NR          float64 `json:"nr"`
	NF          float64 `json:"nf"`
}

// PostprocessConfig supports global defaults plus per-voice overrides.
type PostprocessConfig struct {
	Enabled     bool                          `json:"enabled"`
	BreathGuard bool                          `json:"breath_guard"`
	EQ          bool                          `json:"eq"`
	Threshold   float64                       `json:"threshold,omitempty"`
	Ratio       float64                       `json:"ratio,omitempty"`
	Attack      float64                       `json:"attack,omitempty"`
	Release     float64                       `json:"release,omitempty"`
	Range       float64                       `json:"range,omitempty"`
	NR          float64                       `json:"nr,omitempty"`
	NF          float64                       `json:"nf,omitempty"`
	ScratchDir  string                        `json:"scratch_dir,omitempty"`
	Voices      map[string]PostprocessOptions `json:"voices,omitempty"`
}

// GatewayConfig configures the local HTTP API gateway.
type GatewayConfig struct {
	Host               string `json:"host"`
	Port               int    `json:"port"`
	Token              string `json:"token,omitempty"` // legacy primary admin token (migrated into Auth.Tokens)
	MaxConcurrentPerIP int    `json:"max_concurrent_per_ip"`
	EngineWaitSec      int    `json:"engine_wait_s"`
}

// NetworkConfig configures optional remote/LAN listener, TLS, and proxy trust.
type NetworkConfig struct {
	LANEnabled       bool     `json:"lan_enabled"`
	LANPort          int      `json:"lan_port"`
	AllowRemoteAdmin bool     `json:"allow_remote_admin"`
	TLSCert          string   `json:"tls_cert,omitempty"`
	TLSKey           string   `json:"tls_key,omitempty"`
	TrustedProxies   []string `json:"trusted_proxies,omitempty"`
}

// UpdateConfig configures optional GitHub Release update checks for Siyin-Next.
// Repo is intentionally excluded from JSON persistence and always locked to version.Repo.
type UpdateConfig struct {
	Enabled            bool   `json:"enabled"`
	Repo               string `json:"-"`
	IgnoredVersion     string `json:"ignored_version,omitempty"`
	CheckIntervalHours int    `json:"check_interval_hours"`
	LastCheckedAt      string `json:"last_checked_at,omitempty"`
	CachedLatest       string `json:"cached_latest,omitempty"`
	CachedURL          string `json:"cached_url,omitempty"`
	CachedNotes        string `json:"cached_notes,omitempty"`
}

// AuthConfig holds role-based multi-token configuration.
type AuthConfig struct {
	Tokens []TokenRecord `json:"tokens"`
}

// PathsConfig allows explicit overrides for binaries and data directories.
type PathsConfig struct {
	AppRoot     string `json:"app_root,omitempty"`
	EngineBin   string `json:"engine_bin,omitempty"`
	ModelsDir   string `json:"models_dir,omitempty"`
	SidecarDir  string `json:"sidecar_dir,omitempty"`
	PythonBin   string `json:"python_bin,omitempty"`
	FFmpegBin   string `json:"ffmpeg_bin,omitempty"`
	DataDir     string `json:"data_dir,omitempty"`
}

// TTSDefaults holds global fallback synthesis knobs.
type TTSDefaults struct {
	SpeedFactor float64 `json:"speed_factor"`
	SampleSteps int     `json:"sample_steps"`
}

// Config is the root configuration document, backward-compatible with original Siyin config.json.
type Config struct {
	AppRoot      string                 `json:"_app_root,omitempty"`
	Engine       EngineConfig           `json:"engine"`
	DefaultVoice string                 `json:"default_voice"`
	Seed         int64                  `json:"seed"`
	Voices       map[string]VoiceConfig `json:"voices"`
	Segment      SegmentConfig          `json:"segment"`
	Audio        AudioConfig            `json:"audio"`
	Postprocess  PostprocessConfig      `json:"postprocess"`
	Gateway      GatewayConfig          `json:"gateway"`
	Network      NetworkConfig          `json:"network"`
	Update       UpdateConfig           `json:"update"`
	Auth         AuthConfig             `json:"auth"`
	Paths        PathsConfig            `json:"paths,omitempty"`
	TTSDefaults  TTSDefaults            `json:"tts_defaults"`
}

// DefaultPostprocessOptions returns the tuned defaults from Siyin v1.1.0.
func DefaultPostprocessOptions() PostprocessOptions {
	return PostprocessOptions{
		Enabled:     true,
		BreathGuard: true,
		EQ:          true,
		Threshold:   0.050,
		Ratio:       3.0,
		Attack:      3.0,
		Release:     120.0,
		Range:       0.45,
		NR:          10.0,
		NF:          -42.0,
	}
}

// Default creates a safe, loopback-only default configuration tuned for the "si" voice.
func Default(appRoot string) *Config {
	root := filepath.Clean(appRoot)
	if root == "" {
		root = "."
	}
	pp := DefaultPostprocessOptions()
	return &Config{
		AppRoot: root,
		Engine: EngineConfig{
			Host:             "127.0.0.1",
			Port:             9880,
			SidecarHost:      "127.0.0.1",
			SidecarPort:      9882,
			TimeoutSec:       120,
			AllowVoiceSwitch: false,
			Device:           defaultDevice(),
		},
		DefaultVoice: "si",
		Seed:         20261014,
		Voices: map[string]VoiceConfig{
			"si": {
				DisplayName:  "祀",
				ModelLabel:   "GPT-SoVITS · v5turbo",
				RefAudioPath: filepath.Join(root, "models", "voices", "si", "ref_si.wav"),
				PromptText:   "你的小监督和你简直一个样，都快要站着睡着了，还在那硬撑着。",
				TextLang:     "zh",
				PromptLang:   "zh",
				SampleSteps:  4,
				SpeedFactor:  0.88,
			},
		},
		Segment: SegmentConfig{
			FirstMin:  20,
			FirstMax:  40,
			ChunkMin:  36,
			ChunkMax:  48,
			TailSlack: 8,
		},
		Audio: AudioConfig{
			SampleRate:     24000,
			SegmentPauseMs: 200,
			LeadTrimMs:     250,
			FadeMs:         20,
			SeamFadeMs:     6,
			MaxInflight:    2,
			MaxQueuedBytes: 576000,
			CharsPerSec:    4.5,
			Warmup:         true,
			WarmupText:     "你好。",
		},
		Postprocess: PostprocessConfig{
			Enabled:     true,
			BreathGuard: true,
			EQ:          true,
			Threshold:   pp.Threshold,
			Ratio:       pp.Ratio,
			Attack:      pp.Attack,
			Release:     pp.Release,
			Range:       pp.Range,
			NR:          pp.NR,
			NF:          pp.NF,
			Voices: map[string]PostprocessOptions{
				"si": pp,
			},
		},
		Gateway: GatewayConfig{
			Host:               "127.0.0.1",
			Port:               9881,
			MaxConcurrentPerIP: 2,
			EngineWaitSec:      30,
		},
		Network: NetworkConfig{
			LANEnabled:       false,
			LANPort:          9890,
			AllowRemoteAdmin: false,
		},
		Update: UpdateConfig{
			Enabled:            true,
			Repo:               version.Repo,
			CheckIntervalHours: 12,
		},
		TTSDefaults: TTSDefaults{
			SpeedFactor: 0.88,
			SampleSteps: 4,
		},
	}
}

func defaultDevice() string {
	return "auto"
}

// IsValidDevice reports whether raw is a supported engine device setting:
// "auto", "cpu", "vulkan", "cuda", "metal", or an indexed backend ("vulkan:0", "cuda:0", "0").
func IsValidDevice(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "auto", "cpu", "vulkan", "cuda", "metal":
		return true
	}
	if s == "" {
		return false
	}
	// Accept numeric index ("0") or "<backend>:<index>" (e.g. "vulkan:0", "cuda:1").
	if idx := strings.IndexByte(s, ':'); idx >= 0 {
		prefix, suffix := s[:idx], s[idx+1:]
		if (prefix != "vulkan" && prefix != "cuda" && prefix != "metal") || suffix == "" {
			return false
		}
		for i := 0; i < len(suffix); i++ {
			if suffix[i] < '0' || suffix[i] > '9' {
				return false
			}
		}
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// NormalizeDevice canonicalizes a configured device string, defaulting empty or
// unrecognized values to "auto" while preserving explicit valid values.
func NormalizeDevice(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || !IsValidDevice(s) {
		return "auto"
	}
	return s
}

// GenerateToken returns a cryptographically random URL-safe token.
func GenerateToken(prefix string) string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	raw := base64.RawURLEncoding.EncodeToString(buf[:])
	if prefix != "" {
		return prefix + "_" + raw
	}
	return raw
}

// GenerateID returns a short random hex-like ID for token records.
func GenerateID() string {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("%x", buf[:])
}

// Load reads config from path, resolves @APP_ROOT@ placeholders, migrates legacy
// gateway.token into Auth.Tokens, and enforces safe defaults (loopback gateway).
func Load(path, appRoot string) (*Config, error) {
	if appRoot == "" {
		appRoot = filepath.Dir(filepath.Dir(path))
	}
	absRoot, err := filepath.Abs(appRoot)
	if err == nil {
		appRoot = absRoot
	}
	cfg := Default(appRoot)

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg.EnsureBootstrap()
			return cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}

	cfg.ResolvePaths(appRoot)
	cfg.EnsureBootstrap()
	cfg.DiscoverUpstreamVoices(appRoot)
	return cfg, nil
}

// ResolvePaths expands @APP_ROOT@ and relocates moved installation prefixes.
func (c *Config) ResolvePaths(newRoot string) {
	prev := c.AppRoot
	root := filepath.Clean(newRoot)
	fix := func(v string) string {
		if strings.HasPrefix(v, "@APP_ROOT@") {
			rel := strings.TrimPrefix(v, "@APP_ROOT@")
			rel = strings.TrimLeft(rel, `/\`)
			return filepath.Join(root, filepath.FromSlash(rel))
		}
		if prev != "" && !strings.EqualFold(filepath.Clean(prev), root) {
			normVal := filepath.ToSlash(v)
			normPrev := strings.TrimRight(filepath.ToSlash(prev), "/") + "/"
			if strings.HasPrefix(normVal, normPrev) {
				rel := normVal[len(normPrev):]
				return filepath.Join(root, filepath.FromSlash(rel))
			}
		}
		return v
	}
	for k, v := range c.Voices {
		v.RefAudioPath = fix(v.RefAudioPath)
		if v.DisplayName == "" && k == "si" {
			v.DisplayName = "祀"
		}
		if v.ModelLabel == "" && k == "si" {
			v.ModelLabel = "GPT-SoVITS · v5turbo"
		}
		if v.SampleSteps <= 0 {
			v.SampleSteps = 4
		}
		if v.SpeedFactor <= 0 {
			v.SpeedFactor = 0.88
		}
		if v.TextLang == "" {
			v.TextLang = "zh"
		}
		if v.PromptLang == "" {
			v.PromptLang = "zh"
		}
		c.Voices[k] = v
	}
	c.Paths.AppRoot = root
	c.Paths.EngineBin = fix(c.Paths.EngineBin)
	c.Paths.ModelsDir = fix(c.Paths.ModelsDir)
	c.Paths.SidecarDir = fix(c.Paths.SidecarDir)
	c.Paths.PythonBin = fix(c.Paths.PythonBin)
	c.Paths.FFmpegBin = fix(c.Paths.FFmpegBin)
	c.Paths.DataDir = fix(c.Paths.DataDir)
	c.AppRoot = root
}

// EnsureBootstrap fills missing defaults, enforces safe gateway host, and guarantees
// at least one active admin token exists (migrating legacy gateway.token if present).
func (c *Config) EnsureBootstrap() {
	if c.DefaultVoice == "" {
		c.DefaultVoice = "si"
	}
	if c.Engine.Host == "" {
		c.Engine.Host = "127.0.0.1"
	}
	if c.Engine.Port <= 0 {
		c.Engine.Port = 9880
	}
	if c.Engine.SidecarHost == "" {
		c.Engine.SidecarHost = "127.0.0.1"
	}
	if c.Engine.SidecarPort <= 0 {
		c.Engine.SidecarPort = 9882
	}
	if c.Engine.TimeoutSec <= 0 {
		c.Engine.TimeoutSec = 120
	}
	if c.Engine.Device == "" {
		c.Engine.Device = defaultDevice()
	}
	if c.Gateway.Host == "" {
		c.Gateway.Host = "127.0.0.1"
	}
	if c.Gateway.Port <= 0 {
		c.Gateway.Port = 9881
	}
	if c.Gateway.MaxConcurrentPerIP <= 0 {
		c.Gateway.MaxConcurrentPerIP = 2
	}
	if c.Network.LANPort <= 0 {
		c.Network.LANPort = 9890
	}
	if c.Audio.SampleRate != 24000 && c.Audio.SampleRate != 48000 {
		c.Audio.SampleRate = 24000
	}
	if c.Audio.MaxInflight <= 0 {
		c.Audio.MaxInflight = 2
	}
	if c.Audio.MaxQueuedBytes <= 0 {
		c.Audio.MaxQueuedBytes = 576000
	}
	if c.Audio.CharsPerSec <= 0 {
		c.Audio.CharsPerSec = 4.5
	}
	if c.TTSDefaults.SpeedFactor <= 0 {
		c.TTSDefaults.SpeedFactor = 0.88
	}
	if c.TTSDefaults.SampleSteps <= 0 {
		c.TTSDefaults.SampleSteps = 4
	}
	c.Normalize()

	// Migrate legacy single gateway.token into Auth.Tokens as admin token if absent.
	if c.Gateway.Token != "" {
		found := false
		for _, rec := range c.Auth.Tokens {
			if rec.Token == c.Gateway.Token {
				found = true
				break
			}
		}
		if !found {
			c.Auth.Tokens = append([]TokenRecord{{
				ID:        "primary",
				Name:      "Primary Admin Key",
				Role:      RoleAdmin,
				Token:     c.Gateway.Token,
				CreatedAt: time.Now().Unix(),
			}}, c.Auth.Tokens...)
		}
	}

	// Guarantee at least one active admin token.
	hasAdmin := false
	for _, rec := range c.Auth.Tokens {
		if rec.Role == RoleAdmin && !rec.Revoked && rec.Token != "" {
			hasAdmin = true
			if c.Gateway.Token == "" {
				c.Gateway.Token = rec.Token
			}
			break
		}
	}
	if !hasAdmin {
		tok := GenerateToken("siyin_adm")
		c.Auth.Tokens = append([]TokenRecord{{
			ID:        "primary",
			Name:      "Primary Admin Key",
			Role:      RoleAdmin,
			Token:     tok,
			CreatedAt: time.Now().Unix(),
		}}, c.Auth.Tokens...)
		c.Gateway.Token = tok
	}
}

// Normalize applies safe defaults to optional configuration sections without
// breaking existing configs or overwriting explicit false flags.
func (c *Config) Normalize() {
	c.Engine.Device = NormalizeDevice(c.Engine.Device)
	if c.Engine.Threads < 0 {
		c.Engine.Threads = 0
	}
	// Always lock update repository to the compile-time constant so editing
	// siyin.json can never redirect release checks.
	c.Update.Repo = version.Repo
	c.Update.IgnoredVersion = strings.TrimSpace(c.Update.IgnoredVersion)
	if c.Update.CheckIntervalHours <= 0 {
		c.Update.CheckIntervalHours = 12
	}
}

// PrimaryAdminToken returns the first active admin token.
func (c *Config) PrimaryAdminToken() string {
	for _, rec := range c.Auth.Tokens {
		if rec.Role == RoleAdmin && !rec.Revoked && rec.Token != "" {
			return rec.Token
		}
	}
	return c.Gateway.Token
}

// DefaultSpeed returns the tuned speed for a voice (defaulting to si=0.88).
func (c *Config) DefaultSpeed(voice string) float64 {
	if voice == "" {
		voice = c.DefaultVoice
	}
	if v, ok := c.Voices[voice]; ok && v.SpeedFactor > 0 {
		return v.SpeedFactor
	}
	if c.TTSDefaults.SpeedFactor > 0 {
		return c.TTSDefaults.SpeedFactor
	}
	return 0.88
}

// DataDir resolves the workbench output/database directory.
func (c *Config) DataDir() string {
	if c.Paths.DataDir != "" {
		return c.Paths.DataDir
	}
	return filepath.Join(c.AppRoot, "out", "workbench")
}

// Save writes configuration atomically (temp file + rename).
func Save(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ValidateLANPort ensures the LAN listener port is safe and does not collide with internal ports.
func ValidateLANPort(port int) error {
	if port < 1024 || port > 65535 {
		return fmt.Errorf("lan_port must be within 1024..65535, got %d", port)
	}
	switch port {
	case 9880, 9881, 9882, 9888, 9898:
		return fmt.Errorf("lan_port %d conflicts with reserved internal service port", port)
	}
	return nil
}
