package audio

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/config"
)

func TestResamplerAntiAliasing48kTo24k(t *testing.T) {
	// Generate a 18 kHz sine wave at 48 kHz sample rate (well above the 12 kHz Nyquist of 24 kHz).
	// A naive linear decimator aliases 18 kHz straight into 6 kHz at full amplitude (RMS ~0.707).
	// Our FIR anti-aliased resampler must attenuate it by >55 dB (RMS < 0.002).
	const srcSR = 48000
	const outSR = 24000
	const n = 4800 // 100ms
	inHigh := make([]float64, n)
	for i := range inHigh {
		inHigh[i] = math.Sin(2.0 * math.Pi * 18000.0 * float64(i) / srcSR)
	}
	r := NewResampler(srcSR, outSR)
	// Feed in arbitrary uneven streaming chunks to verify phase continuity.
	var outHigh []float64
	for pos := 0; pos < len(inHigh); pos += 317 {
		end := min(pos+317, len(inHigh))
		outHigh = append(outHigh, r.Convert(inHigh[pos:end], end == len(inHigh))...)
	}
	// Measure steady-state RMS (skip edges).
	mid := outHigh[100 : len(outHigh)-100]
	var sumSq float64
	for _, v := range mid {
		sumSq += v * v
	}
	rmsHigh := math.Sqrt(sumSq / float64(len(mid)))
	if rmsHigh > 0.002 {
		t.Fatalf("18kHz aliasing not attenuated enough: RMS=%f (want < 0.002)", rmsHigh)
	}

	// Verify 1 kHz in-band tone passes with near-unity gain (RMS ~0.707).
	inPass := make([]float64, n)
	for i := range inPass {
		inPass[i] = math.Sin(2.0 * math.Pi * 1000.0 * float64(i) / srcSR)
	}
	r2 := NewResampler(srcSR, outSR)
	outPass := r2.Convert(inPass, true)
	midP := outPass[100 : len(outPass)-100]
	sumSq = 0
	for _, v := range midP {
		sumSq += v * v
	}
	rmsPass := math.Sqrt(sumSq / float64(len(midP)))
	if math.Abs(rmsPass-math.Sqrt(0.5)) > 0.02 {
		t.Fatalf("1kHz passband gain drifted: RMS=%f (want ~0.707)", rmsPass)
	}
}

func TestWAVHeaderRoundTrip(t *testing.T) {
	hdr := WAVHeader(24000, 1, 16, 48000)
	wf, err := ParseWAVHeader(hdr)
	if err != nil {
		t.Fatalf("ParseWAVHeader failed: %v", err)
	}
	if wf.SampleRate != 24000 || wf.Channels != 1 || wf.Bits != 16 || wf.DataOffset != 44 || wf.DataSize != 48000 {
		t.Fatalf("unexpected wav format: %+v", wf)
	}
}

func TestPostprocessProfileBounds(t *testing.T) {
	cfg := config.Default(".")
	opts, err := ResolveProfile(cfg, "si", nil)
	if err != nil {
		t.Fatalf("default profile should be valid: %v", err)
	}
	chain, err := BuildFilterChain(opts, 24000)
	if err != nil || chain == "" {
		t.Fatalf("expected non-empty filter chain, got %q err=%v", chain, err)
	}

	badCfg := config.Default(".")
	vp := badCfg.Postprocess.Voices["si"]
	vp.Threshold = 0.5 // out of [0.02, 0.08]
	badCfg.Postprocess.Voices["si"] = vp
	if _, err := ResolveProfile(badCfg, "si", nil); err == nil {
		t.Fatal("expected out-of-range threshold to fail")
	}
}

func TestFindFFmpegCache(t *testing.T) {
	ResetFFmpegCache()
	defer ResetFFmpegCache()

	dir := t.TempDir()
	fakeBin := filepath.Join(dir, "ffmpeg-fake.exe")
	if err := os.WriteFile(fakeBin, []byte("stub"), 0o755); err != nil {
		t.Fatalf("write fake ffmpeg: %v", err)
	}
	cfg := config.Default(dir)
	cfg.Paths.FFmpegBin = fakeBin

	if got := FindFFmpeg(cfg); got != fakeBin {
		t.Fatalf("FindFFmpeg cold miss: want %q, got %q", fakeBin, got)
	}
	// Remove file on disk: within 60s TTL hot cache hit must still return cached path without os.Stat.
	if err := os.Remove(fakeBin); err != nil {
		t.Fatalf("remove fake ffmpeg: %v", err)
	}
	if got := FindFFmpeg(cfg); got != fakeBin {
		t.Fatalf("FindFFmpeg hot cache hit expected %q, got %q", fakeBin, got)
	}
	// Expire entry and verify refresh re-runs os.Stat and drops missing file.
	ffmpegCacheMu.Lock()
	key := ffmpegCacheKey{bin: fakeBin, root: dir}
	entry := ffmpegCache[key]
	entry.checkedAt = time.Now().Add(-2 * ffmpegCacheTTL)
	ffmpegCache[key] = entry
	ffmpegCacheMu.Unlock()

	if got := FindFFmpeg(cfg); got == fakeBin {
		t.Fatalf("expected expired cache refresh to drop deleted binary %q", fakeBin)
	}
}

