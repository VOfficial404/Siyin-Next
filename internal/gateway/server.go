package gateway

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/api"
	"github.com/VOfficial404/Siyin-Next/internal/audio"
	"github.com/VOfficial404/Siyin-Next/internal/auth"
	"github.com/VOfficial404/Siyin-Next/internal/config"
	"github.com/VOfficial404/Siyin-Next/internal/mcp"
	"github.com/VOfficial404/Siyin-Next/internal/runtime"
	"github.com/VOfficial404/Siyin-Next/internal/tts"
	"github.com/VOfficial404/Siyin-Next/internal/update"
	"github.com/VOfficial404/Siyin-Next/internal/upstream"
	"github.com/VOfficial404/Siyin-Next/internal/version"
	"github.com/VOfficial404/Siyin-Next/internal/webpanel"
	"github.com/VOfficial404/Siyin-Next/internal/workbench"
)

const (
	MaxTextChars = 2000
	RetryAfterS  = 2
)

var contractStreamRe = regexp.MustCompile(`^/v1/text-to-speech/([A-Za-z0-9_.\-]+)/stream$`)

type mcpAudioItem struct {
	data      []byte
	mime      string
	filename  string
	createdAt time.Time
}

// Server hosts the unified multi-protocol TTS gateway, workbench API, admin API,
// and Streamable HTTP MCP endpoint.
type Server struct {
	mu          sync.RWMutex
	cfg         *config.Config
	cfgPath     string
	auth        *auth.Authenticator
	synth       *tts.Synthesizer
	wb          *workbench.Service
	mgr         *runtime.Manager
	installer   *runtime.Installer
	updater     *update.Checker
	webPanel    http.Handler
	mcpSrv      *mcp.Server
	mcpAudioMu  sync.Mutex
	mcpAudios   map[string]mcpAudioItem
	mcpAudioOrd []string
	localHTTP   *http.Server
	lanHTTP     *http.Server
	lanLn       net.Listener
	lanErr      string
	logger      *log.Logger
}

// New creates a gateway Server wired to synthesizer, workbench, and runtime manager.
func New(cfg *config.Config, cfgPath string, synth *tts.Synthesizer, wb *workbench.Service, mgr *runtime.Manager) *Server {
	s := &Server{
		cfg:      cfg,
		cfgPath:  cfgPath,
		auth:     auth.New(cfg.Auth.Tokens, cfg.Network.TrustedProxies, cfg.Gateway.MaxConcurrentPerIP),
		synth:    synth,
		wb:       wb,
		mgr:      mgr,
		webPanel: webpanel.Handler(),
		logger:   log.New(os.Stderr, "[gateway] ", log.LstdFlags),
	}
	s.updater = update.NewChecker(cfg.Update, func(u config.UpdateConfig) {
		u.Repo = version.Repo
		s.mu.Lock()
		s.cfg.Update = u
		_ = s.saveConfigLocked()
		s.mu.Unlock()
	})
	if mgr != nil {
		s.installer = runtime.NewInstaller(mgr)
	}
	s.mcpSrv = mcp.NewServer(&inProcessMCPOps{srv: s})
	return s
}

// Updater exposes the app update checker (useful for configuring test endpoints).
func (s *Server) Updater() *update.Checker {
	return s.updater
}

func (s *Server) localOnlyAdmin() bool {
	return !s.config().Network.AllowRemoteAdmin
}

// Handler returns the root http.Handler (useful for httptest and embedded serving).
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(s.serveHTTP)
}

// StartLocal starts the primary loopback HTTP server (default 127.0.0.1:9881)
// and optionally the LAN listener if configured.
func (s *Server) Start(ctx context.Context) error {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	host := cfg.Gateway.Host
	if host == "" {
		host = "127.0.0.1"
	}
	// Safety invariant: never expose unauthenticated gateway on non-loopback address.
	if host != "127.0.0.1" && host != "localhost" && host != "::1" && cfg.PrimaryAdminToken() == "" {
		return errors.New("refusing to bind non-loopback address without an active API token")
	}

	addr := fmt.Sprintf("%s:%d", host, cfg.Gateway.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
	}
	s.mu.Lock()
	s.localHTTP = srv
	s.mu.Unlock()

	go func() {
		var serveErr error
		if cfg.Network.TLSCert != "" && cfg.Network.TLSKey != "" {
			serveErr = srv.ServeTLS(ln, cfg.Network.TLSCert, cfg.Network.TLSKey)
		} else {
			serveErr = srv.Serve(ln)
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			s.logger.Printf("local server error: %v", serveErr)
		}
	}()

	if cfg.Network.LANEnabled {
		if err := s.StartLAN(cfg.Network.LANPort); err != nil {
			s.mu.Lock()
			s.lanErr = err.Error()
			s.mu.Unlock()
		}
	}
	if cfg.Update.Enabled && s.updater != nil {
		s.updater.CheckAsync(ctx)
	}
	return nil
}

// StartLAN enables the optional 0.0.0.0:<port> listener with mandatory auth.
func (s *Server) StartLAN(port int) error {
	if err := config.ValidateLANPort(port); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.PrimaryAdminToken() == "" {
		return errors.New("请先配置 API Token 再开启局域网访问")
	}
	if s.lanHTTP != nil {
		_ = s.lanHTTP.Close()
		s.lanHTTP = nil
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
	}
	s.lanHTTP = srv
	s.lanLn = ln
	s.lanErr = ""
	cert, key := s.cfg.Network.TLSCert, s.cfg.Network.TLSKey
	go func() {
		var serveErr error
		if cert != "" && key != "" {
			serveErr = srv.ServeTLS(ln, cert, key)
		} else {
			serveErr = srv.Serve(ln)
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			s.logger.Printf("lan server error: %v", serveErr)
		}
	}()
	return nil
}

// StopLAN shuts down the optional LAN listener.
func (s *Server) StopLAN() {
	s.mu.Lock()
	srv := s.lanHTTP
	s.lanHTTP = nil
	s.lanLn = nil
	s.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

// Shutdown gracefully stops both local and LAN listeners.
func (s *Server) Shutdown(ctx context.Context) {
	s.StopLAN()
	s.mu.Lock()
	srv := s.localHTTP
	s.localHTTP = nil
	s.mu.Unlock()
	if srv != nil {
		_ = srv.Shutdown(ctx)
	}
}

func (s *Server) config() *config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Server) saveConfigLocked() error {
	if s.cfgPath == "" {
		return nil
	}
	return config.Save(s.cfgPath, s.cfg)
}

func setCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, X-Auth-Token, xi-api-key, Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Expose-Headers", "X-Sample-Rate, X-Channels, X-Format, X-Voice, Retry-After, X-Audio-Seconds, X-Postprocess")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	setCORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg, "code": code})
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		setCORS(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	path := r.URL.Path

	// Embedded Web Control Panel shell (static HTML/JS/CSS; SPA authenticates via /api/v1/*).
	if path == "/web" {
		http.Redirect(w, r, "/web/", http.StatusFound)
		return
	}
	if strings.HasPrefix(path, "/web/") {
		s.webPanel.ServeHTTP(w, r)
		return
	}

	// Root service discovery: browser HTML requests redirect to /web/; API clients receive JSON.
	if path == "/" && r.Method == http.MethodGet {
		if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html") {
			http.Redirect(w, r, "/web/", http.StatusFound)
			return
		}
		if !auth.IsLoopbackRemote(r.RemoteAddr) {
			if _, ok := s.auth.Authenticate(r); !ok {
				writeErr(w, http.StatusUnauthorized, "invalid or missing token")
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"service": "siyin-next-gateway",
			"version": version.Version,
			"endpoints": []string{
				"GET  /web/                             (Embedded Web Control Panel)",
				"GET  /v1/health",
				"GET  /v1/models",
				"GET  /v1/voices",
				"POST /v1/audio/speech                  (OpenAI TTS compatible)",
				"POST /v1/text-to-speech/{voice}/stream (Siyin / ElevenLabs stream)",
				"GET/POST /tts                          (GPT-SoVITS API v2 compatible)",
				"POST /v1/tts                           (Whole WAV + postprocess)",
				"POST /v1/tts/stream                    (Legacy stream)",
				"POST /mcp                              (Streamable HTTP MCP)",
				"GET/POST /api/v1/tasks                 (Workbench library & queue)",
				"GET  /api/v1/update                    (Cached GitHub Release update status)",
			},
		})
		return
	}

	// Loopback GET health/voices compatibility; remote always requires auth!
	isLoopback := auth.IsLoopbackRemote(r.RemoteAddr)
	if r.Method == http.MethodGet && (path == "/health" || path == "/v1/health" || path == "/voices" || path == "/v1/voices" || path == "/v1/models") {
		if !isLoopback {
			if _, ok := s.auth.Authenticate(r); !ok {
				writeErr(w, http.StatusUnauthorized, "invalid or missing token")
				return
			}
		}
		switch path {
		case "/health", "/v1/health":
			s.handleHealth(w, r)
		case "/voices", "/v1/voices":
			s.handleVoices(w, r)
		case "/v1/models":
			s.handleOpenAIModels(w, r)
		}
		return
	}

	// All remaining endpoints require valid authentication.
	principal, ok := s.auth.Authenticate(r)
	if !ok {
		if s.auth.IsRateLimited(principal.ClientIP) {
			w.Header().Set("Retry-After", "60")
			writeErr(w, http.StatusTooManyRequests, "too many authentication failures; try again later")
			return
		}
		writeErr(w, http.StatusUnauthorized, "invalid or missing token")
		return
	}

	// ---- OpenAI TTS Standard ----
	if path == "/v1/audio/speech" && r.Method == http.MethodPost {
		s.handleOpenAISpeech(w, r, principal)
		return
	}

	// ---- GPT-SoVITS API v2 ----
	if path == "/tts" && (r.Method == http.MethodPost || r.Method == http.MethodGet) {
		s.handleGPTSoVITSv2(w, r, principal)
		return
	}

	// ---- Siyin Native / ElevenLabs-style Streaming ----
	if m := contractStreamRe.FindStringSubmatch(path); m != nil && r.Method == http.MethodPost {
		s.handleContractStream(w, r, principal, m[1])
		return
	}
	if path == "/v1/tts" && r.Method == http.MethodPost {
		s.handleWholeWAV(w, r, principal)
		return
	}
	if path == "/v1/tts/stream" && r.Method == http.MethodPost {
		s.handleLegacyStream(w, r, principal)
		return
	}

	// ---- Streamable HTTP MCP ----
	if path == "/mcp" {
		s.mcpSrv.ServeHTTP(w, r, principal.CanAdmin(s.localOnlyAdmin()))
		return
	}
	if strings.HasPrefix(path, "/api/v1/mcp/audio/") && r.Method == http.MethodGet {
		s.handleMCPAudioDownload(w, r, strings.TrimPrefix(path, "/api/v1/mcp/audio/"))
		return
	}

	// ---- App Update Status (Client or Admin, returns cached status) ----
	if path == "/api/v1/update" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, s.updater.Status())
		return
	}

	// ---- Workbench API (Client or Admin) ----
	if strings.HasPrefix(path, "/api/v1/tasks") || path == "/api/v1/status" || path == "/api/v1/history" || path == "/api/v1/queue/pause" {
		s.handleWorkbench(w, r, principal)
		return
	}

	// ---- Admin API (loopback-only by default; remote admin requires AllowRemoteAdmin=true + Admin Token) ----
	if strings.HasPrefix(path, "/api/v1/admin/") {
		localOnly := s.localOnlyAdmin()
		if !principal.CanAdmin(localOnly) {
			if principal.Role != config.RoleAdmin {
				writeErr(w, http.StatusForbidden, "管理操作需要管理员角色 Token")
			} else {
				writeErr(w, http.StatusForbidden, "管理操作（服务启停、密钥与网络设置、参考音频修改）仅允许本机管理员执行（如需远程管理请开启 --allow-remote-admin）")
			}
			return
		}
		s.handleAdmin(w, r)
		return
	}

	writeErr(w, http.StatusNotFound, "not found: "+path)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	cfg := s.config()
	eng, err := s.synth.Backend().Health(r.Context())
	if err != nil {
		eng = tts.EngineHealth{OK: false, Error: err.Error()}
	}
	voice := eng.Voice
	if voice == "" {
		voice = cfg.DefaultVoice
	}
	meta := cfg.Voices[voice]
	steps := meta.SampleSteps
	if steps <= 0 {
		steps = cfg.TTSDefaults.SampleSteps
	}
	voices := make([]string, 0, len(cfg.Voices))
	for k := range cfg.Voices {
		voices = append(voices, k)
	}
	sort.Strings(voices)

	var gpu *runtime.GPUInfo
	if s.mgr != nil {
		gpu = s.mgr.QueryGPU()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                 eng.OK,
		"model":              voice,
		"voice":              voice,
		"sample_rate":        cfg.Audio.SampleRate,
		"channels":           1,
		"format":             "pcm_s16le",
		"sample_steps":       steps,
		"gpu":                gpu,
		"service":            "siyin-next-gateway",
		"engine":             eng,
		"default_voice":      cfg.DefaultVoice,
		"text_languages":     tts.SupportedLanguages,
		"stream_postprocess": false,
		"voices":             voices,
		"formats":            audio.AvailableFormats(audio.FindFFmpeg(cfg)),
		"stats":              s.synth.Stats().Snapshot(),
		"active_requests":    s.auth.ActiveSnapshot(),
		"limits":             map[string]any{"concurrent_per_ip": s.auth.MaxConcurrentPerIP()},
		"time":               time.Now().Unix(),
	})
}

func (s *Server) handleVoices(w http.ResponseWriter, r *http.Request) {
	cfg := s.config()
	names := make([]string, 0, len(cfg.Voices))
	for k := range cfg.Voices {
		names = append(names, k)
	}
	sort.Strings(names)
	list := make([]map[string]any, 0, len(names))
	for _, name := range names {
		m := cfg.Voices[name]
		list = append(list, map[string]any{
			"name":          name,
			"display_name":  m.DisplayName,
			"model_label":   m.ModelLabel,
			"text_lang":     m.TextLang,
			"prompt_lang":   m.PromptLang,
			"speed_factor":  m.SpeedFactor,
			"sample_steps":  m.SampleSteps,
			"has_reference": m.RefAudioPath != "",
		})
	}
	var current any
	if mods, err := s.synth.Backend().Models(r.Context()); err == nil {
		current = mods["current"]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"current": current,
		"default": cfg.DefaultVoice,
		"voices":  list,
	})
}

