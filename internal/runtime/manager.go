package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/api"
	"github.com/Arutoria2024/Siyin-Next/internal/audio"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
)

// GPUInfo is an alias to the shared zero-dependency DTO.
type GPUInfo = api.GPUInfo

// HostMetrics captures recent GPU/system telemetry.
type HostMetrics struct {
	GPU     *GPUInfo `json:"gpu,omitempty"`
	OS      string   `json:"os"`
	Arch    string   `json:"arch"`
	NumCPU  int      `json:"num_cpu"`
	Time    int64    `json:"ts"`
}

// Manager supervises the local inference processes (text_sidecar + gsv_server)
// safely by PID ownership—never killing unrelated processes by image name.
type Manager struct {
	mu             sync.Mutex
	cfg            *config.Config
	children       map[string]*exec.Cmd
	starting       bool
	resolvedDevice string
	gpuCache       *GPUInfo
	gpuCached      time.Time
	http           *http.Client
}

var (
	nvidiaGPUProbeFn = func() bool { return probeNvidiaSMI() != nil }
	vulkanGPUProbeFn = probeVulkanHardwareGPU
	currentGOOS      = func() string { return goruntime.GOOS }
	currentGOARCH    = func() string { return goruntime.GOARCH }
)

// ResolveDevice selects the actual gsv_server --device backend for a requested
// setting ("auto", "cpu", "vulkan", "cuda", "metal", or indexed forms).
// Explicit non-auto requests are always honored; "" / "auto" probes GPU hardware
// cleanly and falls back to "cpu" when no GPU is detected.
func ResolveDevice(requested string) string {
	req := strings.ToLower(strings.TrimSpace(requested))
	if req != "" && req != "auto" {
		return req
	}
	switch currentGOOS() {
	case "darwin":
		if currentGOARCH() == "arm64" {
			return "metal"
		}
		return "cpu"
	case "windows":
		if nvidiaGPUProbeFn() || vulkanGPUProbeFn() {
			return "vulkan"
		}
		return "cpu"
	default: // linux and other unix hosts
		if nvidiaGPUProbeFn() {
			return "cuda"
		}
		if vulkanGPUProbeFn() {
			return "vulkan"
		}
		return "cpu"
	}
}

func probeVulkanHardwareGPU() bool {
	bin, err := exec.LookPath("vulkaninfo")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--summary")
	configureHidden(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return false
	}
	out := strings.ToUpper(string(raw))
	return strings.Contains(out, "PHYSICAL_DEVICE_TYPE_DISCRETE_GPU") ||
		strings.Contains(out, "PHYSICAL_DEVICE_TYPE_INTEGRATED_GPU")
}

func parseListDevicesOutput(raw string) (string, bool) {
	if !strings.Contains(raw, "ggml devices") && !strings.Contains(raw, "CPU") {
		return "", false
	}
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		hasGPUCol := false
		for _, f := range fields {
			if f == "GPU" {
				hasGPUCol = true
				break
			}
		}
		if !hasGPUCol {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "llvmpipe") || strings.Contains(low, "lavapipe") ||
			strings.Contains(low, "swiftshader") || strings.Contains(low, "microsoft basic render") {
			continue
		}
		switch {
		case strings.Contains(low, "cuda"):
			return "cuda", true
		case strings.Contains(low, "vulkan"):
			return "vulkan", true
		case strings.Contains(low, "metal"):
			return "metal", true
		}
	}
	return "cpu", true
}

func probeEngineBinaryDevice(engineBin string) (string, bool) {
	if engineBin == "" {
		return "", false
	}
	if _, err := os.Stat(engineBin); err != nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, engineBin, "--list-devices")
	configureHidden(cmd)
	raw, err := cmd.CombinedOutput()
	if err != nil && len(raw) == 0 {
		return "", false
	}
	return parseListDevicesOutput(string(raw))
}

