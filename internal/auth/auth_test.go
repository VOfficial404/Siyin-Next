package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VOfficial404/Siyin-Next/internal/config"
)

func TestRoleBasedAuthAndRevocation(t *testing.T) {
	tokens := []config.TokenRecord{
		{ID: "adm", Name: "Admin", Role: config.RoleAdmin, Token: "admin-secret"},
		{ID: "bot", Name: "AstrBot", Role: config.RoleClient, Token: "bot-secret"},
		{ID: "old", Name: "Revoked", Role: config.RoleClient, Token: "old-secret", Revoked: true},
	}
	a := New(tokens, []string{"127.0.0.1"}, 2)

	// Admin from loopback can perform local-only admin ops.
	req := httptest.NewRequest(http.MethodPost, "/api/admin/stop", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("Authorization", "Bearer admin-secret")
	p, ok := a.Authenticate(req)
	if !ok || !p.CanAdmin(true) {
		t.Fatalf("expected local admin allowed, got ok=%v principal=%+v", ok, p)
	}

	// Admin from LAN cannot perform local-only admin ops.
	reqLAN := httptest.NewRequest(http.MethodPost, "/api/admin/stop", nil)
	reqLAN.RemoteAddr = "192.168.1.55:44444"
	reqLAN.Header.Set("Authorization", "Bearer admin-secret")
	pLAN, ok := a.Authenticate(reqLAN)
	if !ok || pLAN.CanAdmin(true) || !pLAN.CanAdmin(false) {
		t.Fatalf("expected LAN admin blocked from localOnly ops, got ok=%v principal=%+v", ok, pLAN)
	}

	// Client token (AstrBot) authenticates but cannot perform any admin ops.
	reqBot := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", nil)
	reqBot.RemoteAddr = "192.168.1.88:33333"
	reqBot.Header.Set("xi-api-key", "bot-secret")
	pBot, ok := a.Authenticate(reqBot)
	if !ok || pBot.Role != config.RoleClient || pBot.CanAdmin(false) {
		t.Fatalf("unexpected bot auth result: ok=%v principal=%+v", ok, pBot)
	}

	// Revoked token is rejected.
	reqRev := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", nil)
	reqRev.RemoteAddr = "192.168.1.88:33333"
	reqRev.Header.Set("Authorization", "Bearer old-secret")
	if _, ok := a.Authenticate(reqRev); ok {
		t.Fatal("revoked token must be rejected")
	}
}

func TestTrustedProxyXForwardedFor(t *testing.T) {
	a := New(nil, []string{"10.0.0.0/8"}, 2)

	// Direct peer NOT in trusted proxies -> X-Forwarded-For MUST be ignored.
	r1 := httptest.NewRequest(http.MethodGet, "/", nil)
	r1.RemoteAddr = "192.168.1.9:1234"
	r1.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := a.ClientIP(r1); got != "192.168.1.9" {
		t.Fatalf("untrusted XFF spoofed IP: got %s", got)
	}

	// Direct peer IN trusted proxies -> X-Forwarded-For accepted.
	r2 := httptest.NewRequest(http.MethodGet, "/", nil)
	r2.RemoteAddr = "10.0.0.2:1234"
	r2.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.2")
	if got := a.ClientIP(r2); got != "203.0.113.7" {
		t.Fatalf("trusted XFF failed: got %s", got)
	}
}
