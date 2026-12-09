package tts

import (
	"context"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/audio"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
)

func TestSegmenterMixedLanguagePreservesEnglishWords(t *testing.T) {
	seg := NewSegmenter(20, 40, 36, 48, 8)
	text := "欢迎使用祀音语音工作台，现在我们测试一下 extraordinarily long mixed English pronunciation without splitting words randomly。"
	parts := seg.Split(text)
	if len(parts) < 2 {
		t.Fatalf("expected multiple segments, got %v", parts)
	}
	for _, p := range parts {
		if strings.HasSuffix(p, "extraordin") || strings.HasPrefix(p, "arily") {
			t.Fatalf("English word was bisected across segments: %v", parts)
		}
	}
}

type mockBackend struct {
	calls atomic.Int32
}

func (m *mockBackend) StreamSegment(ctx context.Context, text, voice string, speed float64, sampleSteps int, textLang string, emit func([]byte) error) error {
	m.calls.Add(1)
	// Emit 100ms of 440Hz tone at 48kHz in intentionally odd-sized chunks to test carry alignment.
	const frames = 4800
	samples := make([]float64, frames)
	for i := range samples {
		samples[i] = 0.5 * math.Sin(2*math.Pi*440*float64(i)/48000)
	}
	raw := audio.Float64ToS16LE(samples)
	for pos := 0; pos < len(raw); pos += 501 {
		end := min(pos+501, len(raw))
		if err := emit(raw[pos:end]); err != nil {
			return err
		}
	}
	return nil
}

func (m *mockBackend) Health(ctx context.Context) (EngineHealth, error) {
	return EngineHealth{OK: true, Voice: "si"}, nil
}

func (m *mockBackend) Models(ctx context.Context) (map[string]any, error) {
	return map[string]any{"current": "si"}, nil
}

func (m *mockBackend) ReloadVoice(ctx context.Context, voice string) (map[string]any, error) {
	return map[string]any{"ok": true, "voice": voice}, nil
}

func TestSynthesizerStreamingOrderedAndAligned(t *testing.T) {
	cfg := config.Default(t.TempDir())
	cfg.Audio.LeadTrimMs = 0
	cfg.Audio.SegmentPauseMs = 50
	mb := &mockBackend{}
	synth := NewSynthesizer(cfg, mb)
	synth.lockName = "Local\\SiVoiceTestLock1"

	var totalBytes int
	err := synth.Stream(context.Background(), SynthRequest{
		Text:       "这是第一句话，我们故意把长度写得稍微长一点，确保它超过首段最大字符数加上尾部松弛区间。这是第二句话，用于验证流水线按顺序输出且字节对齐。",
		Voice:      "si",
		SampleRate: 24000,
	}, func(chunk []byte) error {
		if len(chunk)%2 != 0 {
			t.Fatalf("received unaligned PCM chunk: %d bytes", len(chunk))
		}
		totalBytes += len(chunk)
		return nil
	})
	if err != nil {
		t.Fatalf("Stream failed: %v", err)
	}
	if totalBytes == 0 || mb.calls.Load() < 2 {
		t.Fatalf("expected multi-segment audio, bytes=%d calls=%d", totalBytes, mb.calls.Load())
	}
	snap := synth.Stats().Snapshot()
	if snap.Requests != 1 || snap.Errors != 0 {
		t.Fatalf("unexpected stats: %+v", snap)
	}
}

func TestEngineClientCPUTimeoutFloor(t *testing.T) {
	cfg := config.Default(t.TempDir())
	cfg.Engine.TimeoutSec = 120
	cli := NewEngineClient(cfg)
	if cli.httpClient.Timeout < MinEngineTimeout {
		t.Fatalf("expected timeout >= %v for CPU resilience, got %v", MinEngineTimeout, cli.httpClient.Timeout)
	}

	cfg.Engine.TimeoutSec = 900
	cli2 := NewEngineClient(cfg)
	if cli2.httpClient.Timeout != 900*time.Second {
		t.Fatalf("expected explicit larger timeout 900s honored, got %v", cli2.httpClient.Timeout)
	}
}