func TestPolishAndTranscodePCMFastPaths(t *testing.T) {
	cfg := config.Default(t.TempDir())
	cfg.Postprocess.Enabled = false

	samples := make([]float64, 2400) // 100ms at 24kHz
	for i := range samples {
		samples[i] = 0.4 * math.Sin(2*math.Pi*440*float64(i)/24000)
	}
	pcm := Float64ToS16LE(samples)
	disabled := false

	// Fast path 1: raw PCM with postprocess disabled -> zero FFmpeg, returns same slice.
	outPCM, mime, meta, err := PolishAndTranscodePCM(context.Background(), pcm, 24000, "pcm", cfg, "si", &disabled)
	if err != nil {
		t.Fatalf("PCM fast path failed: %v", err)
	}
	if mime != "audio/pcm" || meta.Enabled || !bytes.Equal(outPCM, pcm) {
		t.Fatalf("unexpected PCM fast path result: mime=%q enabled=%v len=%d", mime, meta.Enabled, len(outPCM))
	}

	// Fast path 2: WAV with postprocess disabled -> zero FFmpeg, exact RIFF/WAVE header.
	outWAV, mime, meta, err := PolishAndTranscodePCM(context.Background(), pcm, 24000, "wav", cfg, "si", &disabled)
	if err != nil {
		t.Fatalf("WAV fast path failed: %v", err)
	}
	if mime != "audio/wav" || meta.Enabled {
		t.Fatalf("unexpected WAV fast path result: mime=%q enabled=%v", mime, meta.Enabled)
	}
	wf, err := ParseWAVHeader(outWAV)
	if err != nil || wf.SampleRate != 24000 || wf.DataSize != uint32(len(pcm)) {
		t.Fatalf("invalid fast-path WAV header: %+v err=%v", wf, err)
	}
}

func TestPolishAndTranscodePCMWithRealFFmpeg(t *testing.T) {
	const realFFmpeg = `D:\AICode\Siyin-Runtime\tools\ffmpeg\ffmpeg.exe`
	if _, err := os.Stat(realFFmpeg); err != nil {
		t.Skipf("real FFmpeg not present at %s: %v", realFFmpeg, err)
	}
	ResetFFmpegCache()
	defer ResetFFmpegCache()

	cfg := config.Default(t.TempDir())
	cfg.Paths.FFmpegBin = realFFmpeg

	// Verify AvailableFormats caching and defensive copy.
	fmts1 := AvailableFormats(realFFmpeg)
	if len(fmts1) < 6 {
		t.Fatalf("expected rich FFmpeg formats, got %v", fmts1)
	}
	fmts1[0] = "mutated"
	fmts2 := AvailableFormats(realFFmpeg)
	if fmts2[0] != "wav" {
		t.Fatalf("AvailableFormats cache was mutated by caller: %v", fmts2)
	}

	// Build 1.0s of 24kHz mono 440Hz tone.
	samples := make([]float64, 24000)
	for i := range samples {
		samples[i] = 0.35 * math.Sin(2*math.Pi*440*float64(i)/24000)
	}
	pcm := Float64ToS16LE(samples)

	enabled := true
	disabled := false
	formats := []struct {
		name  string
		mime  string
		check func([]byte) bool
	}{
		{"pcm", "audio/pcm", func(b []byte) bool { return len(b) > 1000 && len(b)%2 == 0 }},
		{"wav", "audio/wav", func(b []byte) bool {
			wf, err := ParseWAVHeader(b)
			return err == nil && wf.SampleRate == 24000 && wf.DataSize > 0 && wf.DataSize != 0xFFFFFFFF
		}},
		{"mp3", "audio/mpeg", func(b []byte) bool {
			return len(b) > 256 && (bytes.HasPrefix(b, []byte("ID3")) || (b[0] == 0xFF && (b[1]&0xE0) == 0xE0))
		}},
		{"opus", "audio/opus", func(b []byte) bool { return bytes.HasPrefix(b, []byte("OggS")) }},
		{"ogg", "audio/ogg", func(b []byte) bool { return bytes.HasPrefix(b, []byte("OggS")) }},
		{"flac", "audio/flac", func(b []byte) bool { return bytes.HasPrefix(b, []byte("fLaC")) }},
		{"aac", "audio/aac", func(b []byte) bool { return len(b) > 128 && b[0] == 0xFF && (b[1]&0xF0) == 0xF0 }},
		{"m4a", "audio/mp4", func(b []byte) bool { return len(b) > 256 && bytes.Contains(b[:32], []byte("ftyp")) }},
	}

	for _, tc := range formats {
		for _, pp := range []*bool{&disabled, &enabled} {
			out, mime, meta, err := PolishAndTranscodePCM(context.Background(), pcm, 24000, tc.name, cfg, "si", pp)
			if err != nil {
				t.Fatalf("PolishAndTranscodePCM(%s, pp=%v) failed: %v", tc.name, *pp, err)
			}
			if mime != tc.mime {
				t.Fatalf("format %s mime: want %q, got %q", tc.name, tc.mime, mime)
			}
			if meta.Enabled != *pp {
				t.Fatalf("format %s meta.Enabled: want %v, got %v", tc.name, *pp, meta.Enabled)
			}
			if !tc.check(out) {
				t.Fatalf("format %s (pp=%v) failed container check (len=%d)", tc.name, *pp, len(out))
			}
		}
	}

	// Verify piped PolishPCM produces non-empty aligned PCM with metadata.
	polished, meta, err := PolishPCM(context.Background(), pcm, 24000, cfg, "si", &enabled)
	if err != nil || !meta.Enabled || len(polished) == 0 || len(polished)%2 != 0 {
		t.Fatalf("piped PolishPCM failed: len=%d meta=%+v err=%v", len(polished), meta, err)
	}

	// Measure real FFmpeg 1-pass fused pipe (PolishAndTranscodePCM -> mp3) vs
	// legacy 2-pass disk WAV (WriteWAVFile + PolishFile + ReadFile + TranscodePCM -> mp3).
	const iters = 5
	t1 := time.Now()
	for i := 0; i < iters; i++ {
		if _, _, _, err := PolishAndTranscodePCM(context.Background(), pcm, 24000, "mp3", cfg, "si", &enabled); err != nil {
			t.Fatalf("1-pass mp3 failed: %v", err)
		}
	}
	onePassAvg := time.Since(t1) / iters

	t2 := time.Now()
	for i := 0; i < iters; i++ {
		tmpDir := t.TempDir()
		rawWAV := filepath.Join(tmpDir, "raw.wav")
		polWAV := filepath.Join(tmpDir, "pol.wav")
		if err := WriteWAVFile(rawWAV, 24000, pcm); err != nil {
			t.Fatalf("WriteWAVFile: %v", err)
		}
		if _, err := PolishFile(context.Background(), rawWAV, polWAV, 24000, cfg, "si", &enabled); err != nil {
			t.Fatalf("PolishFile: %v", err)
		}
		raw, err := os.ReadFile(polWAV)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		wf, err := ParseWAVHeader(raw)
		if err != nil {
			t.Fatalf("ParseWAVHeader: %v", err)
		}
		if _, _, err := TranscodePCM(context.Background(), raw[wf.DataOffset:], 24000, "mp3", cfg); err != nil {
			t.Fatalf("TranscodePCM: %v", err)
		}
	}
	twoPassAvg := time.Since(t2) / iters
	t.Logf("FFmpeg real timing (1s 24kHz -> polished MP3, avg of %d): 1-pass piped=%v vs 2-pass disk=%v (speedup=%.2fx)",
		iters, onePassAvg, twoPassAvg, float64(twoPassAvg)/float64(onePassAvg))
}

