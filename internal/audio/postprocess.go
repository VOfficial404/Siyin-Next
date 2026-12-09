package audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/config"
)

var (
	// postprocessSem bounds concurrent FFmpeg finishing/transcoding jobs across
	// multi-core servers without serializing them behind a single global mutex.
	postprocessSem = make(chan struct{}, max(2, min(4, runtime.NumCPU()/2)))

	ffmpegCacheMu sync.RWMutex
	ffmpegCache   = make(map[ffmpegCacheKey]ffmpegCacheEntry)

	formatsCacheMu sync.RWMutex
	formatsCache   = make(map[string][]string)

	encoderRegexes = map[string]*regexp.Regexp{
		"mp3":  regexp.MustCompile(`\blibmp3lame\b`),
		"opus": regexp.MustCompile(`\blibopus\b`),
		"ogg":  regexp.MustCompile(`\blibopus\b`),
		"flac": regexp.MustCompile(`\bflac\b`),
		"aac":  regexp.MustCompile(`\baac\b`),
		"m4a":  regexp.MustCompile(`\baac\b`),
	}
)

const ffmpegCacheTTL = 60 * time.Second

type ffmpegCacheKey struct {
	bin  string
	root string
}

type ffmpegCacheEntry struct {
	path      string
	checkedAt time.Time
}