// ResolveEngineDevice resolves the effective gsv_server device for this Manager,
// preferring explicit config, then probing `gsv_server --list-devices` when the
// binary is installed, and falling back to ResolveDevice().
func (m *Manager) ResolveEngineDevice() string {
	m.mu.Lock()
	cfg := m.cfg
	m.mu.Unlock()
	if cfg == nil {
		return ResolveDevice("auto")
	}
	req := strings.ToLower(strings.TrimSpace(cfg.Engine.Device))
	if req != "" && req != "auto" {
		return req
	}
	engineBin, _, _, _ := m.resolvePaths(cfg)
	if dev, ok := probeEngineBinaryDevice(engineBin); ok {
		return dev
	}
	return ResolveDevice(req)
}

// ResolvedDevice returns the last resolved device used by Start, or resolves on demand.
func (m *Manager) ResolvedDevice() string {
	m.mu.Lock()
	d := m.resolvedDevice
	m.mu.Unlock()
	if d != "" {
		return d
	}
	return m.ResolveEngineDevice()
}

// NewManager creates a local inference process supervisor.
func NewManager(cfg *config.Config) *Manager {
	return &Manager{
		cfg:      cfg,
		children: make(map[string]*exec.Cmd),
		http:     &http.Client{Timeout: 3 * time.Second},
	}
}

// UpdateConfig refreshes paths/ports without disturbing running children.
func (m *Manager) UpdateConfig(cfg *config.Config) {
	m.mu.Lock()
	m.cfg = cfg
	m.mu.Unlock()
}

// Starting reports whether a startup sequence is in flight.
func (m *Manager) Starting() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.starting
}

func (m *Manager) resolvePaths(cfg *config.Config) (engineBin, modelsDir, sidecarScript, pythonBin string) {
	root := cfg.AppRoot
	engName := "gsv_server"
	pyName := "python3"
	if goruntime.GOOS == "windows" {
		engName = "gsv_server.exe"
		pyName = "pythonw.exe"
	}

	engineBin = cfg.Paths.EngineBin
	if engineBin == "" {
		engineBin = filepath.Join(root, "engine", engName)
	}
	modelsDir = cfg.Paths.ModelsDir
	if modelsDir == "" {
		modelsDir = filepath.Join(root, "models")
	}
	sidecarDir := cfg.Paths.SidecarDir
	if sidecarDir == "" {
		// Support <root>/sidecar, <root>/frontend, <exeDir>/sidecar, <exeDir>/../sidecar,
		// and <cwd>/sidecar (for `go run ./cmd/siyin` when --app-root points elsewhere).
		if found := config.LocateSidecarDir(root); found != "" {
			sidecarScript = filepath.Join(found, "text_sidecar.py")
		} else if cwd, err := os.Getwd(); err == nil {
			cand := filepath.Join(cwd, "sidecar", "text_sidecar.py")
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				sidecarScript = cand
			} else {
				sidecarScript = filepath.Join(root, "sidecar", "text_sidecar.py")
			}
		} else {
			sidecarScript = filepath.Join(root, "sidecar", "text_sidecar.py")
		}
	} else {
		sidecarScript = filepath.Join(sidecarDir, "text_sidecar.py")
	}
	pythonBin = cfg.Paths.PythonBin
	if pythonBin == "" {
		cand := filepath.Join(root, "python", pyName)
		if _, err := os.Stat(cand); err == nil {
			pythonBin = cand
		} else if goruntime.GOOS == "windows" {
			if p, err := exec.LookPath("python.exe"); err == nil {
				pythonBin = p
			}
		} else if p, err := exec.LookPath("python3"); err == nil {
			pythonBin = p
		}
	}
	return
}

