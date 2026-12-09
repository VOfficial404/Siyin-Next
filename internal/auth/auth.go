package auth

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/config"
)

// Principal describes the authenticated caller of an HTTP request.
type Principal struct {
	TokenID  string
	Name     string
	Role     config.Role
	IsLocal  bool
	ClientIP string
}

// Authenticator enforces role-based multi-token auth, trusted reverse-proxy
// client IP extraction, per-IP concurrency limits, and login brute-force throttling.
type Authenticator struct {
	mu             sync.RWMutex
	tokens         []config.TokenRecord
	trustedProxies []netip.Prefix
	maxPerIP       int

	activeMu sync.Mutex
	active   map[string]int

	failMu sync.Mutex
	fails  map[string]failRecord
}

type failRecord struct {
	count int
	last  time.Time
}

// New creates an Authenticator from token records, optional trusted proxy CIDRs/IPs,
// and per-IP concurrency cap.
func New(tokens []config.TokenRecord, trustedProxies []string, maxConcurrentPerIP int) *Authenticator {
	a := &Authenticator{
		maxPerIP: maxConcurrentPerIP,
		active:   make(map[string]int),
		fails:    make(map[string]failRecord),
	}
	a.Update(tokens, trustedProxies, maxConcurrentPerIP)
	return a
}

// Update atomically refreshes tokens and proxy allowlist without restarting the server.
func (a *Authenticator) Update(tokens []config.TokenRecord, trustedProxies []string, maxConcurrentPerIP int) {
	cp := make([]config.TokenRecord, len(tokens))
	copy(cp, tokens)

	var prefixes []netip.Prefix
	for _, raw := range trustedProxies {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if p, err := netip.ParsePrefix(raw); err == nil {
			prefixes = append(prefixes, p)
			continue
		}
		if addr, err := netip.ParseAddr(raw); err == nil {
			bits := 32
			if addr.Is6() {
				bits = 128
			}
			prefixes = append(prefixes, netip.PrefixFrom(addr, bits))
		}
	}

	a.mu.Lock()
	a.tokens = cp
	a.trustedProxies = prefixes
	if maxConcurrentPerIP > 0 {
		a.maxPerIP = maxConcurrentPerIP
	}
	a.mu.Unlock()
}

// IsLoopbackRemote reports whether the TCP peer address is loopback.
func IsLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return false
	}
	return addr.IsLoopback()
}

// ClientIP returns the caller IP, honoring X-Forwarded-For ONLY when the direct
// peer is in TrustedProxies (preventing spoofed rate-limit bypass).
func (a *Authenticator) ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	host = strings.Trim(host, "[]")
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if a.isTrustedProxy(peer) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if parsed, err := netip.ParseAddr(first); err == nil {
				return parsed.String()
			}
		}
	}
	return peer.String()
}

func (a *Authenticator) isTrustedProxy(addr netip.Addr) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, p := range a.trustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// ExtractToken reads Bearer, X-Auth-Token, xi-api-key (ElevenLabs compatibility),
// or fallback query ?token= (discouraged but kept for legacy compatibility).
func ExtractToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		if tok := strings.TrimSpace(h[7:]); tok != "" {
			return tok
		}
	}
	if tok := strings.TrimSpace(r.Header.Get("X-Auth-Token")); tok != "" {
		return tok
	}
	if tok := strings.TrimSpace(r.Header.Get("xi-api-key")); tok != "" {
		return tok
	}
	if tok := strings.TrimSpace(r.URL.Query().Get("token")); tok != "" {
		return tok
	}
	return ""
}

// Authenticate validates the request token using constant-time comparison and
// returns the resolved Principal.
func (a *Authenticator) Authenticate(r *http.Request) (Principal, bool) {
	ip := a.ClientIP(r)
	if a.IsRateLimited(ip) {
		return Principal{ClientIP: ip}, false
	}

	got := ExtractToken(r)
	if got == "" {
		a.RecordFailure(ip)
		return Principal{ClientIP: ip}, false
	}

	a.mu.RLock()
	tokens := a.tokens
	a.mu.RUnlock()

	gotBytes := []byte(got)
	for _, rec := range tokens {
		if rec.Revoked || rec.Token == "" {
			continue
		}
		if subtle.ConstantTimeCompare(gotBytes, []byte(rec.Token)) == 1 {
			a.ClearFailures(ip)
			return Principal{
				TokenID:  rec.ID,
				Name:     rec.Name,
				Role:     rec.Role,
				IsLocal:  IsLoopbackRemote(r.RemoteAddr),
				ClientIP: ip,
			}, true
		}
	}

	a.RecordFailure(ip)
	return Principal{ClientIP: ip}, false
}

// CanAdmin returns true only if the caller has RoleAdmin.
// If localOnly is true, the direct TCP peer must also be loopback (prevents
// remote LAN/WAN clients from stopping services or mutating server network/keys).
func (p Principal) CanAdmin(localOnly bool) bool {
	if p.Role != config.RoleAdmin {
		return false
	}
	if localOnly && !p.IsLocal {
		return false
	}
	return true
}

// AcquireSlot enforces per-IP concurrency cap.
func (a *Authenticator) AcquireSlot(ip string) bool {
	a.mu.RLock()
	limit := a.maxPerIP
	a.mu.RUnlock()

	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	if limit > 0 && a.active[ip] >= limit {
		return false
	}
	a.active[ip]++
	return true
}

// ReleaseSlot frees one active slot for ip.
func (a *Authenticator) ReleaseSlot(ip string) {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	if a.active[ip] <= 1 {
		delete(a.active, ip)
	} else {
		a.active[ip]--
	}
}

// ActiveSnapshot returns a copy of currently active requests per IP.
func (a *Authenticator) ActiveSnapshot() map[string]int {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	out := make(map[string]int, len(a.active))
	for k, v := range a.active {
		out[k] = v
	}
	return out
}

// MaxConcurrentPerIP returns the configured concurrency cap.
func (a *Authenticator) MaxConcurrentPerIP() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.maxPerIP
}

// RecordFailure tracks repeated auth failures per IP (10 failures / 60s window).
func (a *Authenticator) RecordFailure(ip string) {
	a.failMu.Lock()
	defer a.failMu.Unlock()
	if len(a.fails) > 512 {
		a.fails = make(map[string]failRecord)
	}
	now := time.Now()
	rec := a.fails[ip]
	if now.Sub(rec.last) > 60*time.Second {
		rec.count = 1
	} else {
		rec.count++
	}
	rec.last = now
	a.fails[ip] = rec
}

// ClearFailures resets auth failure counter after a valid request.
func (a *Authenticator) ClearFailures(ip string) {
	a.failMu.Lock()
	defer a.failMu.Unlock()
	delete(a.fails, ip)
}

// IsRateLimited reports whether ip is temporarily locked out due to brute-force attempts.
func (a *Authenticator) IsRateLimited(ip string) bool {
	a.failMu.Lock()
	defer a.failMu.Unlock()
	rec, ok := a.fails[ip]
	if !ok {
		return false
	}
	return rec.count >= 15 && time.Since(rec.last) < 60*time.Second
}