func acquirePostprocessSlot(ctx context.Context) error {
	select {
	case postprocessSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func releasePostprocessSlot() {
	<-postprocessSem
}

// ResetFFmpegCache clears cached FFmpeg discovery and encoder probe entries.
func ResetFFmpegCache() {
	ffmpegCacheMu.Lock()
	clear(ffmpegCache)
	ffmpegCacheMu.Unlock()

	formatsCacheMu.Lock()
	clear(formatsCache)
	formatsCacheMu.Unlock()
}

// PostprocessMetadata records finishing parameters and elapsed duration.
type PostprocessMetadata struct {
	Enabled   bool                      `json:"enabled"`
	Profile   config.PostprocessOptions `json:"profile,omitempty"`
	Filters   string                    `json:"filters,omitempty"`
	ElapsedMs int64                     `json:"elapsed_ms"`
}

// ResolveProfile merges defaults, global config, voice override, and explicit enable flag,
// enforcing bounded DSP parameters identical to Siyin v1.1.0.
func ResolveProfile(cfg *config.Config, voice string, explicitEnabled *bool) (config.PostprocessOptions, error) {
	res := config.DefaultPostprocessOptions()
	if cfg != nil {
		pp := cfg.Postprocess
		// Apply global overrides when configured.
		res.Enabled = pp.Enabled
		res.BreathGuard = pp.BreathGuard
		res.EQ = pp.EQ
		if pp.Threshold != 0 {
			res.Threshold = pp.Threshold
		}
		if pp.Ratio != 0 {
			res.Ratio = pp.Ratio
		}
		if pp.Attack != 0 {
			res.Attack = pp.Attack
		}
		if pp.Release != 0 {
			res.Release = pp.Release
		}
		if pp.Range != 0 {
			res.Range = pp.Range
		}
		if pp.NR != 0 {
			res.NR = pp.NR
		}
		if pp.NF != 0 {
			res.NF = pp.NF
		}
		if voice == "" {
			voice = cfg.DefaultVoice
		}
		if vp, ok := pp.Voices[voice]; ok {
			if vp.Threshold != 0 {
				res.Threshold = vp.Threshold
			}
			if vp.Ratio != 0 {
				res.Ratio = vp.Ratio
			}
			if vp.Attack != 0 {
				res.Attack = vp.Attack
			}
			if vp.Release != 0 {
				res.Release = vp.Release
			}
			if vp.Range != 0 {
				res.Range = vp.Range
			}
			if vp.NR != 0 {
				res.NR = vp.NR
			}
			if vp.NF != 0 {
				res.NF = vp.NF
			}
			res.Enabled = vp.Enabled
			res.BreathGuard = vp.BreathGuard
			res.EQ = vp.EQ
		}
	}
	if explicitEnabled != nil {
		res.Enabled = *explicitEnabled
	}
	if err := validateBounds(res); err != nil {
		return res, err
	}
	res.Enabled = res.Enabled && (res.BreathGuard || res.EQ)
	return res, nil
}

func validateBounds(o config.PostprocessOptions) error {
	check := func(name string, v, lo, hi float64) error {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
			return fmt.Errorf("postprocess.%s out of range [%g, %g]: %g", name, lo, hi, v)
		}
		return nil
	}
	if err := check("threshold", o.Threshold, 0.02, 0.08); err != nil {
		return err
	}
	if err := check("ratio", o.Ratio, 1.0, 3.5); err != nil {
		return err
	}
	if err := check("attack", o.Attack, 3.0, 10.0); err != nil {
		return err
	}
	if err := check("release", o.Release, 100.0, 250.0); err != nil {
		return err
	}
	if err := check("range", o.Range, 0.35, 1.0); err != nil {
		return err
	}
	if err := check("nr", o.NR, 0.0, 12.0); err != nil {
		return err
	}
	if err := check("nf", o.NF, -60.0, -30.0); err != nil {
		return err
	}
	return nil
}

// BuildFilterChain constructs the bounded FFmpeg audio filter graph.
func BuildFilterChain(opts config.PostprocessOptions, sampleRate int) (string, error) {
	if sampleRate != 24000 && sampleRate != 48000 {
		return "", fmt.Errorf("sample_rate must be 24000 or 48000, got %d", sampleRate)
	}
	var chain []string
	if opts.BreathGuard {
		chain = append(chain,
			fmt.Sprintf("agate=threshold=%g:ratio=%g:attack=%g:release=%g:range=%g:detection=rms",
				opts.Threshold, opts.Ratio, opts.Attack, opts.Release, opts.Range),
			fmt.Sprintf("afftdn=nr=%g:nf=%g", opts.NR, opts.NF),
		)
	}
	if opts.EQ {
		deess := ".35"
		if sampleRate == 48000 {
			deess = ".4"
		}
		chain = append(chain,
			"highpass=f=80:poles=2",
			"equalizer=f=180:t=q:w=1.0:g=-2.5",
			"equalizer=f=420:t=q:w=1.0:g=-1.5",
			"equalizer=f=3200:t=q:w=1.2:g=2.0",
			"equalizer=f=7000:t=q:w=2.0:g=-2.0",
			"deesser=i="+deess+":m=0.5:f=0.5",
			"acompressor=threshold=-18dB:ratio=2.5:attack=8:release=180:makeup=2",
			"loudnorm=I=-16:TP=-1.5:LRA=11",
			"alimiter=limit=0.95:level=false",
		)
	}
	return strings.Join(chain, ","), nil
}

// FindFFmpeg locates the FFmpeg executable using config override, bundled app path, or PATH.
// Results are cached per (ffmpegBin, appRoot) for 60s to avoid repeated os.Stat/LookPath calls.
func FindFFmpeg(cfg *config.Config) string {
	var cfgBin, appRoot string
	if cfg != nil {
		cfgBin = cfg.Paths.FFmpegBin
		appRoot = cfg.AppRoot
	}
	key := ffmpegCacheKey{bin: cfgBin, root: appRoot}
	now := time.Now()

	ffmpegCacheMu.RLock()
	if entry, ok := ffmpegCache[key]; ok && now.Sub(entry.checkedAt) < ffmpegCacheTTL {
		ffmpegCacheMu.RUnlock()
		return entry.path
	}
	ffmpegCacheMu.RUnlock()

	resolved := resolveFFmpegUncached(cfgBin, appRoot)

	ffmpegCacheMu.Lock()
	ffmpegCache[key] = ffmpegCacheEntry{path: resolved, checkedAt: time.Now()}
	ffmpegCacheMu.Unlock()
	return resolved
}

func resolveFFmpegUncached(cfgBin, appRoot string) string {
	if cfgBin != "" {
		if _, err := os.Stat(cfgBin); err == nil {
			return cfgBin
		}
	}
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name = "ffmpeg.exe"
	}
	if appRoot != "" {
		cand := filepath.Join(appRoot, "tools", "ffmpeg", name)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		if _, serr := os.Stat(p); serr == nil {
			return p
		}
	}
	return ""
}