func (s *Server) handleOpenAIModels(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	models := []map[string]any{
		{"id": "siyin-v5turbo", "object": "model", "created": now, "owned_by": "siyin-next"},
		{"id": "tts-1", "object": "model", "created": now, "owned_by": "siyin-next"},
		{"id": "tts-1-hd", "object": "model", "created": now, "owned_by": "siyin-next"},
		{"id": "gpt-4o-mini-tts", "object": "model", "created": now, "owned_by": "siyin-next"},
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   models,
	})
}

// resolveVoiceOrDefault maps OpenAI built-in placeholder names ("alloy", "nova", etc.)
// cleanly to the configured default voice ("si") so AstrBot / Muse / Grok Bot work out of the box!
func (s *Server) resolveVoice(cfg *config.Config, requested string, strict bool) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return cfg.DefaultVoice, nil
	}
	if _, ok := cfg.Voices[requested]; ok {
		return requested, nil
	}
	if !strict {
		return cfg.DefaultVoice, nil
	}
	return "", fmt.Errorf("unknown voice_id: %s", requested)
}

func (s *Server) handleOpenAISpeech(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	if !s.auth.AcquireSlot(p.ClientIP) {
		w.Header().Set("Retry-After", strconv.Itoa(RetryAfterS))
		writeErr(w, http.StatusTooManyRequests, "too many concurrent requests")
		return
	}
	defer s.auth.ReleaseSlot(p.ClientIP)

	var body struct {
		Model          string   `json:"model"`
		Input          string   `json:"input"`
		Text           string   `json:"text"`
		Voice          string   `json:"voice"`
		ResponseFormat string   `json:"response_format"`
		Speed          *float64 `json:"speed"`
		SampleRate     int      `json:"sample_rate"`
		TextLang       string   `json:"text_lang"`
		Postprocess    *bool    `json:"postprocess"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 2*1024*1024)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	text := strings.TrimSpace(body.Input)
	if text == "" {
		text = strings.TrimSpace(body.Text)
	}
	if text == "" {
		writeErr(w, http.StatusBadRequest, `missing required field "input"`)
		return
	}
	if len([]rune(text)) > MaxTextChars {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("input too long (%d > %d chars)", len([]rune(text)), MaxTextChars))
		return
	}

	cfg := s.config()
	voice, _ := s.resolveVoice(cfg, body.Voice, false)
	speed := cfg.DefaultSpeed(voice)
	if body.Speed != nil {
		if *body.Speed < 0.25 || *body.Speed > 4.0 {
			writeErr(w, http.StatusBadRequest, "speed must be within 0.25..4.0")
			return
		}
		speed = *body.Speed
	}
	sr := body.SampleRate
	if sr == 0 {
		sr = cfg.Audio.SampleRate
	}
	if sr != 24000 && sr != 48000 {
		writeErr(w, http.StatusBadRequest, "sample_rate must be 24000 or 48000")
		return
	}
	lang := body.TextLang
	if lang == "" {
		lang = "auto" // OpenAI clients send mixed Chinese/English without specifying text_lang.
	}
	if _, err := tts.ValidateLanguage(lang); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	format := strings.ToLower(strings.TrimSpace(body.ResponseFormat))
	if format == "" {
		format = "mp3"
		// Gracefully fall back to wav if FFmpeg is unavailable and caller left format default.
		if audio.FindFFmpeg(cfg) == "" {
			format = "wav"
		}
	}
	if _, ok := audio.SupportedFormats[format]; !ok {
		writeErr(w, http.StatusBadRequest, "unsupported response_format: "+format)
		return
	}

	// If caller requested raw pcm and explicitly disabled postprocess (or postprocess is off), stream directly!
	if format == "pcm" && (body.Postprocess != nil && !*body.Postprocess) {
		s.streamPCMResponse(w, r, tts.SynthRequest{
			Text: text, Voice: voice, Speed: speed, SampleRate: sr, TextLang: lang,
		}, false)
		return
	}

	pp := body.Postprocess
	if pp == nil && audio.FindFFmpeg(cfg) == "" {
		f := false
		pp = &f
	}
	pcm, _, err := s.synth.Synthesize(r.Context(), tts.SynthRequest{
		Text: text, Voice: voice, Speed: speed, SampleRate: sr, TextLang: lang, Postprocess: pp, SkipPostprocess: true,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	encoded, mime, meta, err := audio.PolishAndTranscodePCM(r.Context(), pcm, sr, format, cfg, voice, pp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	setCORS(w)
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(encoded)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Voice", voice)
	w.Header().Set("X-Sample-Rate", strconv.Itoa(sr))
	w.Header().Set("X-Audio-Seconds", fmt.Sprintf("%.2f", float64(len(pcm))/2.0/float64(sr)))
	if meta.Enabled {
		w.Header().Set("X-Postprocess", "finished")
	} else {
		w.Header().Set("X-Postprocess", "raw")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encoded)
}

// handleGPTSoVITSv2 implements GET/POST /tts for AstrBot GPT-SoVITS provider and community plugins.
func (s *Server) handleGPTSoVITSv2(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	if !s.auth.AcquireSlot(p.ClientIP) {
		w.Header().Set("Retry-After", strconv.Itoa(RetryAfterS))
		writeErr(w, http.StatusTooManyRequests, "too many concurrent requests")
		return
	}
	defer s.auth.ReleaseSlot(p.ClientIP)

	params := map[string]any{}
	for k, vals := range r.URL.Query() {
		if len(vals) > 0 {
			params[k] = vals[0]
		}
	}
	if r.Method == http.MethodPost {
		ct := strings.ToLower(r.Header.Get("Content-Type"))
		if strings.Contains(ct, "application/x-www-form-urlencoded") {
			if err := r.ParseForm(); err == nil {
				for k, vals := range r.PostForm {
					if len(vals) > 0 {
						params[k] = vals[0]
					}
				}
			}
		} else {
			var jb map[string]any
			if err := json.NewDecoder(io.LimitReader(r.Body, 2*1024*1024)).Decode(&jb); err == nil {
				for k, v := range jb {
					params[k] = v
				}
			}
		}
	}

	text := strings.TrimSpace(asString(params["text"]))
	if text == "" {
		writeErr(w, http.StatusBadRequest, `missing required parameter "text"`)
		return
	}
	if len([]rune(text)) > MaxTextChars {
		writeErr(w, http.StatusBadRequest, "text too long")
		return
	}
	cfg := s.config()
	voice, _ := s.resolveVoice(cfg, asString(params["voice"]), false)
	speed := cfg.DefaultSpeed(voice)
	if v, ok := asFloat(params["speed_factor"]); ok && v >= 0.1 && v <= 4.0 {
		speed = v
	}
	lang := strings.ToLower(strings.TrimSpace(asString(params["text_lang"])))
	switch lang {
	case "":
		lang = "auto"
	case "zh-cn", "zh_cn", "zh-hans":
		lang = "zh"
	case "en-us", "en_us", "en-gb":
		lang = "en"
	}
	if _, err := tts.ValidateLanguage(lang); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	mediaType := strings.ToLower(strings.TrimSpace(asString(params["media_type"])))
	if mediaType == "" {
		mediaType = "wav"
	}
	if mediaType == "raw" {
		mediaType = "pcm"
	}
	if _, ok := audio.SupportedFormats[mediaType]; !ok {
		writeErr(w, http.StatusBadRequest, "unsupported media_type: "+mediaType)
		return
	}
	streaming := asBool(params["streaming_mode"])
	sr := cfg.Audio.SampleRate

	if streaming && (mediaType == "wav" || mediaType == "pcm") {
		s.streamPCMResponse(w, r, tts.SynthRequest{
			Text: text, Voice: voice, Speed: speed, SampleRate: sr, TextLang: lang,
		}, mediaType == "wav")
		return
	}

	pp := asBoolPtr(params["postprocess"])
	if pp == nil && audio.FindFFmpeg(cfg) == "" {
		f := false
		pp = &f
	}
	pcm, _, err := s.synth.Synthesize(r.Context(), tts.SynthRequest{
		Text: text, Voice: voice, Speed: speed, SampleRate: sr, TextLang: lang, Postprocess: pp, SkipPostprocess: true,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	encoded, mime, meta, err := audio.PolishAndTranscodePCM(r.Context(), pcm, sr, mediaType, cfg, voice, pp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	setCORS(w)
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(encoded)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Voice", voice)
	w.Header().Set("X-Sample-Rate", strconv.Itoa(sr))
	if meta.Enabled {
		w.Header().Set("X-Postprocess", "finished")
	} else {
		w.Header().Set("X-Postprocess", "raw")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encoded)
}

func (s *Server) handleContractStream(w http.ResponseWriter, r *http.Request, p auth.Principal, voiceID string) {
	if !s.auth.AcquireSlot(p.ClientIP) {
		w.Header().Set("Retry-After", strconv.Itoa(RetryAfterS))
		writeErr(w, http.StatusTooManyRequests, "too many concurrent requests")
		return
	}
	defer s.auth.ReleaseSlot(p.ClientIP)

	params := map[string]any{}
	for k, vals := range r.URL.Query() {
		if len(vals) > 0 {
			params[k] = vals[0]
		}
	}
	var jb map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 2*1024*1024)).Decode(&jb); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, "request body must be a JSON object")
		return
	}
	for k, v := range jb {
		params[k] = v
	}

	text := strings.TrimSpace(asString(params["text"]))
	if text == "" {
		text = strings.TrimSpace(asString(params["input"]))
	}
	if text == "" {
		writeErr(w, http.StatusBadRequest, `missing required field "text"`)
		return
	}
	if len([]rune(text)) > MaxTextChars {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("text too long (limit %d)", MaxTextChars))
		return
	}

	cfg := s.config()
	voice, err := s.resolveVoice(cfg, voiceID, true)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if pp := asBoolPtr(params["postprocess"]); pp != nil && *pp {
		writeErr(w, http.StatusBadRequest, "real-time streams are raw; use POST /v1/tts or /v1/audio/speech for postprocessing")
		return
	}
	lang, err := tts.ValidateLanguage(asString(params["text_lang"]))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	outFmt := strings.ToLower(strings.TrimSpace(asString(params["output_format"])))
	if outFmt == "" {
		outFmt = "pcm"
	}
	// Accept ElevenLabs pcm_24000 / pcm_48000 shorthands too.
	sr := cfg.Audio.SampleRate
	switch outFmt {
	case "pcm", "pcm_s16le", "s16le":
		outFmt = "pcm"
	case "pcm_24000":
		outFmt = "pcm"
		sr = 24000
	case "pcm_48000":
		outFmt = "pcm"
		sr = 48000
	case "wav":
	default:
		writeErr(w, http.StatusBadRequest, "output_format must be pcm or wav")
		return
	}
	if v, ok := asInt(params["sample_rate"]); ok {
		sr = v
	}
	if sr != 24000 && sr != 48000 {
		writeErr(w, http.StatusBadRequest, "sample_rate must be 24000 or 48000")
		return
	}

	speed := cfg.DefaultSpeed(voice)
	if v, ok := asFloat(params["speed"]); ok {
		speed = v
	} else if v, ok := asFloat(params["speed_factor"]); ok {
		speed = v
	}
	if speed < 0.1 || speed > 4.0 {
		writeErr(w, http.StatusBadRequest, "speed must be within 0.1..4.0")
		return
	}
	steps, _ := asInt(params["sample_steps"])

	s.streamPCMResponse(w, r, tts.SynthRequest{
		Text: text, Voice: voice, Speed: speed, SampleRate: sr, SampleSteps: steps, TextLang: lang,
	}, outFmt == "wav")
}

func (s *Server) handleLegacyStream(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	if !s.auth.AcquireSlot(p.ClientIP) {
		w.Header().Set("Retry-After", strconv.Itoa(RetryAfterS))
		writeErr(w, http.StatusTooManyRequests, "too many concurrent requests")
		return
	}
	defer s.auth.ReleaseSlot(p.ClientIP)

	var body map[string]any
	_ = json.NewDecoder(io.LimitReader(r.Body, 2*1024*1024)).Decode(&body)
	if body == nil {
		body = map[string]any{}
	}
	text := strings.TrimSpace(asString(body["text"]))
	if text == "" {
		text = strings.TrimSpace(asString(body["input"]))
	}
	if text == "" {
		writeErr(w, http.StatusBadRequest, `missing "text"`)
		return
	}
	cfg := s.config()
	voice, _ := s.resolveVoice(cfg, asString(body["voice"]), false)
	speed := cfg.DefaultSpeed(voice)
	if v, ok := asFloat(body["speed"]); ok {
		speed = v
	} else if v, ok := asFloat(body["speed_factor"]); ok {
		speed = v
	}
	sr := cfg.Audio.SampleRate
	if v, ok := asInt(body["sample_rate"]); ok {
		sr = v
	} else if v, ok := asInt(body["sr"]); ok {
		sr = v
	}
	if sr != 24000 && sr != 48000 {
		writeErr(w, http.StatusBadRequest, "sample_rate must be 24000 or 48000")
		return
	}
	fmtName := strings.ToLower(asString(body["format"]))
	if fmtName == "" {
		fmtName = "wav"
	}
	lang, err := tts.ValidateLanguage(asString(body["text_lang"]))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.streamPCMResponse(w, r, tts.SynthRequest{
		Text: text, Voice: voice, Speed: speed, SampleRate: sr, TextLang: lang,
	}, fmtName == "wav")
}

func (s *Server) handleWholeWAV(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	if !s.auth.AcquireSlot(p.ClientIP) {
		w.Header().Set("Retry-After", strconv.Itoa(RetryAfterS))
		writeErr(w, http.StatusTooManyRequests, "too many concurrent requests")
		return
	}
	defer s.auth.ReleaseSlot(p.ClientIP)

	var body map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 2*1024*1024)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	text := strings.TrimSpace(asString(body["text"]))
	if text == "" {
		text = strings.TrimSpace(asString(body["input"]))
	}
	if text == "" {
		writeErr(w, http.StatusBadRequest, `missing "text"`)
		return
	}
	cfg := s.config()
	voice, _ := s.resolveVoice(cfg, asString(body["voice"]), false)
	speed := cfg.DefaultSpeed(voice)
	if v, ok := asFloat(body["speed"]); ok {
		speed = v
	} else if v, ok := asFloat(body["speed_factor"]); ok {
		speed = v
	}
	sr := cfg.Audio.SampleRate
	if v, ok := asInt(body["sample_rate"]); ok {
		sr = v
	} else if v, ok := asInt(body["sr"]); ok {
		sr = v
	}
	if sr != 24000 && sr != 48000 {
		writeErr(w, http.StatusBadRequest, "sample_rate must be 24000 or 48000")
		return
	}
	lang, err := tts.ValidateLanguage(asString(body["text_lang"]))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	pp := asBoolPtr(body["postprocess"])
	if pp == nil && audio.FindFFmpeg(cfg) == "" {
		f := false
		pp = &f
	}
	pcm, meta, err := s.synth.Synthesize(r.Context(), tts.SynthRequest{
		Text: text, Voice: voice, Speed: speed, SampleRate: sr, TextLang: lang, Postprocess: pp,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	wav := append(audio.WAVHeader(sr, 1, 16, uint32(len(pcm))), pcm...)
	setCORS(w)
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Length", strconv.Itoa(len(wav)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Audio-Seconds", fmt.Sprintf("%.2f", float64(len(pcm))/2.0/float64(sr)))
	if meta.Enabled {
		w.Header().Set("X-Postprocess", "finished")
	} else {
		w.Header().Set("X-Postprocess", "raw")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(wav)
}

func (s *Server) streamPCMResponse(w http.ResponseWriter, r *http.Request, req tts.SynthRequest, wrapWAV bool) {
	flusher, _ := w.(http.Flusher)
	setCORS(w)
	if wrapWAV {
		w.Header().Set("Content-Type", "audio/wav")
	} else {
		w.Header().Set("Content-Type", "audio/pcm")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("X-Sample-Rate", strconv.Itoa(req.SampleRate))
	w.Header().Set("X-Channels", "1")
	w.Header().Set("X-Format", "pcm_s16le")
	w.Header().Set("X-Voice", req.Voice)
	w.Header().Set("X-Postprocess", "raw")
	w.WriteHeader(http.StatusOK)

	if wrapWAV {
		_, _ = w.Write(audio.WAVHeader(req.SampleRate, 1, 16, 0xFFFFFFFF))
		if flusher != nil {
			flusher.Flush()
		}
	}

	err := s.synth.Stream(r.Context(), req, func(chunk []byte) error {
		if _, werr := w.Write(chunk); werr != nil {
			return werr
		}
		if flusher != nil {
			flusher.Flush()
		}
		return nil
	})
	if err != nil {
		s.logger.Printf("stream error: %v", err)
	}
}

func (s *Server) handleWorkbench(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	if s.wb == nil {
		writeErr(w, http.StatusServiceUnavailable, "workbench is not enabled")
		return
	}
	path := r.URL.Path

	switch {
	case path == "/api/v1/status" && r.Method == http.MethodGet:
		paused, hot, current, history := s.wb.StateSnapshot()
		cfg := s.config()
		eng, _ := s.synth.Backend().Health(r.Context())
		var gpu *runtime.GPUInfo
		if s.mgr != nil {
			gpu = s.mgr.QueryGPU()
		}
		var installSt any
		runtimeReady := eng.OK
		if s.installer != nil {
			st := s.installer.Status()
			installSt = st
			runtimeReady = runtimeReady || st.Ready
		}
		canAdmin := p.CanAdmin(s.localOnlyAdmin())
		resp := map[string]any{
			"engine_ok":     eng.OK,
			"starting":      s.mgr != nil && s.mgr.Starting(),
			"runtime_ready": runtimeReady,
			"install":       installSt,
			"voice":         cfg.DefaultVoice,
			"speed":         cfg.DefaultSpeed(cfg.DefaultVoice),
			"sample_rate":   cfg.Audio.SampleRate,
			"paused":        paused,
			"hot":           hot,
			"current":       current,
			"gpu":           gpu,
			"history":       history,
			"formats":       audio.AvailableFormats(audio.FindFFmpeg(cfg)),
			"can_admin":     canAdmin,
			"lan_enabled":   cfg.Network.LANEnabled,
			"lan_port":      cfg.Network.LANPort,
			"app_version":   version.Version,
			"app_update":    s.updater.Status(),
		}
		if canAdmin {
			resp["lan_ips"] = runtime.LocalIPv4Addresses()
		}
		writeJSON(w, http.StatusOK, resp)
		return

	case path == "/api/v1/history" && r.Method == http.MethodGet:
		_, _, _, history := s.wb.StateSnapshot()
		writeJSON(w, http.StatusOK, map[string]any{"history": history})
		return

	case path == "/api/v1/queue/pause" && r.Method == http.MethodPost:
		paused := s.wb.TogglePause()
		writeJSON(w, http.StatusOK, map[string]any{"paused": paused})
		return

	case path == "/api/v1/tasks" && r.Method == http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		tasks, err := s.wb.ListTasks(limit)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
		return

	case path == "/api/v1/tasks" && r.Method == http.MethodPost:
		var req workbench.SubmitRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		task, err := s.wb.Submit(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, task)
		return

	case path == "/api/v1/tasks/import" && r.Method == http.MethodPost:
		filename := strings.TrimSpace(r.Header.Get("X-Filename"))
		if filename == "" {
			filename = r.URL.Query().Get("filename")
		}
		if filename == "" {
			filename = "import.wav"
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, 64*1024*1024))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "读取上传音频失败: "+err.Error())
			return
		}
		task, err := s.wb.ImportAudio(r.Context(), filename, data)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, task)
		return
	}

	// Sub-resources under /api/v1/tasks/{id}/...
	rest := strings.TrimPrefix(path, "/api/v1/tasks/")
	parts := strings.Split(rest, "/")
	id := parts[0]
	if !workbench.ValidTaskID(id) {
		writeErr(w, http.StatusBadRequest, "invalid task id")
		return
	}

	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			detail, err := s.wb.GetTask(id)
			if err != nil {
				writeErr(w, http.StatusNotFound, "task not found")
				return
			}
			writeJSON(w, http.StatusOK, detail)
		case http.MethodDelete:
			if err := s.wb.Delete(id); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	action := parts[1]
	switch action {
	case "cancel":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		if err := s.wb.Cancel(id); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "retry":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		if err := s.wb.Retry(id); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "waveform":
		peaks, err := s.wb.Waveform(id, 180)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"peaks": peaks})
	case "export":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var body struct {
			Format string `json:"format"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
		target, err := s.wb.Export(r.Context(), id, body.Format)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"url":  fmt.Sprintf("/api/v1/tasks/%s/audio/%s", id, filepath.Base(target)),
			"file": filepath.Base(target),
		})
	case "audio":
		if len(parts) != 3 {
			writeErr(w, http.StatusNotFound, "missing audio file")
			return
		}
		fp, err := s.wb.AudioFilePath(id, parts[2])
		if err != nil {
			writeErr(w, http.StatusNotFound, "audio file not found")
			return
		}
		setCORS(w)
		http.ServeFile(w, r, fp)
	default:
		writeErr(w, http.StatusNotFound, "unknown task action")
	}
}

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch path {
	case "/api/v1/admin/tokens":
		switch r.Method {
		case http.MethodGet:
			cfg := s.config()
			// Mask token values in list output (only show prefix + last 4 chars).
			out := make([]map[string]any, 0, len(cfg.Auth.Tokens))
			for _, t := range cfg.Auth.Tokens {
				masked := t.Token
				if len(masked) > 10 {
					masked = masked[:8] + "…" + masked[len(masked)-4:]
				}
				out = append(out, map[string]any{
					"id":         t.ID,
					"name":       t.Name,
					"role":       t.Role,
					"preview":    masked,
					"revoked":    t.Revoked,
					"created_at": t.CreatedAt,
				})
			}
			writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
		case http.MethodPost:
			var body struct {
				Name string      `json:"name"`
				Role config.Role `json:"role"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid JSON")
				return
			}
			if strings.TrimSpace(body.Name) == "" {
				body.Name = "Client Key"
			}
			if body.Role != config.RoleAdmin && body.Role != config.RoleClient {
				body.Role = config.RoleClient
			}
			prefix := "siyin_cli"
			if body.Role == config.RoleAdmin {
				prefix = "siyin_adm"
			}
			rec := config.TokenRecord{
				ID:        config.GenerateID(),
				Name:      strings.TrimSpace(body.Name),
				Role:      body.Role,
				Token:     config.GenerateToken(prefix),
				CreatedAt: time.Now().Unix(),
			}
			s.mu.Lock()
			s.cfg.Auth.Tokens = append(s.cfg.Auth.Tokens, rec)
			s.auth.Update(s.cfg.Auth.Tokens, s.cfg.Network.TrustedProxies, s.cfg.Gateway.MaxConcurrentPerIP)
			err := s.saveConfigLocked()
			s.mu.Unlock()
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			// Return plaintext token once on creation.
			writeJSON(w, http.StatusCreated, rec)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return

	case "/api/v1/admin/tokens/revoke":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var body struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
		s.revokeTokenByID(w, body.ID)
		return

	case "/api/v1/admin/update/check":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		st := s.updater.Check(r.Context(), true)
		writeJSON(w, http.StatusOK, st)
		return

	case "/api/v1/admin/update/config":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var req api.UpdateConfigRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		st, err := s.updater.UpdateConfig(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
		return

	case "/api/v1/admin/network":
		if r.Method == http.MethodGet {
			cfg := s.config()
			s.mu.RLock()
			listening := s.lanHTTP != nil
			lanErr := s.lanErr
			s.mu.RUnlock()
			port := cfg.Network.LANPort
			if port == 0 {
				port = 9890
			}
			forceFW := r.URL.Query().Get("refresh_firewall") == "1" || r.URL.Query().Get("force") == "1"
			writeJSON(w, http.StatusOK, map[string]any{
				"enabled":         cfg.Network.LANEnabled,
				"port":            port,
				"listening":       listening,
				"error":           lanErr,
				"trusted_proxies": cfg.Network.TrustedProxies,
				"tls_enabled":     cfg.Network.TLSCert != "" && cfg.Network.TLSKey != "",
				"firewall":        runtime.GetFirewallStatus(port, forceFW),
			})
			return
		}
		if r.Method == http.MethodPost {
			var body struct {
				Enabled        bool     `json:"enabled"`
				Port           int      `json:"port"`
				TrustedProxies []string `json:"trusted_proxies,omitempty"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&body); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid JSON")
				return
			}
			if body.Port == 0 {
				body.Port = 9890
			}
			if err := config.ValidateLANPort(body.Port); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if body.Enabled {
				if err := s.StartLAN(body.Port); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
			} else {
				s.StopLAN()
			}
			s.mu.Lock()
			s.cfg.Network.LANEnabled = body.Enabled
			s.cfg.Network.LANPort = body.Port
			if body.TrustedProxies != nil {
				s.cfg.Network.TrustedProxies = body.TrustedProxies
			}
			s.auth.Update(s.cfg.Auth.Tokens, s.cfg.Network.TrustedProxies, s.cfg.Gateway.MaxConcurrentPerIP)
			err := s.saveConfigLocked()
			s.mu.Unlock()
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": body.Enabled, "port": body.Port})
			return
		}

	case "/api/v1/admin/network/firewall":
		cfg := s.config()
		defaultPort := cfg.Network.LANPort
		if defaultPort == 0 {
			defaultPort = 9890
		}
		if r.Method == http.MethodGet {
			port := defaultPort
			if qp := strings.TrimSpace(r.URL.Query().Get("port")); qp != "" {
				if p, err := strconv.Atoi(qp); err == nil && config.ValidateLANPort(p) == nil {
					port = p
				}
			}
			writeJSON(w, http.StatusOK, runtime.GetFirewallStatus(port, true))
			return
		}
		if r.Method == http.MethodPost {
			var body struct {
				Enabled bool `json:"enabled"`
				Port    int  `json:"port,omitempty"`
			}
			if r.Body != nil {
				if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
					writeErr(w, http.StatusBadRequest, "invalid JSON")
					return
				}
			}
			port := body.Port
			if port == 0 {
				port = defaultPort
			}
			if err := config.ValidateLANPort(port); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			st, err := runtime.ApplyFirewall(body.Enabled, port)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"error":    err.Error(),
					"code":     http.StatusBadRequest,
					"firewall": st,
				})
				return
			}
			writeJSON(w, http.StatusOK, st)
			return
		}
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return

	case "/api/v1/admin/service/start":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		if s.mgr == nil {
			writeErr(w, http.StatusBadRequest, "runtime manager unavailable")
			return
		}
		go func() {
			if err := s.mgr.Start(context.Background()); err != nil {
				s.logger.Printf("start local runtime failed: %v", err)
			}
		}()
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "accepted": true})
		return

	case "/api/v1/admin/service/stop":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		if s.mgr != nil {
			s.mgr.Stop()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return

	case "/api/v1/admin/params":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var args map[string]any
		_ = json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&args)
		res, err := (&inProcessMCPOps{srv: s}).SetParams(r.Context(), args)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
		return

	case "/api/v1/admin/reference":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var args map[string]any
		_ = json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&args)
		res, err := (&inProcessMCPOps{srv: s}).SetReference(r.Context(), args)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
		return

	case "/api/v1/admin/upstream":
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "use GET")
			return
		}
		st, err := upstream.CheckUpdate(r.Context(), s.config().AppRoot, "")
		if err != nil && st.Error == "" {
			st.Error = err.Error()
		}
		writeJSON(w, http.StatusOK, st)
		return

	case "/api/v1/admin/upstream/sync":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		res, err := upstream.SyncFromGit(r.Context(), s.config().AppRoot)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.mu.Lock()
		added := s.cfg.DiscoverUpstreamVoices(s.cfg.AppRoot)
		_ = s.saveConfigLocked()
		s.synth.UpdateConfig(s.cfg)
		if s.wb != nil {
			s.wb.UpdateConfig(s.cfg)
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"previous_commit": res.PreviousCommit,
			"new_commit":      res.NewCommit,
			"tag":             res.Tag,
			"copied_paths":    res.CopiedPaths,
			"changed":         res.Changed,
			"voices_added":    added,
		})
		return

	case "/api/v1/admin/voices/rescan":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		s.mu.Lock()
		added := s.cfg.DiscoverUpstreamVoices(s.cfg.AppRoot)
		_ = s.saveConfigLocked()
		s.synth.UpdateConfig(s.cfg)
		if s.wb != nil {
			s.wb.UpdateConfig(s.cfg)
		}
		voices := make([]string, 0, len(s.cfg.Voices))
		for k := range s.cfg.Voices {
			voices = append(voices, k)
		}
		s.mu.Unlock()
		sort.Strings(voices)
		writeJSON(w, http.StatusOK, map[string]any{"added": added, "voices": voices})
		return

	case "/api/v1/admin/runtime/install":
		if s.installer == nil {
			writeErr(w, http.StatusBadRequest, "runtime installer unavailable")
			return
		}
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, s.installer.Status())
			return
		}
		if r.Method == http.MethodPost {
			var opts api.InstallOptions
			if r.Body != nil {
				if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&opts); err != nil && !errors.Is(err, io.EOF) {
					writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
					return
				}
			}
			err := s.installer.StartDownloadWithOptions(opts, func() {
				s.mu.Lock()
				s.cfg.ResolvePaths(s.cfg.AppRoot)
				s.cfg.DiscoverUpstreamVoices(s.cfg.AppRoot)
				_ = s.saveConfigLocked()
				s.synth.UpdateConfig(s.cfg)
				if s.wb != nil {
					s.wb.UpdateConfig(s.cfg)
				}
				s.mu.Unlock()
			})
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusAccepted, s.installer.Status())
			return
		}

	case "/api/v1/admin/runtime/install/cancel":
		if r.Method == http.MethodPost && s.installer != nil {
			s.installer.Cancel()
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}

	case "/api/v1/admin/runtime/attach":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		cand := strings.TrimSpace(body.Path)
		if cand == "" {
			writeErr(w, http.StatusBadRequest, "请提供目录路径")
			return
		}
		// Automatically accept either Siyin root (containing `app/models`) or `app/` itself.
		if _, err := os.Stat(filepath.Join(cand, "app", "models")); err == nil {
			cand = filepath.Join(cand, "app")
		}
		if _, err := os.Stat(filepath.Join(cand, "models")); err != nil {
			writeErr(w, http.StatusBadRequest, "所选目录未找到 models/ 文件夹，请选择原版祀音根目录或其 app 子目录")
			return
		}
		s.mu.Lock()
		s.cfg.ResolvePaths(cand)
		s.cfg.DiscoverUpstreamVoices(cand)
		_ = s.saveConfigLocked()
		s.synth.UpdateConfig(s.cfg)
		if s.wb != nil {
			s.wb.UpdateConfig(s.cfg)
		}
		if s.mgr != nil {
			s.mgr.UpdateConfig(s.cfg)
		}
		s.mu.Unlock()
		var st any
		if s.installer != nil {
			st = s.installer.Status()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "app_root": cand, "install": st})
		return
	}
	if strings.HasPrefix(path, "/api/v1/admin/tokens/") && r.Method == http.MethodDelete {
		id := strings.TrimPrefix(path, "/api/v1/admin/tokens/")
		if id != "" && !strings.Contains(id, "/") {
			s.revokeTokenByID(w, id)
			return
		}
	}
	writeErr(w, http.StatusNotFound, "unknown admin endpoint")
}

