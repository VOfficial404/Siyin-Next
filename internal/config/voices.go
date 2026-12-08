package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// VoiceManifest mirrors upstream Arutoria2024/Siyin `models/voices/<name>/manifest.json`.
type VoiceManifest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	AR      string `json:"ar"`
	Cond    string `json:"cond"`
	DiT     string `json:"dit"`
	RefCode string `json:"refcode"`
	BERT    string `json:"bert"`
	HuBERT  string `json:"hubert"`
	Vocoder string `json:"vocoder"`
	Filter  string `json:"filter"`
}

// DiscoverUpstreamVoices scans `<appRoot>/models/voices/*/manifest.json` (and optional
// staging templates in `<appRoot>/upstream/voices/*/manifest.json` when no runtime models
// exist yet) so any voices installed or updated from upstream Arutoria2024/Siyin are
// automatically registered without editing code.
func (c *Config) DiscoverUpstreamVoices(appRoot string) int {
	if c.Voices == nil {
		c.Voices = make(map[string]VoiceConfig)
	}
	roots := []string{
		filepath.Join(appRoot, "models", "voices"),
	}
	if c.Paths.ModelsDir != "" {
		roots = append([]string{filepath.Join(c.Paths.ModelsDir, "voices")}, roots...)
	}

	added := 0
	for _, dir := range roots {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			mPath := filepath.Join(dir, ent.Name(), "manifest.json")
			raw, err := os.ReadFile(mPath)
			if err != nil {
				continue
			}
			var m VoiceManifest
			if err := json.Unmarshal(raw, &m); err != nil {
				continue
			}
			name := strings.TrimSpace(m.Name)
			if name == "" {
				name = ent.Name()
			}
			// Rewrite @APP_ROOT@ placeholders in upstream manifest.json on disk if present.
			if strings.Contains(string(raw), "@APP_ROOT@") {
				resolved := strings.ReplaceAll(string(raw), "@APP_ROOT@", filepath.ToSlash(appRoot))
				_ = os.WriteFile(mPath+".tmp", []byte(resolved), 0o644)
				_ = os.Rename(mPath+".tmp", mPath)
			}

			if _, exists := c.Voices[name]; exists {
				continue
			}

			// Look for matching ref audio inside this voice folder; otherwise inherit default voice ref.
			refPath := ""
			for _, cand := range []string{
				filepath.Join(dir, ent.Name(), "ref_"+name+".wav"),
				filepath.Join(dir, ent.Name(), "ref.wav"),
			} {
				if _, err := os.Stat(cand); err == nil {
					refPath = cand
					break
				}
			}
			base := c.Voices[c.DefaultVoice]
			if refPath == "" {
				refPath = base.RefAudioPath
			}
			promptText := base.PromptText
			display := name
			if name == "si" || strings.HasPrefix(name, "si") {
				display = "祀 (" + name + ")"
				if name == "si" {
					display = "祀"
				}
			}
			modelLabel := "GPT-SoVITS · " + m.Version
			if m.Version == "" {
				modelLabel = "GPT-SoVITS · v5turbo"
			}
			c.Voices[name] = VoiceConfig{
				DisplayName:  display,
				ModelLabel:   modelLabel,
				RefAudioPath: refPath,
				PromptText:   promptText,
				TextLang:     "zh",
				PromptLang:   "zh",
				SampleSteps:  c.TTSDefaults.SampleSteps,
				SpeedFactor:  c.TTSDefaults.SpeedFactor,
			}
			added++
		}
	}
	return added
}
