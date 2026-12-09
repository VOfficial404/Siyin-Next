//go:build windows

package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/VOfficial404/Siyin-Next/internal/api"
)

const firewallDisplayName = "祀音 Next - 局域网 API"

type firewallCacheEntry struct {
	ruleName string
	port     int
	status   api.FirewallStatus
	at       time.Time
}

var (
	firewallMu    sync.Mutex
	firewallCache firewallCacheEntry
)

func currentExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
		exe = resolved
	}
	return filepath.Clean(exe)
}

// FirewallRuleName computes a stable Windows Firewall rule identifier bound to programPath.
func FirewallRuleName(programPath string) string {
	norm := strings.ToLower(filepath.Clean(strings.TrimSpace(programPath)))
	sum := sha256.Sum256([]byte(norm))
	return "SiYinNext-LAN-" + hex.EncodeToString(sum[:])[:12]
}

func escapePSSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// FirewallCommand returns a copyable elevated PowerShell one-liner that allows
// LocalSubnet TCP traffic on port for the current executable.
func FirewallCommand(port int) string {
	if port <= 0 {
		port = 9890
	}
	exe := currentExecutablePath()
	ruleName := FirewallRuleName(exe)
	return buildFirewallAllowCommand(ruleName, exe, port)
}

func buildFirewallAllowCommand(ruleName, programPath string, port int) string {
	rn := escapePSSingleQuote(ruleName)
	prog := escapePSSingleQuote(programPath)
	return fmt.Sprintf(
		"$n='%s'; $p='%s'; if (Get-NetFirewallRule -Name $n -ErrorAction SilentlyContinue) { Remove-NetFirewallRule -Name $n }; New-NetFirewallRule -Name $n -DisplayName '%s' -Direction Inbound -Action Allow -Enabled True -Protocol TCP -LocalPort %d -RemoteAddress LocalSubnet -Profile Any -Program $p | Out-Null",
		rn, prog, firewallDisplayName, port,
	)
}