// ExportCodec maps user-facing output formats to FFmpeg codecs and MIME types.
type FormatSpec struct {
	Codec   string
	MIME    string
	Bitrate string
	Format  string
	Ext     string
}

var SupportedFormats = map[string]FormatSpec{
	"wav":  {Codec: "", MIME: "audio/wav", Format: "wav", Ext: "wav"},
	"pcm":  {Codec: "pcm_s16le", MIME: "audio/pcm", Format: "s16le", Ext: "pcm"},
	"mp3":  {Codec: "libmp3lame", MIME: "audio/mpeg", Bitrate: "192k", Format: "mp3", Ext: "mp3"},
	"opus": {Codec: "libopus", MIME: "audio/opus", Bitrate: "64k", Format: "ogg", Ext: "opus"},
	"ogg":  {Codec: "libopus", MIME: "audio/ogg", Bitrate: "64k", Format: "ogg", Ext: "ogg"},
	"flac": {Codec: "flac", MIME: "audio/flac", Format: "flac", Ext: "flac"},
	"aac":  {Codec: "aac", MIME: "audio/aac", Bitrate: "128k", Format: "adts", Ext: "aac"},
	"m4a":  {Codec: "aac", MIME: "audio/mp4", Bitrate: "128k", Format: "ipod", Ext: "m4a"},
}

// AvailableFormats probes FFmpeg encoders and returns currently supported export formats.
// Results are cached per resolved FFmpeg binary path so `ffmpeg -encoders` runs once.
func AvailableFormats(ffmpegBin string) []string {
	if ffmpegBin == "" {
		return []string{"wav", "pcm"}
	}
	formatsCacheMu.RLock()
	if cached, ok := formatsCache[ffmpegBin]; ok {
		formatsCacheMu.RUnlock()
		return append([]string(nil), cached...)
	}
	formatsCacheMu.RUnlock()

	out := []string{"wav", "pcm"}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegBin, "-hide_banner", "-encoders")
	hideWindow(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return out
	}
	text := string(raw)
	for _, fmtName := range []string{"mp3", "opus", "ogg", "flac", "aac", "m4a"} {
		if re := encoderRegexes[fmtName]; re != nil && re.MatchString(text) {
			out = append(out, fmtName)
		}
	}
	formatsCacheMu.Lock()
	formatsCache[ffmpegBin] = append([]string(nil), out...)
	formatsCacheMu.Unlock()
	return out
}

