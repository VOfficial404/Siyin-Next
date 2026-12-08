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

	"github.com/Arutoria2024/Siyin-Next/internal/config"
)

var postprocessMu sync.Mutex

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
func FindFFmpeg(cfg *config.Config) string {
	if cfg != nil {
		if cfg.Paths.FFmpegBin != "" {
			if _, err := os.Stat(cfg.Paths.FFmpegBin); err == nil {
				return cfg.Paths.FFmpegBin
			}
		}
		name := "ffmpeg"
		if runtime.GOOS == "windows" {
			name = "ffmpeg.exe"
		}
		if cfg.AppRoot != "" {
			cand := filepath.Join(cfg.AppRoot, "tools", "ffmpeg", name)
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return ""
}

// ExportCodec maps user-facing output formats to FFmpeg codecs and MIME types.
type FormatSpec struct {
	Codec    string
	MIME     string
	Bitrate  string
	Format   string
	Ext      string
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
func AvailableFormats(ffmpegBin string) []string {
	out := []string{"wav", "pcm"}
	if ffmpegBin == "" {
		return out
	}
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
		spec := SupportedFormats[fmtName]
		if spec.Codec != "" && regexp.MustCompile(`\b`+regexp.QuoteMeta(spec.Codec)+`\b`).MatchString(text) {
			out = append(out, fmtName)
		}
	}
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

	postprocessMu.Lock()
	defer postprocessMu.Unlock()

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

// PolishPCM finishes raw s16le mono PCM via temporary WAV files.
func PolishPCM(ctx context.Context, pcm []byte, sampleRate int, cfg *config.Config, voice string, explicitEnabled *bool) ([]byte, PostprocessMetadata, error) {
	opts, err := ResolveProfile(cfg, voice, explicitEnabled)
	if err != nil {
		return nil, PostprocessMetadata{}, err
	}
	if !opts.Enabled {
		return pcm, PostprocessMetadata{Enabled: false}, nil
	}
	scratch := ""
	if cfg != nil {
		scratch = cfg.Postprocess.ScratchDir
	}
	tmpDir, err := os.MkdirTemp(scratch, "siyin-polish-*")
	if err != nil {
		return nil, PostprocessMetadata{}, err
	}
	defer os.RemoveAll(tmpDir)

	src := filepath.Join(tmpDir, "raw.wav")
	dst := filepath.Join(tmpDir, "processed.wav")
	if err := WriteWAVFile(src, sampleRate, pcm); err != nil {
		return nil, PostprocessMetadata{}, err
	}
	meta, err := PolishFile(ctx, src, dst, sampleRate, cfg, voice, explicitEnabled)
	if err != nil {
		return nil, PostprocessMetadata{}, err
	}
	raw, err := os.ReadFile(dst)
	if err != nil {
		return nil, PostprocessMetadata{}, err
	}
	wf, err := ParseWAVHeader(raw)
	if err != nil {
		return nil, PostprocessMetadata{}, err
	}
	return raw[wf.DataOffset:], meta, nil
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
	if format == "pcm" {
		return pcm, spec.MIME, nil
	}
	if format == "wav" {
		out := make([]byte, 44+len(pcm))
		copy(out[:44], WAVHeader(sampleRate, 1, 16, uint32(len(pcm))))
		copy(out[44:], pcm)
		return out, spec.MIME, nil
	}

	ffmpeg := FindFFmpeg(cfg)
	if ffmpeg == "" {
		return nil, "", fmt.Errorf("format %q requires FFmpeg", format)
	}

	// Container formats like m4a/mp4 need seekable output, so use temp file for m4a.
	if format == "m4a" {
		tmpDir, err := os.MkdirTemp("", "siyin-enc-*")
		if err != nil {
			return nil, "", err
		}
		defer os.RemoveAll(tmpDir)
		inWAV := filepath.Join(tmpDir, "in.wav")
		outFile := filepath.Join(tmpDir, "out.m4a")
		if err := WriteWAVFile(inWAV, sampleRate, pcm); err != nil {
			return nil, "", err
		}
		if err := TranscodeFile(ctx, inWAV, outFile, "m4a", cfg); err != nil {
			return nil, "", err
		}
		b, err := os.ReadFile(outFile)
		return b, spec.MIME, err
	}

	args := []string{
		"-v", "error", "-nostdin",
		"-f", "s16le", "-ar", fmt.Sprintf("%d", sampleRate), "-ac", "1", "-i", "pipe:0",
		"-c:a", spec.Codec,
		"-threads", "2",
	}
	if spec.Bitrate != "" {
		args = append(args, "-b:a", spec.Bitrate)
	}
	args = append(args, "-f", spec.Format, "pipe:1")

	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, ffmpeg, args...)
	hideWindow(cmd)
	cmd.Stdin = bytes.NewReader(pcm)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, "", fmt.Errorf("ffmpeg transcode (%s) failed: %s (%w)", format, strings.TrimSpace(stderr.String()), err)
	}
	return stdout.Bytes(), spec.MIME, nil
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