func (s *Server) revokeTokenByID(w http.ResponseWriter, id string) {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	activeAdmins := 0
	for _, t := range s.cfg.Auth.Tokens {
		if t.Role == config.RoleAdmin && !t.Revoked && t.ID != id {
			activeAdmins++
		}
	}
	found := false
	for i := range s.cfg.Auth.Tokens {
		if s.cfg.Auth.Tokens[i].ID == id {
			if s.cfg.Auth.Tokens[i].Role == config.RoleAdmin && activeAdmins == 0 {
				s.mu.Unlock()
				writeErr(w, http.StatusBadRequest, "不能吊销最后一个管理员 Token")
				return
			}
			s.cfg.Auth.Tokens[i].Revoked = true
			found = true
			break
		}
	}
	if !found {
		s.mu.Unlock()
		writeErr(w, http.StatusNotFound, "token not found")
		return
	}
	s.auth.Update(s.cfg.Auth.Tokens, s.cfg.Network.TrustedProxies, s.cfg.Gateway.MaxConcurrentPerIP)
	err := s.saveConfigLocked()
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// inProcessMCPOps executes MCP tools directly against the running gateway Server.
type inProcessMCPOps struct {
	srv *Server
}

func (o *inProcessMCPOps) Status(ctx context.Context) (any, error) {
	cfg := o.srv.config()
	eng, err := o.srv.synth.Backend().Health(ctx)
	if err != nil {
		eng = tts.EngineHealth{OK: false, Error: err.Error()}
	}
	var gpu *runtime.GPUInfo
	if o.srv.mgr != nil {
		gpu = o.srv.mgr.QueryGPU()
	}
	return map[string]any{
		"ok":              eng.OK,
		"voice":           eng.Voice,
		"default_voice":   cfg.DefaultVoice,
		"queue":           eng.Queue,
		"reloading":       eng.Reloading,
		"sidecar":         eng.Sidecar,
		"gpu":             gpu,
		"active_requests": o.srv.auth.ActiveSnapshot(),
		"stats":           o.srv.synth.Stats().Snapshot(),
	}, nil
}

func (o *inProcessMCPOps) ListVoices(ctx context.Context) (any, error) {
	cfg := o.srv.config()
	var list []map[string]any
	for name, m := range cfg.Voices {
		list = append(list, map[string]any{
			"name":           name,
			"text_lang":      m.TextLang,
			"prompt_lang":    m.PromptLang,
			"speed_factor":   m.SpeedFactor,
			"sample_steps":   m.SampleSteps,
			"ref_audio_path": m.RefAudioPath,
			"prompt_text":    m.PromptText,
			"has_reference":  m.RefAudioPath != "",
		})
	}
	return map[string]any{
		"default":      cfg.DefaultVoice,
		"tts_defaults": cfg.TTSDefaults,
		"voices":       list,
	}, nil
}

func (o *inProcessMCPOps) Speak(ctx context.Context, args map[string]any) (any, error) {
	text := strings.TrimSpace(asString(args["text"]))
	if text == "" {
		return nil, errors.New(`missing required parameter "text"`)
	}
	cfg := o.srv.config()
	voice, err := o.srv.resolveVoice(cfg, asString(args["voice"]), true)
	if err != nil {
		return nil, err
	}
	speed := cfg.DefaultSpeed(voice)
	if v, ok := asFloat(args["speed_factor"]); ok {
		speed = v
	}
	lang, err := tts.ValidateLanguage(asString(args["text_lang"]))
	if err != nil {
		return nil, err
	}
	format := strings.ToLower(strings.TrimSpace(asString(args["format"])))
	if format == "" {
		format = "wav"
	}
	if _, ok := audio.SupportedFormats[format]; !ok || format == "pcm" {
		return nil, fmt.Errorf("unsupported format %q (allowed: wav, mp3, opus, ogg, flac, m4a)", format)
	}
	var rb [6]byte
	_, _ = rand.Read(rb[:])
	audioID := hex.EncodeToString(rb[:])
	outPath := strings.TrimSpace(asString(args["out_path"]))
	if outPath == "" {
		outDir := filepath.Join(cfg.DataDir(), "mcp")
		_ = os.MkdirAll(outDir, 0o755)
		outPath = filepath.Join(outDir, fmt.Sprintf("mcp_%s_%s.%s", time.Now().Format("20060102_150405"), audioID[:8], format))
	}
	if _, err := os.Stat(outPath); err == nil {
		return nil, errors.New("output already exists; choose a new out_path")
	}

	pp := asBoolPtr(args["postprocess"])
	if pp == nil && audio.FindFFmpeg(cfg) == "" {
		f := false
		pp = &f
	}
	start := time.Now()
	pcm, _, err := o.srv.synth.Synthesize(ctx, tts.SynthRequest{
		Text: text, Voice: voice, Speed: speed, SampleRate: 24000, TextLang: lang, Postprocess: pp, SkipPostprocess: true,
	})
	if err != nil {
		return nil, err
	}
	encoded, mime, meta, err := audio.PolishAndTranscodePCM(ctx, pcm, 24000, format, cfg, voice, pp)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(outPath, encoded, 0o644); err != nil {
		return nil, err
	}
	o.srv.putMCPAudio(audioID, encoded, mime, filepath.Base(outPath))
	dur := float64(len(pcm)) / 2.0 / 24000.0
	resMap := map[string]any{
		"ok":           true,
		"path":         outPath,
		"audio_url":    "/api/v1/mcp/audio/" + audioID,
		"format":       format,
		"mime_type":    mime,
		"voice":        voice,
		"speed_factor": speed,
		"sample_rate":  24000,
		"duration_s":   dur,
		"total_ms":     time.Since(start).Milliseconds(),
		"bytes":        len(encoded),
		"postprocess":  meta,
	}
	if ret := asBoolPtr(args["return_audio"]); ret != nil && *ret {
		return mcp.RichResult{
			Text:          resMap,
			AudioBase64:   base64.StdEncoding.EncodeToString(encoded),
			AudioMimeType: mime,
		}, nil
	}
	return resMap, nil
}

func (s *Server) putMCPAudio(id string, data []byte, mime, filename string) {
	s.mcpAudioMu.Lock()
	defer s.mcpAudioMu.Unlock()
	if s.mcpAudios == nil {
		s.mcpAudios = make(map[string]mcpAudioItem)
	}
	now := time.Now()
	// Prune expired entries (>15m) and enforce bounded ring size (32 items).
	var kept []string
	for _, k := range s.mcpAudioOrd {
		if it, ok := s.mcpAudios[k]; ok && now.Sub(it.createdAt) <= 15*time.Minute {
			kept = append(kept, k)
		} else {
			delete(s.mcpAudios, k)
		}
	}
	for len(kept) >= 32 {
		delete(s.mcpAudios, kept[0])
		kept = kept[1:]
	}
	cp := append([]byte(nil), data...)
	s.mcpAudios[id] = mcpAudioItem{data: cp, mime: mime, filename: filename, createdAt: now}
	s.mcpAudioOrd = append(kept, id)
}

func (s *Server) handleMCPAudioDownload(w http.ResponseWriter, r *http.Request, id string) {
	id = strings.TrimSpace(id)
	s.mcpAudioMu.Lock()
	it, ok := s.mcpAudios[id]
	if ok && time.Since(it.createdAt) > 15*time.Minute {
		delete(s.mcpAudios, id)
		ok = false
	}
	s.mcpAudioMu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, "mcp audio artifact not found or expired")
		return
	}
	setCORS(w)
	w.Header().Set("Content-Type", it.mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(it.data)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, it.filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(it.data)
}

