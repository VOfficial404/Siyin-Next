package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMigratesLegacyTokenAndResolvesAppRoot(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "services", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{
	  "default_voice": "si",
	  "voices": {
	    "si": {
	      "ref_audio_path": "@APP_ROOT@/models/voices/si/ref_si.wav",
	      "prompt_text": "测试参考文本",
	      "speed_factor": 0.88,
	      "sample_steps": 4
	    }
	  },
	  "gateway": {
	    "host": "127.0.0.1",
	    "port": 9881,
	    "token": "legacy-secret-123"
	  }
	}`
	if err := os.WriteFile(cfgPath, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath, dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.PrimaryAdminToken() != "legacy-secret-123" {
		t.Fatalf("expected legacy token migrated, got %q", cfg.PrimaryAdminToken())
	}
	if strings.Contains(cfg.Voices["si"].RefAudioPath, "@APP_ROOT@") {
		t.Fatalf("@APP_ROOT@ not resolved: %s", cfg.Voices["si"].RefAudioPath)
	}
	if !strings.HasSuffix(filepath.ToSlash(cfg.Voices["si"].RefAudioPath), "/models/voices/si/ref_si.wav") {
		t.Fatalf("unexpected ref path: %s", cfg.Voices["si"].RefAudioPath)
	}
	if cfg.DefaultSpeed("si") != 0.88 {
		t.Fatalf("expected default speed 0.88, got %v", cfg.DefaultSpeed("si"))
	}
}

func TestValidateLANPort(t *testing.T) {
	if err := ValidateLANPort(9890); err != nil {
		t.Fatalf("9890 should be valid: %v", err)
	}
	for _, bad := range []int{80, 9880, 9881, 9882, 9888, 9898, 70000} {
		if err := ValidateLANPort(bad); err == nil {
			t.Fatalf("expected port %d to be rejected", bad)
		}
	}
}

func TestDiscoverUpstreamVoices(t *testing.T) {
	dir := t.TempDir()
	vdir := filepath.Join(dir, "models", "voices", "siq8")
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"siq8","version":"v5turbo","ar":"@APP_ROOT@/models/voices/siq8/ar.gguf"}`
	if err := os.WriteFile(filepath.Join(vdir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Default(dir)
	added := cfg.DiscoverUpstreamVoices(dir)
	if added != 1 {
		t.Fatalf("expected 1 discovered voice, got %d", added)
	}
	if _, ok := cfg.Voices["siq8"]; !ok {
		t.Fatal("expected siq8 voice registered")
	}
	updated, _ := os.ReadFile(filepath.Join(vdir, "manifest.json"))
	if strings.Contains(string(updated), "@APP_ROOT@") {
		t.Fatalf("expected @APP_ROOT@ resolved in manifest: %s", string(updated))
	}
}

func TestUpdateConfigDefaultsAndNormalization(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "siyin.json")

	// 1. Legacy config without "update" or "allow_remote_admin" gets safe defaults.
	if err := os.WriteFile(cfgPath, []byte(`{"default_voice":"si"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(cfgPath, dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Network.AllowRemoteAdmin {
		t.Fatal("expected AllowRemoteAdmin default false")
	}
	if !cfg.Update.Enabled || cfg.Update.Repo != "Arutoria2024/Siyin-Next" || cfg.Update.CheckIntervalHours != 12 {
		t.Fatalf("unexpected default UpdateConfig: %+v", cfg.Update)
	}

	// 2. Explicit update.enabled=false is preserved while empty repo / 0 hours are normalized.
	if err := os.WriteFile(cfgPath, []byte(`{"update":{"enabled":false,"repo":"","check_interval_hours":0}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg2, err := Load(cfgPath, dir)
	if err != nil {
		t.Fatalf("Load 2 failed: %v", err)
	}
	if cfg2.Update.Enabled {
		t.Fatal("expected explicit update.enabled=false to be preserved")
	}
	if cfg2.Update.Repo != "Arutoria2024/Siyin-Next" || cfg2.Update.CheckIntervalHours != 12 {
		t.Fatalf("expected Normalize to fill repo and interval: %+v", cfg2.Update)
	}
}