func (m *Manager) childEnv(cfg *config.Config, modelsDir, resolvedDevice string) []string {
	env := os.Environ()
	add := map[string]string{
		"GGML_VK_DISABLE_COOPMAT2": "1",
		"PYTHONIOENCODING":         "utf-8",
		"GSV_G2PW_MODEL":           filepath.Join(modelsDir, "frontend", "g2pw"),
		"GSV_BERT_DIR":             filepath.Join(modelsDir, "frontend", "bert_tokenizer"),
		"GSV_FAST_LANGDETECT":      filepath.Join(modelsDir, "frontend", "fast_langdetect"),
		"NLTK_DATA":                filepath.Join(modelsDir, "nltk_data"),
	}
	if resolvedDevice == "cpu" {
		threads := cfg.Engine.Threads
		if threads <= 0 {
			threads = goruntime.NumCPU()
		}
		if threads > 0 {
			ts := strconv.Itoa(threads)
			add["OMP_NUM_THREADS"] = ts
			add["GGML_NUM_THREADS"] = ts
		}
	}
	for k, v := range add {
		env = append(env, k+"="+v)
	}
	return env
}

func portOpen(host string, port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), 400*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func (m *Manager) waitHealth(ctx context.Context, url string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return false
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := m.http.Do(req)
		if err == nil {
			var body map[string]any
			_ = json.NewDecoder(resp.Body).Decode(&body)
			resp.Body.Close()
			if ok, _ := body["ok"].(bool); ok {
				return true
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(150 * time.Millisecond):
		}
	}
	return false
}

// Start launches text_sidecar -> gsv_server -> default voice weights in sequence.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	if m.starting {
		m.mu.Unlock()
		return nil
	}
	m.starting = true
	cfg := m.cfg
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.starting = false
		m.mu.Unlock()
	}()

	engineBin, modelsDir, sidecarScript, pythonBin := m.resolvePaths(cfg)
	resolvedDevice := m.ResolveEngineDevice()
	m.mu.Lock()
	m.resolvedDevice = resolvedDevice
	m.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[runtime] 推理设备: configured=%s -> resolved=%s (threads=%d)\n",
		config.NormalizeDevice(cfg.Engine.Device), resolvedDevice, cfg.Engine.Threads)

	logDir := filepath.Join(cfg.DataDir(), "logs")
	_ = os.MkdirAll(logDir, 0o755)
	env := m.childEnv(cfg, modelsDir, resolvedDevice)

	sidecarTimeout := 45 * time.Second
	engineTimeout := 90 * time.Second
	voiceLoadTimeout := 240 * time.Second
	if resolvedDevice == "cpu" {
		sidecarTimeout = 90 * time.Second
		engineTimeout = 180 * time.Second
		voiceLoadTimeout = 300 * time.Second
	}

	// 1. Start text_sidecar if port is free.
	if !portOpen(cfg.Engine.SidecarHost, cfg.Engine.SidecarPort) {
		if pythonBin == "" {
			return fmt.Errorf("未找到 Python 运行时，无法启动 text_sidecar")
		}
		if _, err := os.Stat(sidecarScript); err != nil {
			return fmt.Errorf("未找到文本前端脚本 %s: %w", sidecarScript, err)
		}
		args := []string{
			sidecarScript,
			"--host", cfg.Engine.SidecarHost,
			"--port", strconv.Itoa(cfg.Engine.SidecarPort),
			"--parent-pid", strconv.Itoa(os.Getpid()),
		}
		if err := m.spawn("sidecar", pythonBin, args, cfg.AppRoot, env, filepath.Join(logDir, "sidecar.log")); err != nil {
			return fmt.Errorf("start sidecar: %w", err)
		}
		sidecarURL := fmt.Sprintf("http://%s:%d/health", cfg.Engine.SidecarHost, cfg.Engine.SidecarPort)
		if !m.waitHealth(ctx, sidecarURL, sidecarTimeout) {
			return fmt.Errorf("text_sidecar 启动超时 (%s)", sidecarURL)
		}
	}

	// 2. Start gsv_server engine if port is free.
	if !portOpen(cfg.Engine.Host, cfg.Engine.Port) {
		if _, err := os.Stat(engineBin); err != nil {
			return fmt.Errorf("未找到推理引擎 %s（请参考 docs/MODEL_AND_RUNTIME.md 准备模型与引擎）", engineBin)
		}
		args := []string{
			"--models", modelsDir,
			"--device", resolvedDevice,
			"--port", strconv.Itoa(cfg.Engine.Port),
			"--sidecar", fmt.Sprintf("%s:%d", cfg.Engine.SidecarHost, cfg.Engine.SidecarPort),
			"--allow-path", cfg.AppRoot,
		}
		if cfg.Engine.Threads > 0 {
			args = append(args, "--threads", strconv.Itoa(cfg.Engine.Threads))
		}
		if err := m.spawn("engine", engineBin, args, cfg.AppRoot, env, filepath.Join(logDir, "engine.log")); err != nil {
			return fmt.Errorf("start engine: %w", err)
		}
		engineURL := fmt.Sprintf("http://%s:%d/health", cfg.Engine.Host, cfg.Engine.Port)
		if !m.waitHealth(ctx, engineURL, engineTimeout) {
			return fmt.Errorf("gsv_server 启动超时 (%s, device=%s)", engineURL, resolvedDevice)
		}
	}

	// 3. Ensure default voice ("si") is loaded.
	voice := cfg.DefaultVoice
	if voice == "" {
		voice = "si"
	}
	loadClient := &http.Client{Timeout: voiceLoadTimeout}
	healthURL := fmt.Sprintf("http://%s:%d/health", cfg.Engine.Host, cfg.Engine.Port)
	if resp, err := m.http.Get(healthURL); err == nil {
		var h map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&h)
		resp.Body.Close()
		if cur, _ := h["voice"].(string); cur != voice {
			setURL := fmt.Sprintf("http://%s:%d/set_gpt_weights?weights_path=%s", cfg.Engine.Host, cfg.Engine.Port, voice)
			if r2, err := loadClient.Get(setURL); err == nil {
				r2.Body.Close()
			}
		}
	}
	return nil
}