func (o *inProcessMCPOps) SetParams(ctx context.Context, args map[string]any) (any, error) {
	o.srv.mu.Lock()
	defer o.srv.mu.Unlock()
	changed := map[string]any{}
	if v, ok := asFloat(args["speed_factor"]); ok {
		if v < 0.1 || v > 4.0 {
			return nil, errors.New("speed_factor out of range 0.1..4.0")
		}
		o.srv.cfg.TTSDefaults.SpeedFactor = v
		for k, meta := range o.srv.cfg.Voices {
			meta.SpeedFactor = v
			o.srv.cfg.Voices[k] = meta
		}
		changed["speed_factor"] = v
	}
	if v, ok := asInt(args["sample_steps"]); ok {
		if v < 1 || v > 48 {
			return nil, errors.New("sample_steps out of range 1..48")
		}
		o.srv.cfg.TTSDefaults.SampleSteps = v
		for k, meta := range o.srv.cfg.Voices {
			meta.SampleSteps = v
			o.srv.cfg.Voices[k] = meta
		}
		changed["sample_steps"] = v
	}
	if v := strings.TrimSpace(asString(args["default_voice"])); v != "" {
		if _, ok := o.srv.cfg.Voices[v]; !ok {
			return nil, fmt.Errorf("unknown voice: %s", v)
		}
		o.srv.cfg.DefaultVoice = v
		changed["default_voice"] = v
	}
	if v, ok := asInt(args["segment_pause_ms"]); ok {
		if v < 0 || v > 5000 {
			return nil, errors.New("segment_pause_ms out of range 0..5000")
		}
		o.srv.cfg.Audio.SegmentPauseMs = v
		changed["segment_pause_ms"] = v
	}
	if len(changed) == 0 {
		return nil, errors.New("no recognised parameters to set")
	}
	if err := o.srv.saveConfigLocked(); err != nil {
		return nil, err
	}
	o.srv.synth.UpdateConfig(o.srv.cfg)
	if o.srv.wb != nil {
		o.srv.wb.UpdateConfig(o.srv.cfg)
	}
	return map[string]any{"ok": true, "changed": changed, "hot_reloaded": true}, nil
}