// PolishFile runs bounded CPU FFmpeg finishing on source WAV -> target WAV atomically.
// It never overwrites source.
func PolishFile(ctx context.Context, source, target string, sampleRate int, cfg *config.Config, voice string, explicitEnabled *bool) (PostprocessMetadata, error) {
	absSrc, _ := filepath.Abs(source)
	absDst, _ := filepath.Abs(target)
	if strings.EqualFold(absSrc, absDst) {
		return PostprocessMetadata{}, errors.New("raw audio must be preserved separately")
	}
	opts, err := ResolveProfile(cfg, voice, explicitEnabled)
	if err != nil {
		return PostprocessMetadata{}, err
	}
	if !opts.Enabled {
		if err := copyFileAtomic(source, target); err != nil {
			return PostprocessMetadata{}, err
		}
		return PostprocessMetadata{Enabled: false}, nil
	}
	chain, err := BuildFilterChain(opts, sampleRate)
	if err != nil {
		return PostprocessMetadata{}, err
	}
	ffmpeg := FindFFmpeg(cfg)
	if ffmpeg == "" {
		return PostprocessMetadata{}, errors.New("后处理需要 FFmpeg；原始音频已保留，可关闭后处理后重试")
	}
	start := time.Now()
	partial := target + ".processing"
	defer func() { _ = os.Remove(partial) }()

	args := []string{
		"-v", "error", "-nostdin", "-y",
		"-i", source,
		"-af", chain,
		"-ar", fmt.Sprintf("%d", sampleRate),
		"-ac", "1",
		"-c:a", "pcm_s16le",
		"-threads", "2",
		"-filter_threads", "2",
		"-f", "wav",
		partial,
	}

	if err := acquirePostprocessSlot(ctx); err != nil {
		return PostprocessMetadata{}, err
	}
	defer releasePostprocessSlot()

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, ffmpeg, args...)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 700 {
			msg = msg[len(msg)-700:]
		}
		return PostprocessMetadata{}, fmt.Errorf("后处理失败：%s (%w)", msg, err)
	}
	if err := os.Rename(partial, target); err != nil {
		return PostprocessMetadata{}, err
	}
	return PostprocessMetadata{
		Enabled:   true,
		Profile:   opts,
		Filters:   chain,
		ElapsedMs: time.Since(start).Milliseconds(),
	}, nil
}

// PolishAndTranscodePCM optionally runs FFmpeg speech finishing (breath suppression + EQ)
// and encodes raw s16le mono PCM to target format in a single fused FFmpeg pass.
// Zero temp files and zero disk I/O are used for pcm, wav, mp3, opus, ogg, flac, and aac.
func PolishAndTranscodePCM(ctx context.Context, pcm []byte, sampleRate int, format string, cfg *config.Config, voice string, explicitEnabled *bool) ([]byte, string, PostprocessMetadata, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "wav"
	}
	spec, ok := SupportedFormats[format]
	if !ok {
		return nil, "", PostprocessMetadata{}, fmt.Errorf("unsupported audio format: %s", format)
	}
	opts, err := ResolveProfile(cfg, voice, explicitEnabled)
	if err != nil {
		return nil, "", PostprocessMetadata{}, err
	}
	var chain string
	if opts.Enabled {
		chain, err = BuildFilterChain(opts, sampleRate)
		if err != nil {
			return nil, "", PostprocessMetadata{}, err
		}
	}
	return finishAndEncodePCM(ctx, pcm, sampleRate, format, spec, cfg, opts, chain)
}

