package tts

import (
	"context"
	"math"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/audio"
	"github.com/VOfficial404/Siyin-Next/internal/config"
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
	tr, ok := cli2.httpClient.Transport.(*http.Transport)
	if !ok || tr == nil {
		t.Fatalf("expected *http.Transport with keep-alive pooling, got %T", cli2.httpClient.Transport)
	}
	if tr.MaxIdleConns != 16 || tr.MaxIdleConnsPerHost != 16 || tr.IdleConnTimeout != 90*time.Second || !tr.DisableCompression {
		t.Fatalf("unexpected transport pool config: MaxIdleConns=%d MaxIdleConnsPerHost=%d IdleConnTimeout=%v DisableCompression=%v",
			tr.MaxIdleConns, tr.MaxIdleConnsPerHost, tr.IdleConnTimeout, tr.DisableCompression)
	}
}

func TestSynthesizerSkipPostprocess(t *testing.T) {
	cfg := config.Default(t.TempDir())
	cfg.Audio.LeadTrimMs = 0
	cfg.Postprocess.Enabled = true
	mb := &mockBackend{}
	synth := NewSynthesizer(cfg, mb)
	synth.lockName = "Local\\SiVoiceTestLockSkipPP"

	// SkipPostprocess=true must return raw resampled PCM even when Postprocess.Enabled=true
	// and without needing FFmpeg.
	pcm, meta, err := synth.Synthesize(context.Background(), SynthRequest{
		Text:            "你好。",
		Voice:           "si",
		SampleRate:      24000,
		SkipPostprocess: true,
	})
	if err != nil {
		t.Fatalf("Synthesize with SkipPostprocess failed: %v", err)
	}
	if len(pcm) == 0 || meta.Enabled {
		t.Fatalf("expected non-empty raw PCM with meta.Enabled=false, got len=%d enabled=%v", len(pcm), meta.Enabled)
	}
}

func TestAcquireGPULockCrossGoroutineRelease(t *testing.T) {
	const lockName = `Local\SiVoiceTestLockCrossGoroutine`

	for iter := 0; iter < 5; iter++ {
		unlockCh := make(chan func(), 1)
		errCh := make(chan error, 1)
		holdA := make(chan struct{})
		doneA := make(chan struct{})

		// Goroutine A acquires the lock on its own pinned OS thread and stays alive
		// until after C tries to re-acquire (preventing Windows WAIT_ABANDONED masking a leak).
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			defer close(doneA)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			unlock, err := AcquireGPULock(ctx, lockName)
			if err != nil {
				errCh <- err
				return
			}
			unlockCh <- unlock
			<-holdA
		}()

		var unlock func()
		select {
		case err := <-errCh:
			t.Fatalf("iter %d: goroutine A acquire failed: %v", iter, err)
		case unlock = <-unlockCh:
		}

		// Goroutine B releases the lock from a separate pinned OS thread (and tests idempotency).
		doneB := make(chan struct{})
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			unlock()
			unlock() // idempotent second call must not panic
			close(doneB)
		}()
		<-doneB

		// Goroutine C immediately re-acquires from a third pinned OS thread while A is still alive.
		errC := make(chan error, 1)
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			u2, err := AcquireGPULock(ctx, lockName)
			if err != nil {
				errC <- err
				return
			}
			u2()
			errC <- nil
		}()

		err := <-errC
		close(holdA)
		<-doneA
		if err != nil {
			t.Fatalf("iter %d: goroutine C re-acquire failed after cross-goroutine release: %v", iter, err)
		}
	}
}

func BenchmarkSegmenter(b *testing.B) {
	seg := NewSegmenter(20, 40, 36, 48, 8)
	text := "欢迎使用祀音语音工作台！今天我们来测试中英混合长文本分段性能，包括 extraordinarily long English words、标点符号、数字 2026 以及多句连续朗读的场景。第一段结束之后，紧接着第二段会继续保持自然流畅的停顿节奏；第三段则用于验证尾部松弛区间不会产生碎片短句。"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = seg.Split(text)
	}
}
