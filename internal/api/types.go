package api

// GPUInfo captures optional GPU telemetry (NVIDIA via nvidia-smi; nil on unsupported hosts).
type GPUInfo struct {
	Name        string `json:"gpu,omitempty"`
	UtilPct     int    `json:"gpu_util_pct"`
	VRAMUsedMB  int    `json:"vram_used_mb"`
	VRAMTotalMB int    `json:"vram_total_mb"`
	TempC       int    `json:"gpu_temp_c"`
}

// TaskSummary is returned in list views WITHOUT loading 500k-char full text.
type TaskSummary struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Voice        string  `json:"voice"`
	Speed        float64 `json:"speed"`
	SampleRate   int     `json:"sr"`
	TextLang     string  `json:"text_lang"`
	State        string  `json:"state"`
	Done         int     `json:"done"`
	Total        int     `json:"total"`
	Created      float64 `json:"created"`
	Error        string  `json:"error"`
	FirstMs      float64 `json:"first_ms"`
	TotalMs      float64 `json:"total_ms"`
	PostMs       float64 `json:"post_ms"`
	Duration     float64 `json:"duration"`
	Postprocess  bool    `json:"postprocess"`
	RawAvailable bool    `json:"raw_available"`
	SourceType   string  `json:"source_type"`
}

// TaskDetail extends TaskSummary with full text.
type TaskDetail struct {
	TaskSummary
	Text              string `json:"text"`
	PostprocessConfig string `json:"postprocess_config,omitempty"`
}

// SubmitRequest defines parameters for queuing a workbench synthesis task.
type SubmitRequest struct {
	Text        string  `json:"text"`
	Title       string  `json:"title,omitempty"`
	Filename    string  `json:"filename,omitempty"`
	Voice       string  `json:"voice,omitempty"`
	Speed       float64 `json:"speed,omitempty"`
	SampleRate  int     `json:"sr,omitempty"`
	TextLang    string  `json:"text_lang,omitempty"`
	Postprocess *bool   `json:"postprocess,omitempty"`
	BreathGuard *bool   `json:"breath_guard,omitempty"`
	EQ          *bool   `json:"eq,omitempty"`
}

// LoadPoint is one time-series sample for the monitoring chart.
type LoadPoint struct {
	TS     int64 `json:"ts"`
	GPU    *int  `json:"gpu,omitempty"`
	TempC  *int  `json:"temp_c,omitempty"`
	VRAMMB *int  `json:"vram_mb,omitempty"`
}

// UpstreamStatus reports version comparison with upstream Arutoria2024/Siyin.
type UpstreamStatus struct {
	Repo          string `json:"repo"`
	CurrentTag    string `json:"current_tag"`
	LatestTag     string `json:"latest_tag"`
	CurrentCommit string `json:"current_commit"`
	LatestCommit  string `json:"latest_commit"`
	CommitMessage string `json:"commit_message,omitempty"`
	HasUpdate     bool   `json:"has_update"`
	ReleaseURL    string `json:"release_url,omitempty"`
	CheckedAt     int64  `json:"checked_at"`
	Error         string `json:"error,omitempty"`
}

// UpstreamSyncResult summarizes an applied upstream sync.
type UpstreamSyncResult struct {
	PreviousCommit string   `json:"previous_commit"`
	NewCommit      string   `json:"new_commit"`
	Tag            string   `json:"tag"`
	CopiedPaths    []string `json:"copied_paths"`
	Changed        bool     `json:"changed"`
	VoicesAdded    int      `json:"voices_added"`
}

// InstallProgress tracks one-click download & extraction of upstream Siyin runtime/models.
type InstallProgress struct {
	Ready           bool     `json:"ready"`
	Active          bool     `json:"active"`
	Phase           string   `json:"phase"` // idle / querying / downloading / verifying / extracting / done / error
	ReleaseTag      string   `json:"release_tag,omitempty"`
	CurrentFile     string   `json:"current_file,omitempty"`
	DownloadedBytes int64    `json:"downloaded_bytes"`
	TotalBytes      int64    `json:"total_bytes"`
	Percent         float64  `json:"percent"`
	SpeedMBps       float64  `json:"speed_mbps"`
	Missing         []string `json:"missing,omitempty"`
	Message         string   `json:"message,omitempty"`
	Error           string   `json:"error,omitempty"`
}

// LocalIPInfo describes a non-loopback IPv4 interface on the host (for LAN Bot setup).
type LocalIPInfo struct {
	Interface string `json:"interface"`
	Address   string `json:"address"`
}

// FirewallStatus describes the host OS firewall rule state for the LAN gateway port.
type FirewallStatus struct {
	State    string `json:"state"`               // allowed / disabled / missing / unknown / unsupported
	Enabled  bool   `json:"enabled"`             // true when rule exists, is enabled, and allows LocalSubnet TCP on Port
	Port     int    `json:"port"`                // LAN port evaluated
	RuleName string `json:"rule_name,omitempty"` // e.g. SiYinNext-LAN-<hash>
	Command  string `json:"command,omitempty"`   // copyable admin PowerShell command
	Message  string `json:"message,omitempty"`   // human-readable status detail
}

// InstallOptions configures optional mirror prefix and/or proxy URL for runtime downloads.
type InstallOptions struct {
	MirrorPrefix string `json:"mirror_prefix,omitempty"` // e.g. https://ghfast.top/
	ProxyURL     string `json:"proxy_url,omitempty"`     // e.g. http://127.0.0.1:7890
}

// AppUpdateStatus reports GitHub Release update status for Siyin-Next itself.
type AppUpdateStatus struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version,omitempty"`
	HasUpdate      bool   `json:"has_update"`
	Ignored        bool   `json:"ignored"`
	IgnoredVersion string `json:"ignored_version,omitempty"`
	Repo           string `json:"repo"`
	ReleaseURL     string `json:"release_url,omitempty"`
	ReleaseNotes   string `json:"release_notes,omitempty"`
	CheckedAt      string `json:"checked_at,omitempty"`
	Error          string `json:"error,omitempty"`
}

// UpdateConfigRequest updates GitHub Release update check settings.
// The update repository is compile-time locked (version.Repo) and cannot be modified at runtime.
type UpdateConfigRequest struct {
	IgnoredVersion *string `json:"ignored_version,omitempty"`
	Enabled        *bool   `json:"enabled,omitempty"`
}
