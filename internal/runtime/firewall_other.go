//go:build !windows

package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	goruntime "runtime"
	"strings"

	"github.com/VOfficial404/Siyin-Next/internal/api"
)

// FirewallRuleName computes a deterministic rule identifier for the given binary path.
func FirewallRuleName(programPath string) string {
	norm := strings.ToLower(filepath.Clean(strings.TrimSpace(programPath)))
	sum := sha256.Sum256([]byte(norm))
	return "SiYinNext-LAN-" + hex.EncodeToString(sum[:])[:12]
}

// FirewallCommand returns a platform-appropriate manual firewall hint command on Unix hosts.
func FirewallCommand(port int) string {
	if port <= 0 {
		port = 9890
	}
	if goruntime.GOOS == "linux" {
		return fmt.Sprintf("sudo ufw allow from 192.168.0.0/16 to any port %d proto tcp", port)
	}
	return ""
}

// GetFirewallStatus reports unsupported cleanly on non-Windows operating systems.
func GetFirewallStatus(port int, _ bool) api.FirewallStatus {
	if port <= 0 {
		port = 9890
	}
	return api.FirewallStatus{
		State:   "unsupported",
		Enabled: false,
		Port:    port,
		Command: FirewallCommand(port),
		Message: "当前系统非 Windows，请按系统防火墙设置手动放行局域网端口",
	}
}

// ApplyFirewall returns an unsupported error cleanly on non-Windows operating systems.
func ApplyFirewall(_ bool, port int) (api.FirewallStatus, error) {
	return GetFirewallStatus(port, true), errors.New("当前操作系统不支持自动配置 Windows 防火墙")
}