func (o *inProcessMCPOps) SetReference(ctx context.Context, args map[string]any) (any, error) {
	voice := strings.TrimSpace(asString(args["voice"]))
	ref := strings.TrimSpace(asString(args["ref_audio_path"]))
	prompt := strings.TrimSpace(asString(args["prompt_text"]))
	if voice == "" || ref == "" || prompt == "" {
		return nil, errors.New("voice, ref_audio_path and prompt_text are required")
	}
	o.srv.mu.Lock()
	defer o.srv.mu.Unlock()
	meta, ok := o.srv.cfg.Voices[voice]
	if !ok {
		return nil, fmt.Errorf("unknown voice: %s", voice)
	}
	meta.RefAudioPath = ref
	meta.PromptText = prompt
	o.srv.cfg.Voices[voice] = meta
	if err := o.srv.saveConfigLocked(); err != nil {
		return nil, err
	}
	o.srv.synth.UpdateConfig(o.srv.cfg)
	_, statErr := os.Stat(ref)
	return map[string]any{"ok": true, "voice": voice, "ref_exists": statErr == nil}, nil
}

func (o *inProcessMCPOps) SwitchVoice(ctx context.Context, args map[string]any) (any, error) {
	name := strings.TrimSpace(asString(args["name"]))
	if name == "" {
		return nil, errors.New(`missing required parameter "name"`)
	}
	unlock, err := tts.AcquireGPULock(ctx, "")
	if err != nil {
		return nil, err
	}
	defer unlock()
	start := time.Now()
	res, err := o.srv.synth.Backend().ReloadVoice(ctx, name)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"ok":        true,
		"requested": name,
		"elapsed_s": time.Since(start).Seconds(),
		"engine":    res,
	}, nil
}