func encodePSUTF16LE(script string) string {
	u16 := utf16.Encode([]rune(script))
	b := make([]byte, len(u16)*2)
	for i, v := range u16 {
		b[i*2] = byte(v)
		b[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func runPowerShell(ctx context.Context, script string) (string, error) {
	encoded := encodePSUTF16LE(script)
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", encoded)
	configureHidden(cmd)
	out, err := cmd.Output()
	text := strings.TrimPrefix(strings.TrimSpace(string(out)), "\ufeff")
	return text, err
}

func isLocalSubnetScope(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return false
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return strings.EqualFold(strings.TrimSpace(single), "LocalSubnet")
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return len(list) == 1 && strings.EqualFold(strings.TrimSpace(list[0]), "LocalSubnet")
	}
	return false
}

// GetFirewallStatus inspects Windows Firewall for rule SiYinNext-LAN-<hash> on port.
// When force is false, recent results are cached briefly to keep status polling lightweight.
func GetFirewallStatus(port int, force bool) api.FirewallStatus {
	if port <= 0 {
		port = 9890
	}
	exe := currentExecutablePath()
	ruleName := FirewallRuleName(exe)
	cmdStr := buildFirewallAllowCommand(ruleName, exe, port)

	if !force {
		firewallMu.Lock()
		if firewallCache.ruleName == ruleName && firewallCache.port == port && time.Since(firewallCache.at) < 20*time.Second {
			st := firewallCache.status
			firewallMu.Unlock()
			return st
		}
		firewallMu.Unlock()
	}

	st := api.FirewallStatus{
		State:    "unknown",
		Enabled:  false,
		Port:     port,
		RuleName: ruleName,
		Command:  cmdStr,
		Message:  "无法读取 Windows 防火墙状态，可复制管理员 PowerShell 命令手动配置",
	}

	query := fmt.Sprintf(
		"$OutputEncoding=[Console]::OutputEncoding=[Text.UTF8Encoding]::new();"+
			"$r=Get-NetFirewallRule -Name '%s' -ErrorAction SilentlyContinue;"+
			"if($r){$p=$r|Get-NetFirewallPortFilter;$a=$r|Get-NetFirewallAddressFilter;$app=$r|Get-NetFirewallApplicationFilter;"+
			"@{exists=$true;enabled=($r.Enabled -eq 'True');action=[string]$r.Action;port=[string]$p.LocalPort;scope=@($a.RemoteAddress);program=[string]$app.Program}|ConvertTo-Json -Compress}"+
			"else{'{\"exists\":false}'}",
		escapePSSingleQuote(ruleName),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := runPowerShell(ctx, query)
	if err == nil && out != "" {
		var info struct {
			Exists  bool            `json:"exists"`
			Enabled bool            `json:"enabled"`
			Action  string          `json:"action"`
			Port    string          `json:"port"`
			Scope   json.RawMessage `json:"scope"`
			Program string          `json:"program"`
		}
		if jerr := json.Unmarshal([]byte(out), &info); jerr == nil {
			progOK := info.Program == "" || exe == "" || strings.EqualFold(filepath.Clean(info.Program), filepath.Clean(exe))
			active := info.Exists &&
				info.Enabled &&
				strings.EqualFold(strings.TrimSpace(info.Action), "Allow") &&
				strings.TrimSpace(info.Port) == strconv.Itoa(port) &&
				isLocalSubnetScope(info.Scope) &&
				progOK
			switch {
			case active:
				st.State = "allowed"
				st.Enabled = true
				st.Message = fmt.Sprintf("Windows 防火墙已放行 TCP %d（仅限本地子网 LocalSubnet）", port)
			case info.Exists:
				st.State = "disabled"
				st.Enabled = false
				st.Message = fmt.Sprintf("防火墙规则存在但未放行当前端口 %d（或已禁用）", port)
			default:
				st.State = "missing"
				st.Enabled = false
				st.Message = fmt.Sprintf("尚未配置 Windows 防火墙放行规则（端口 %d）", port)
			}
		}
	}

	firewallMu.Lock()
	firewallCache = firewallCacheEntry{
		ruleName: ruleName,
		port:     port,
		status:   st,
		at:       time.Now(),
	}
	firewallMu.Unlock()
	return st
}

// ApplyFirewall applies (enables or disables) the Windows Firewall LocalSubnet TCP rule
// via a UAC-elevated PowerShell process (`-Verb RunAs`).
func ApplyFirewall(enabled bool, port int) (api.FirewallStatus, error) {
	if port < 1 || port > 65535 {
		return api.FirewallStatus{State: "unknown", Port: port, Message: "无效端口号"}, fmt.Errorf("invalid port: %d", port)
	}
	exe := currentExecutablePath()
	ruleName := FirewallRuleName(exe)

	var inner string
	if enabled {
		inner = "$ErrorActionPreference='Stop';" + buildFirewallAllowCommand(ruleName, exe, port)
	} else {
		inner = fmt.Sprintf(
			"$ErrorActionPreference='Stop';Get-NetFirewallRule -Name '%s' -ErrorAction SilentlyContinue | Set-NetFirewallRule -Enabled False",
			escapePSSingleQuote(ruleName),
		)
	}
	encodedInner := encodePSUTF16LE(inner)
	outer := fmt.Sprintf(
		"$ErrorActionPreference='Stop';try{$p=Start-Process -FilePath 'powershell.exe' -Verb RunAs -WindowStyle Hidden -Wait -PassThru -ArgumentList @('-NoProfile','-NonInteractive','-EncodedCommand','%s');exit $p.ExitCode}catch{exit 1223}",
		encodedInner,
	)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	_, err := runPowerShell(ctx, outer)

	// Invalidate cache and refresh live status.
	firewallMu.Lock()
	firewallCache = firewallCacheEntry{}
	firewallMu.Unlock()

	st := GetFirewallStatus(port, true)
	if err != nil {
		return st, errors.New("Windows 防火墙配置未完成（可能取消了 UAC 管理员授权或权限不足）；您可复制管理员 PowerShell 命令手动执行")
	}
	return st, nil
}