func (m *Manager) spawn(name, bin string, args []string, cwd string, env []string, logPath string) error {
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	configureChild(cmd)
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return err
	}
	m.mu.Lock()
	m.children[name] = cmd
	m.mu.Unlock()

	go func() {
		_ = cmd.Wait()
		_ = logFile.Close()
		m.mu.Lock()
		if m.children[name] == cmd {
			delete(m.children, name)
		}
		m.mu.Unlock()
	}()
	return nil
}

// Stop terminates ONLY child processes spawned by this Manager instance.
func (m *Manager) Stop() {
	m.mu.Lock()
	procs := make([]*exec.Cmd, 0, len(m.children))
	for k, cmd := range m.children {
		procs = append(procs, cmd)
		delete(m.children, k)
	}
	m.mu.Unlock()

	for _, cmd := range procs {
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}

// HasManagedChildren reports whether this manager currently supervises live child processes.
func (m *Manager) HasManagedChildren() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.children) > 0
}

// QueryGPU returns cached NVIDIA telemetry when nvidia-smi is available, or nil otherwise.
func (m *Manager) QueryGPU() *GPUInfo {
	m.mu.Lock()
	if time.Since(m.gpuCached) < 2*time.Second {
		cached := m.gpuCache
		m.mu.Unlock()
		return cached
	}
	m.mu.Unlock()

	info := probeNvidiaSMI()

	m.mu.Lock()
	m.gpuCache = info
	m.gpuCached = time.Now()
	m.mu.Unlock()
	return info
}

// Metrics returns host + optional GPU telemetry.
func (m *Manager) Metrics() HostMetrics {
	return HostMetrics{
		GPU:    m.QueryGPU(),
		OS:     goruntime.GOOS,
		Arch:   goruntime.GOARCH,
		NumCPU: goruntime.NumCPU(),
		Time:   time.Now().Unix(),
	}
}

