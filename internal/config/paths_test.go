package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultAppDataDirByOS(t *testing.T) {
	fakeHome := func() (string, error) { return filepath.Join("home", "tester"), nil }

	t.Run("windows uses LocalAppData", func(t *testing.T) {
		env := map[string]string{"LocalAppData": filepath.Join("C:", "Users", "tester", "AppData", "Local")}
		got := defaultAppDataDirFor("windows", func(k string) string { return env[k] }, fakeHome)
		want := filepath.Join("C:", "Users", "tester", "AppData", "Local", "Siyin-Next")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("windows falls back to home AppData Local", func(t *testing.T) {
		got := defaultAppDataDirFor("windows", func(string) string { return "" }, fakeHome)
		want := filepath.Join("home", "tester", "AppData", "Local", "Siyin-Next")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("darwin uses Application Support", func(t *testing.T) {
		got := defaultAppDataDirFor("darwin", func(string) string { return "" }, fakeHome)
		want := filepath.Join("home", "tester", "Library", "Application Support", "Siyin-Next")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("linux uses .local/share/siyin-next", func(t *testing.T) {
		got := defaultAppDataDirFor("linux", func(string) string { return "" }, fakeHome)
		want := filepath.Join("home", "tester", ".local", "share", "siyin-next")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("linux honors XDG_DATA_HOME", func(t *testing.T) {
		xdg := filepath.Join("custom", "xdg")
		got := defaultAppDataDirFor("linux", func(k string) string {
			if k == "XDG_DATA_HOME" {
				return xdg
			}
			return ""
		}, fakeHome)
		want := filepath.Join(xdg, "siyin-next")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestResolveAppRootPrecedence(t *testing.T) {
	tmp := t.TempDir()
	exeDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(exeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exePath := filepath.Join(exeDir, "siyin-app.exe")
	fakeHome := func() (string, error) { return filepath.Join(tmp, "home"), nil }
	envLocal := filepath.Join(tmp, "LocalAppData")
	baseEnv := func(k string) string {
		if k == "LocalAppData" {
			return envLocal
		}
		return ""
	}

	// 1. Default without portable.flag or SIYIN_APP_ROOT -> AppData root
	got := ResolveAppRootFor("windows", exePath, baseEnv, fakeHome)
	wantDefault := filepath.Join(envLocal, "Siyin-Next")
	if got != wantDefault {
		t.Fatalf("default root: got %q, want %q", got, wantDefault)
	}

	// 2. portable.flag next to executable -> <exeDir>/data
	flagPath := filepath.Join(exeDir, PortableFlagFile)
	if err := os.WriteFile(flagPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	got = ResolveAppRootFor("windows", exePath, baseEnv, fakeHome)
	wantPortable := filepath.Join(exeDir, "data")
	if got != wantPortable {
		t.Fatalf("portable root: got %q, want %q", got, wantPortable)
	}

	// 3. SIYIN_APP_ROOT overrides portable.flag
	override := filepath.Join(tmp, "custom-root")
	got = ResolveAppRootFor("windows", exePath, func(k string) string {
		if k == EnvAppRoot {
			return override
		}
		return baseEnv(k)
	}, fakeHome)
	if got != override {
		t.Fatalf("env override root: got %q, want %q", got, override)
	}
}

func TestLocateSidecarDir(t *testing.T) {
	writeScript := func(dir string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "text_sidecar.py"), []byte("# sidecar\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("parent dir of executable (e.g. dist/siyin-app.exe -> repo/sidecar)", func(t *testing.T) {
		root := t.TempDir()
		appRoot := filepath.Join(root, "appdata")
		exePath := filepath.Join(root, "dist", "siyin-app.exe")
		want := filepath.Join(root, "sidecar")
		writeScript(want)

		if got := LocateSidecarDirWith(appRoot, exePath); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("next to executable takes precedence over parent dir", func(t *testing.T) {
		root := t.TempDir()
		appRoot := filepath.Join(root, "appdata")
		exePath := filepath.Join(root, "dist", "siyin-app.exe")
		writeScript(filepath.Join(root, "sidecar"))
		want := filepath.Join(root, "dist", "sidecar")
		writeScript(want)

		if got := LocateSidecarDirWith(appRoot, exePath); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("appRoot sidecar takes highest precedence", func(t *testing.T) {
		root := t.TempDir()
		appRoot := filepath.Join(root, "appdata")
		exePath := filepath.Join(root, "dist", "siyin-app.exe")
		writeScript(filepath.Join(root, "dist", "sidecar"))
		want := filepath.Join(appRoot, "sidecar")
		writeScript(want)

		if got := LocateSidecarDirWith(appRoot, exePath); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("macOS .app bundle Resources/sidecar", func(t *testing.T) {
		root := t.TempDir()
		appRoot := filepath.Join(root, "appdata")
		exePath := filepath.Join(root, "Siyin-Next.app", "Contents", "MacOS", "siyin-app")
		want := filepath.Join(root, "Siyin-Next.app", "Contents", "Resources", "sidecar")
		writeScript(want)

		if got := LocateSidecarDirWith(appRoot, exePath); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("Linux .deb /usr/share/siyin-next/sidecar", func(t *testing.T) {
		root := t.TempDir()
		appRoot := filepath.Join(root, "appdata")
		exePath := filepath.Join(root, "usr", "bin", "siyin-app")
		want := filepath.Join(root, "usr", "share", "siyin-next", "sidecar")
		writeScript(want)

		if got := LocateSidecarDirWith(appRoot, exePath); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("returns empty when absent", func(t *testing.T) {
		root := t.TempDir()
		if got := LocateSidecarDirWith(filepath.Join(root, "appdata"), filepath.Join(root, "dist", "siyin-app.exe")); got != "" {
			t.Fatalf("expected empty string, got %q", got)
		}
	})
}

func TestResolveConfigPath(t *testing.T) {
	root := t.TempDir()
	if got, want := ResolveConfigPath(root), filepath.Join(root, "siyin.json"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	legacy := filepath.Join(root, "services", "config.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ResolveConfigPath(root); got != legacy {
		t.Fatalf("got %q, want %q", got, legacy)
	}
}

func TestClientStoreEnsureLocalToken(t *testing.T) {
	t.Run("updates stale local token and preserves remote profiles", func(t *testing.T) {
		st := &ClientStore{
			Active: "remote-lan",
			Profiles: []ClientProfile{
				{Name: "local", BaseURL: "http://127.0.0.1:9881", Token: "stale-token", Voice: "si", IsLocal: true},
				{Name: "remote-lan", BaseURL: "http://192.168.1.10:9890", Token: "bot-token", Voice: "si"},
			},
		}
		if !st.EnsureLocalToken("http://127.0.0.1:9881", "fresh-admin-token") {
			t.Fatal("expected EnsureLocalToken to report change")
		}
		if st.Profiles[0].Token != "fresh-admin-token" {
			t.Fatalf("expected fresh token, got %q", st.Profiles[0].Token)
		}
		if st.Active != "remote-lan" {
			t.Fatalf("expected active profile preserved, got %q", st.Active)
		}
		if st.Profiles[1].Token != "bot-token" {
			t.Fatalf("expected remote profile untouched, got %q", st.Profiles[1].Token)
		}
		// Second call with same values should be a no-op.
		if st.EnsureLocalToken("http://127.0.0.1:9881", "fresh-admin-token") {
			t.Fatal("expected second EnsureLocalToken call to be no-op")
		}
	})

	t.Run("creates local profile if missing", func(t *testing.T) {
		st := &ClientStore{
			Profiles: []ClientProfile{
				{Name: "cloud", BaseURL: "https://tts.example.com", Token: "cloud-tok"},
			},
		}
		if !st.EnsureLocalToken("http://127.0.0.1:9999", "new-local-tok") {
			t.Fatal("expected EnsureLocalToken to create local profile")
		}
		if len(st.Profiles) != 2 || st.Profiles[0].Name != "local" || !st.Profiles[0].IsLocal {
			t.Fatalf("unexpected profiles: %+v", st.Profiles)
		}
		if st.Profiles[0].BaseURL != "http://127.0.0.1:9999" || st.Profiles[0].Token != "new-local-tok" {
			t.Fatalf("unexpected local profile fields: %+v", st.Profiles[0])
		}
		if st.Active != "local" {
			t.Fatalf("expected Active defaulted to local, got %q", st.Active)
		}
	})
}