func TestResamplerGeneralRatio48kTo16k(t *testing.T) {
	const srcSR = 48000
	const outSR = 16000
	const n = 4800 // 100ms
	in := make([]float64, n)
	for i := range in {
		in[i] = math.Sin(2.0 * math.Pi * 1000.0 * float64(i) / srcSR)
	}
	r := NewResampler(srcSR, outSR)
	out := r.Convert(in, true)
	if len(out) < 1500 || len(out) > 1650 {
		t.Fatalf("unexpected 48k->16k output length: %d", len(out))
	}
	mid := out[100 : len(out)-100]
	var sumSq float64
	for _, v := range mid {
		sumSq += v * v
	}
	rms := math.Sqrt(sumSq / float64(len(mid)))
	if math.Abs(rms-math.Sqrt(0.5)) > 0.03 {
		t.Fatalf("1kHz passband gain drifted at 48k->16k: RMS=%f (want ~0.707)", rms)
	}
}

func BenchmarkResampler48kTo24k(b *testing.B) {
	// 1 second of 48 kHz mono audio fed in 4800-sample (100ms) streaming chunks.
	const srcSR = 48000
	const outSR = 24000
	in := make([]float64, srcSR)
	for i := range in {
		in[i] = 0.5*math.Sin(2.0*math.Pi*1000.0*float64(i)/srcSR) +
			0.25*math.Sin(2.0*math.Pi*18000.0*float64(i)/srcSR)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := NewResampler(srcSR, outSR)
		for pos := 0; pos < len(in); pos += 4800 {
			end := min(pos+4800, len(in))
			_ = r.Convert(in[pos:end], end == len(in))
		}
	}
}

func BenchmarkFindFFmpeg(b *testing.B) {
	cfg := config.Default(b.TempDir())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FindFFmpeg(cfg)
	}
}

func BenchmarkWAVEncode(b *testing.B) {
	// 1 second of 24 kHz mono float64 samples -> s16le PCM + 44-byte WAV header.
	samples := make([]float64, 24000)
	for i := range samples {
		samples[i] = 0.5 * math.Sin(2.0*math.Pi*440.0*float64(i)/24000.0)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pcm := Float64ToS16LE(samples)
		out := make([]byte, 44+len(pcm))
		copy(out[:44], WAVHeader(24000, 1, 16, uint32(len(pcm))))
		copy(out[44:], pcm)
	}
}