func probeNvidiaSMI() *GPUInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nvidia-smi",
		"--query-gpu=name,memory.used,memory.total,utilization.gpu,temperature.gpu",
		"--format=csv,noheader,nounits")
	configureHidden(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	line := strings.Split(strings.TrimSpace(string(raw)), "\n")[0]
	parts := strings.Split(line, ",")
	if len(parts) < 5 {
		return nil
	}
	used, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	total, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	util, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
	temp, _ := strconv.ParseFloat(strings.TrimSpace(parts[4]), 64)
	return &GPUInfo{
		Name:        strings.TrimSpace(parts[0]),
		VRAMUsedMB:  int(used),
		VRAMTotalMB: int(total),
		UtilPct:     int(util),
		TempC:       int(temp),
	}
}

// DiagnosticItem reports one environment check for `siyin doctor`.
type DiagnosticItem struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Doctor checks runtime binaries, models, sidecar, FFmpeg, and GPU availability.
func (m *Manager) Doctor() []DiagnosticItem {
	m.mu.Lock()
	cfg := m.cfg
	m.mu.Unlock()

	engineBin, modelsDir, sidecarScript, pythonBin := m.resolvePaths(cfg)
	checkFile := func(name, p string) DiagnosticItem {
		if p == "" {
			return DiagnosticItem{Name: name, OK: false, Detail: "未配置或未在 PATH 中找到"}
		}
		if _, err := os.Stat(p); err != nil {
			return DiagnosticItem{Name: name, OK: false, Detail: "缺失: " + p}
		}
		return DiagnosticItem{Name: name, OK: true, Detail: p}
	}

	items := []DiagnosticItem{
		checkFile("推理引擎 (gsv_server)", engineBin),
		checkFile("模型目录 (models)", modelsDir),
		checkFile("文本前端 (text_sidecar.py)", sidecarScript),
		checkFile("Python 运行时", pythonBin),
	}
	if ff := audio.FindFFmpeg(cfg); ff != "" {
		items = append(items, DiagnosticItem{Name: "FFmpeg", OK: true, Detail: ff})
	} else if cfg.Paths.FFmpegBin != "" {
		items = append(items, checkFile("FFmpeg", cfg.Paths.FFmpegBin))
	} else {
		items = append(items, DiagnosticItem{Name: "FFmpeg", OK: false, Detail: "未找到（WAV/PCM 可用，但 MP3/Opus 导出与后处理不可用）"})
	}
	reqDev := config.NormalizeDevice(cfg.Engine.Device)
	resolvedDev := m.ResolveEngineDevice()
	devDetail := fmt.Sprintf("配置: %s -> 实际后端: %s (CPU 核心: %d)", reqDev, resolvedDev, goruntime.NumCPU())
	if cfg.Engine.Threads > 0 {
		devDetail += fmt.Sprintf("，线程限制: %d", cfg.Engine.Threads)
	}
	items = append(items, DiagnosticItem{
		Name:   "推理设备 (Device)",
		OK:     true,
		Detail: devDetail,
	})
	if gpu := m.QueryGPU(); gpu != nil {
		items = append(items, DiagnosticItem{
			Name:   "GPU (NVIDIA)",
			OK:     true,
			Detail: fmt.Sprintf("%s (%d/%d MB, %d°C)", gpu.Name, gpu.VRAMUsedMB, gpu.VRAMTotalMB, gpu.TempC),
		})
	} else {
		items = append(items, DiagnosticItem{
			Name:   "GPU 监控",
			OK:     true,
			Detail: fmt.Sprintf("未检测到 nvidia-smi（%s/%s 当前将使用 %s 后端）", goruntime.GOOS, goruntime.GOARCH, resolvedDev),
		})
	}
	return items
}