func finishAndEncodePCM(ctx context.Context, pcm []byte, sampleRate int, format string, spec FormatSpec, cfg *config.Config, opts config.PostprocessOptions, chain string) ([]byte, string, PostprocessMetadata, error) {
	// Zero-FFmpeg fast paths when postprocess is disabled.
	if !opts.Enabled {
		if format == "pcm" {
			return pcm, spec.MIME, PostprocessMetadata{Enabled: false}, nil
		}
		if format == "wav" {
			return wrapWAV(sampleRate, pcm), spec.MIME, PostprocessMetadata{Enabled: false}, nil
		}
	}

	ffmpeg := FindFFmpeg(cfg)
	if ffmpeg == "" {
		if opts.Enabled {
			return nil, "", PostprocessMetadata{}, errors.New("后处理需要 FFmpeg；原始音频已保留，可关闭后处理后重试")
		}
		return nil, "", PostprocessMetadata{}, fmt.Errorf("format %q requires FFmpeg", format)
	}

	if err := acquirePostprocessSlot(ctx); err != nil {
		return nil, "", PostprocessMetadata{}, err
	}
	defer releasePostprocessSlot()

	start := time.Now()
	srStr := fmt.Sprintf("%d", sampleRate)
	args := []string{
		"-v", "error", "-nostdin",
		"-f", "s16le", "-ar", srStr, "-ac", "1", "-i", "pipe:0",
	}
	if opts.Enabled {
		args = append(args, "-af", chain, "-ar", srStr, "-ac", "1", "-filter_threads", "2")
	}

	// For WAV/PCM with postprocessing enabled, pipe raw s16le out of FFmpeg and wrap WAV
	// with an exact-size RIFF/WAVE header in memory (no temp files, no 0xFFFFFFFF header).
	if format == "wav" || format == "pcm" {
		args = append(args, "-c:a", "pcm_s16le", "-threads", "2", "-f", "s16le", "pipe:1")
		rawOut, err := runFFmpegPipe(ctx, ffmpeg, args, pcm, format, opts.Enabled)
		if err != nil {
			return nil, "", PostprocessMetadata{}, err
		}
		out := rawOut
		if format == "wav" {
			out = wrapWAV(sampleRate, rawOut)
		}
		return out, spec.MIME, makePostprocessMeta(opts, chain, start), nil
	}

	// M4A/MP4 containers need seekable output for standard faststart moov atoms:
	// still 1 FFmpeg pass (pipe raw PCM on stdin -> single temp output file).
	if format == "m4a" {
		scratch := ""
		if cfg != nil {
			scratch = cfg.Postprocess.ScratchDir
		}
		tmpDir, err := os.MkdirTemp(scratch, "siyin-m4a-*")
		if err != nil {
			return nil, "", PostprocessMetadata{}, err
		}
		defer os.RemoveAll(tmpDir)

		outFile := filepath.Join(tmpDir, "out.m4a")
		args = append(args, "-y", "-c:a", spec.Codec, "-b:a", spec.Bitrate, "-movflags", "+faststart", "-threads", "2", "-f", spec.Format, outFile)

		timeout := 5 * time.Minute
		if opts.Enabled {
			timeout = 10 * time.Minute
		}
		runCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		cmd := exec.CommandContext(runCtx, ffmpeg, args...)
		hideWindow(cmd)
		cmd.Stdin = bytes.NewReader(pcm)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return nil, "", PostprocessMetadata{}, formatFFmpegErr(format, opts.Enabled, stderr.String(), err)
		}
		encoded, err := os.ReadFile(outFile)
		if err != nil {
			return nil, "", PostprocessMetadata{}, err
		}
		return encoded, spec.MIME, makePostprocessMeta(opts, chain, start), nil
	}

	// Streamable compressed formats (mp3, opus, ogg, flac, aac): single stdin->stdout pipe.
	args = append(args, "-c:a", spec.Codec, "-threads", "2")
	if spec.Bitrate != "" {
		args = append(args, "-b:a", spec.Bitrate)
	}
	args = append(args, "-f", spec.Format, "pipe:1")

	encoded, err := runFFmpegPipe(ctx, ffmpeg, args, pcm, format, opts.Enabled)
	if err != nil {
		return nil, "", PostprocessMetadata{}, err
	}
	return encoded, spec.MIME, makePostprocessMeta(opts, chain, start), nil
}

func wrapWAV(sampleRate int, pcm []byte) []byte {
	out := make([]byte, 44+len(pcm))
	copy(out[:44], WAVHeader(sampleRate, 1, 16, uint32(len(pcm))))
	copy(out[44:], pcm)
	return out
}

func makePostprocessMeta(opts config.PostprocessOptions, chain string, start time.Time) PostprocessMetadata {
	if !opts.Enabled {
		return PostprocessMetadata{Enabled: false}
	}
	return PostprocessMetadata{
		Enabled:   true,
		Profile:   opts,
		Filters:   chain,
		ElapsedMs: time.Since(start).Milliseconds(),
	}
}

func runFFmpegPipe(ctx context.Context, ffmpeg string, args []string, stdinPCM []byte, format string, postprocess bool) ([]byte, error) {
	timeout := 5 * time.Minute
	if postprocess {
		timeout = 10 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, ffmpeg, args...)
	hideWindow(cmd)
	cmd.Stdin = bytes.NewReader(stdinPCM)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, formatFFmpegErr(format, postprocess, stderr.String(), err)
	}
	return stdout.Bytes(), nil
}