func (o *inProcessMCPOps) Warmup(ctx context.Context, args map[string]any) (any, error) {
	cfg := o.srv.config()
	text := strings.TrimSpace(asString(args["text"]))
	if text == "" {
		text = cfg.Audio.WarmupText
	}
	if text == "" {
		text = "你好。"
	}
	f := false
	start := time.Now()
	pcm, _, err := o.srv.synth.Synthesize(ctx, tts.SynthRequest{
		Text: text, Voice: cfg.DefaultVoice, SampleRate: 24000, Postprocess: &f,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"ok":            len(pcm) > 0,
		"text":          text,
		"elapsed_s":     time.Since(start).Seconds(),
		"audio_seconds": float64(len(pcm)) / 2.0 / 24000.0,
	}, nil
}

// Type-coercion helpers for flexible JSON + query inputs.
func asString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		return int(x), true
	case int:
		return x, true
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(x))
		return i, err == nil
	default:
		return 0, false
	}
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case string:
		s := strings.TrimSpace(x)
		if b, err := strconv.ParseBool(s); err == nil {
			return b
		}
		if n, err := strconv.Atoi(s); err == nil {
			return n != 0
		}
		return false
	default:
		return false
	}
}

func asBoolPtr(v any) *bool {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case bool:
		return &x
	case string:
		if b, err := strconv.ParseBool(strings.TrimSpace(x)); err == nil {
			return &b
		}
	}
	return nil
}