func formatFFmpegErr(format string, postprocess bool, stderrStr string, err error) error {
	msg := strings.TrimSpace(stderrStr)
	if len(msg) > 700 {
		msg = msg[len(msg)-700:]
	}
	if postprocess {
		return fmt.Errorf("后处理失败 (%s)：%s (%w)", format, msg, err)
	}
	return fmt.Errorf("ffmpeg transcode (%s) failed: %s (%w)", format, msg, err)
}

// PolishPCM finishes raw s16le mono PCM via a single piped FFmpeg pass (zero temp WAV disk I/O).
func PolishPCM(ctx context.Context, pcm []byte, sampleRate int, cfg *config.Config, voice string, explicitEnabled *bool) ([]byte, PostprocessMetadata, error) {
	out, _, meta, err := PolishAndTranscodePCM(ctx, pcm, sampleRate, "pcm", cfg, voice, explicitEnabled)
	return out, meta, err
}

// TranscodePCM converts raw mono 16-bit PCM bytes into the requested format
// (wav, pcm, mp3, opus, ogg, flac, aac, m4a). WAV & PCM work with zero external deps.
func TranscodePCM(ctx context.Context, pcm []byte, sampleRate int, format string, cfg *config.Config) ([]byte, string, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "wav"
	}
	spec, ok := SupportedFormats[format]
	if !ok {
		return nil, "", fmt.Errorf("unsupported audio format: %s", format)
	}
	out, mime, _, err := finishAndEncodePCM(ctx, pcm, sampleRate, format, spec, cfg, config.PostprocessOptions{Enabled: false}, "")
	return out, mime, err
}

// TranscodeFile converts a WAV file to target format on disk atomically.
func TranscodeFile(ctx context.Context, sourceWAV, targetPath, format string, cfg *config.Config) error {
	format = strings.ToLower(strings.TrimSpace(format))
	spec, ok := SupportedFormats[format]
	if !ok {
		return fmt.Errorf("unsupported export format: %s", format)
	}
	if format == "wav" {
		return copyFileAtomic(sourceWAV, targetPath)
	}
	ffmpeg := FindFFmpeg(cfg)
	if ffmpeg == "" {
		return errors.New("未找到 FFmpeg，无法导出该格式")
	}
	partial := targetPath + ".part"
	defer func() { _ = os.Remove(partial) }()

	args := []string{"-v", "error", "-nostdin", "-y", "-i", sourceWAV, "-c:a", spec.Codec, "-threads", "2"}
	if spec.Bitrate != "" {
		args = append(args, "-b:a", spec.Bitrate)
	}
	if format == "pcm" {
		args = append(args, "-f", "s16le")
	} else if spec.Format != "" && format != "m4a" {
		args = append(args, "-f", spec.Format)
	}
	args = append(args, partial)

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, ffmpeg, args...)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg export (%s) failed: %s (%w)", format, strings.TrimSpace(stderr.String()), err)
	}
	return os.Rename(partial, targetPath)
}

func copyFileAtomic(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dst + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// NormalizeToWAV24k converts any FFmpeg-supported input audio file into mono 24kHz s16le WAV.
func NormalizeToWAV24k(ctx context.Context, srcPath, dstWAV string, cfg *config.Config) error {
	ffmpeg := FindFFmpeg(cfg)
	if ffmpeg == "" {
		return errors.New("导入非 24k/48k 单声道 WAV 音频需要 FFmpeg")
	}
	partial := dstWAV + ".part"
	defer func() { _ = os.Remove(partial) }()
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, ffmpeg,
		"-v", "error", "-nostdin", "-y",
		"-i", srcPath,
		"-ac", "1", "-ar", "24000", "-c:a", "pcm_s16le",
		"-threads", "2", "-f", "wav", partial)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("音频导入转码失败：%s (%w)", strings.TrimSpace(stderr.String()), err)
	}
	return os.Rename(partial, dstWAV)
}
