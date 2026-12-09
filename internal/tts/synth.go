package tts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/audio"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
)

// RecentStat captures metrics for one synthesis call.
type RecentStat struct {
	State   string   `json:"state"`
	QueueMs int64    `json:"queue_ms"`
	FirstMs *int64   `json:"first_ms"`
	TotalMs int64    `json:"total_ms"`
	AudioS  float64  `json:"audio_s"`
	RTF     *float64 `json:"rtf"`
	Time    int64    `json:"time"`
}

// StatsSnapshot is exposed via /v1/health and MCP tts_status.
type StatsSnapshot struct {
	Requests        int64        `json:"requests"`
	Segments        int64        `json:"segments"`
	RunawaySegments int64        `json:"runaway_segments"`
	Errors          int64        `json:"errors"`
	UptimeS         float64      `json:"uptime_s"`
	Recent          []RecentStat `json:"recent"`
}

// Stats tracks thread-safe runtime synthesis telemetry.
type Stats struct {
	mu       sync.Mutex
	requests int64
	segments int64
	runaway  int64
	errors   int64
	started  time.Time
	recent   []RecentStat
}

func NewStats() *Stats {
	return &Stats{started: time.Now()}
}

func (s *Stats) Snapshot() StatsSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	recent := make([]RecentStat, len(s.recent))
	copy(recent, s.recent)
	return StatsSnapshot{
		Requests:        s.requests,
		Segments:        s.segments,
		RunawaySegments: s.runaway,
		Errors:          s.errors,
		UptimeS:         math.Round(time.Since(s.started).Seconds()*10) / 10,
		Recent:          recent,
	}
}

func (s *Stats) recordRecent(r RecentStat) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.recent) >= 50 {
		s.recent = append(s.recent[1:], r)
	} else {
		s.recent = append(s.recent, r)
	}
}

// SynthRequest parameterizes a synthesis call.
type SynthRequest struct {
	Text            string
	Voice           string
	Speed           float64
	SampleRate      int
	PauseMs         *int
	SampleSteps     int
	TextLang        string
	Postprocess     *bool
	SkipPostprocess bool // skip PolishPCM so caller can run fused 1-pass PolishAndTranscodePCM
}

// SegmentBackend abstracts the upstream engine for unit testing with mock backends.
type SegmentBackend interface {
	StreamSegment(ctx context.Context, text, voice string, speed float64, sampleSteps int, textLang string, emit func(raw48k []byte) error) error
	Health(ctx context.Context) (EngineHealth, error)
	Models(ctx context.Context) (map[string]any, error)
	ReloadVoice(ctx context.Context, voice string) (map[string]any, error)
}

// Synthesizer orchestrates segmentation, pipelined streaming (max_inflight=2),
// anti-aliased resampling, lead-silence trim, fade-in/out, and GPU mutex serialization.
type Synthesizer struct {
	mu        sync.RWMutex
	cfg       *config.Config
	segmenter *Segmenter
	backend   SegmentBackend
	stats     *Stats
	lockName  string
}

// NewSynthesizer creates a Synthesizer backed by the configured gsv.cpp EngineClient.
func NewSynthesizer(cfg *config.Config, backend SegmentBackend) *Synthesizer {
	if backend == nil {
		backend = NewEngineClient(cfg)
	}
	return &Synthesizer{
		cfg: cfg,
		segmenter: NewSegmenter(
			cfg.Segment.FirstMin, cfg.Segment.FirstMax,
			cfg.Segment.ChunkMin, cfg.Segment.ChunkMax,
			cfg.Segment.TailSlack,
		),
		backend:  backend,
		stats:    NewStats(),
		lockName: `Local\SiVoiceInference`,
	}
}

// Stats returns the live telemetry tracker.
func (s *Synthesizer) Stats() *Stats { return s.stats }

// Backend returns the underlying engine backend.
func (s *Synthesizer) Backend() SegmentBackend { return s.backend }

// Config returns the current config snapshot.
func (s *Synthesizer) Config() *config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// UpdateConfig hot-reloads configuration without restarting the process.
func (s *Synthesizer) UpdateConfig(cfg *config.Config) {
	s.mu.Lock()
	s.cfg = cfg
	s.segmenter = NewSegmenter(
		cfg.Segment.FirstMin, cfg.Segment.FirstMax,
		cfg.Segment.ChunkMin, cfg.Segment.ChunkMax,
		cfg.Segment.TailSlack,
	)
	if _, ok := s.backend.(*EngineClient); ok {
		s.backend = NewEngineClient(cfg)
	}
	s.mu.Unlock()
}

type segJob struct {
	index   int
	text    string
	final   bool
	chunks  chan []byte
	err     error
	audioS  float64
	runaway bool
}

// Stream synthesizes req and streams ordered s16le mono PCM chunks to onChunk.
func (s *Synthesizer) Stream(ctx context.Context, req SynthRequest, onChunk func([]byte) error) error {
	queuedAt := time.Now()
	unlock, err := AcquireGPULock(ctx, s.lockName)
	if err != nil {
		return err
	}
	defer unlock()

	cfg := s.Config()
	sr := req.SampleRate
	if sr == 0 {
		sr = cfg.Audio.SampleRate
	}
	if sr != 24000 && sr != 48000 {
		return fmt.Errorf("sample_rate must be 24000 or 48000, got %d", sr)
	}
	if _, err := ValidateLanguage(req.TextLang); err != nil {
		return err
	}

	segs := s.segmenter.Split(req.Text)
	if len(segs) == 0 {
		return errors.New("empty text")
	}

	s.stats.mu.Lock()
	s.stats.requests++
	s.stats.segments += int64(len(segs))
	s.stats.mu.Unlock()

	start := time.Now()
	var firstAt time.Time
	totalBytes := 0
	state := "completed"

	defer func() {
		elapsed := time.Since(start)
		audioS := float64(totalBytes) / float64(sr*2)
		var firstMs *int64
		if !firstAt.IsZero() {
			v := firstAt.Sub(start).Milliseconds()
			firstMs = &v
		}
		var rtf *float64
		if audioS > 0 {
			v := math.Round((elapsed.Seconds()/audioS)*1000) / 1000
			rtf = &v
		}
		s.stats.recordRecent(RecentStat{
			State:   state,
			QueueMs: start.Sub(queuedAt).Milliseconds(),
			FirstMs: firstMs,
			TotalMs: elapsed.Milliseconds(),
			AudioS:  math.Round(audioS*1000) / 1000,
			RTF:     rtf,
			Time:    time.Now().Unix(),
		})
	}()

	pauseMs := cfg.Audio.SegmentPauseMs
	if req.PauseMs != nil {
		pauseMs = *req.PauseMs
	}
	maxInflight := cfg.Audio.MaxInflight
	if maxInflight < 1 {
		maxInflight = 1
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Bounded buffer per segment (approx max_queued_bytes / 4096 chunks).
	chanCap := max(cfg.Audio.MaxQueuedBytes/4096, 16)
	jobs := make([]*segJob, len(segs))
	for i, seg := range segs {
		jobs[i] = &segJob{
			index:  i,
			text:   seg,
			final:  i == len(segs)-1,
			chunks: make(chan []byte, chanCap),
		}
	}

	sem := make(chan struct{}, maxInflight)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for _, job := range jobs {
			select {
			case sem <- struct{}{}:
			case <-runCtx.Done():
				close(job.chunks)
				continue
			}
			wg.Add(1)
			go func(j *segJob) {
				defer wg.Done()
				defer func() { <-sem }()
				defer close(j.chunks)
				s.runSegment(runCtx, cfg, j, req, sr)
			}(job)
		}
	}()

	var streamErr error
	for _, job := range jobs {
		for chunk := range job.chunks {
			if len(chunk) == 0 {
				continue
			}
			if firstAt.IsZero() {
				firstAt = time.Now()
			}
			totalBytes += len(chunk)
			if err := onChunk(chunk); err != nil {
				streamErr = err
				cancel()
				break
			}
		}
		if streamErr != nil {
			break
		}
		if job.err != nil {
			streamErr = job.err
			cancel()
			break
		}
		if pauseMs > 0 && !job.final {
			sil := audio.SilencePCM(pauseMs, sr)
			totalBytes += len(sil)
			if err := onChunk(sil); err != nil {
				streamErr = err
				cancel()
				break
			}
		}
	}

	cancel()
	// Drain any blocked producers so goroutines exit cleanly.
	for _, job := range jobs {
		for range job.chunks {
		}
	}
	wg.Wait()

	if streamErr != nil {
		if errors.Is(streamErr, context.Canceled) {
			state = "cancelled"
		} else {
			state = "failed"
		}
		return streamErr
	}
	if totalBytes == 0 {
		state = "failed"
		return errors.New("synthesis produced 0 bytes")
	}
	return nil
}

func (s *Synthesizer) runSegment(ctx context.Context, cfg *config.Config, job *segJob, req SynthRequest, outSR int) {
	var resampler *audio.Resampler
	if outSR != audio.SrcSampleRate {
		resampler = audio.NewResampler(audio.SrcSampleRate, outSR)
	}

	fadeIn := outSR * cfg.Audio.FadeMs / 1000
	fadeOut := outSR * cfg.Audio.FadeMs / 1000
	seam := outSR * cfg.Audio.SeamFadeMs / 1000
	leadCap := outSR * cfg.Audio.LeadTrimMs / 1000
	leadWin := max(1, outSR/100)

	var leadBuf []float64
	leadDone := cfg.Audio.LeadTrimMs <= 0
	faded := 0
	framesTotal := 0
	var carry []byte

	emitFrames := func(frames []float64, final bool) error {
		if len(frames) == 0 {
			return nil
		}
		nFade := seam
		if job.index == 0 {
			nFade = fadeIn
		}
		if faded < nFade {
			take := min(nFade-faded, len(frames))
			cp := make([]float64, len(frames))
			copy(cp, frames)
			for i := 0; i < take; i++ {
				ramp := 0.5 * (1.0 - math.Cos(math.Pi*float64(i+faded)/float64(nFade)))
				cp[i] *= ramp
			}
			frames = cp
			faded += take
		}
		if final && fadeOut > 0 {
			take := min(fadeOut, len(frames))
			cp := make([]float64, len(frames))
			copy(cp, frames)
			startIdx := len(cp) - take
			for i := 0; i < take; i++ {
				ramp := 0.5 * (1.0 + math.Cos(math.Pi*float64(i)/float64(take)))
				cp[startIdx+i] *= ramp
			}
			frames = cp
		}
		framesTotal += len(frames)
		job.audioS = float64(framesTotal) / float64(outSR)
		pcm := audio.Float64ToS16LE(frames)
		select {
		case job.chunks <- pcm:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	feed := func(frames []float64, final bool) error {
		if len(frames) == 0 {
			if final && !leadDone {
				leadDone = true
				buf := leadBuf
				leadBuf = nil
				return emitFrames(buf, true)
			}
			return nil
		}
		if !leadDone {
			leadBuf = append(leadBuf, frames...)
			limit := min(len(leadBuf), leadCap)
			onset := -1
			for i := 0; i+leadWin <= limit; i += leadWin {
				var sumSq float64
				for j := i; j < i+leadWin; j++ {
					sumSq += leadBuf[j] * leadBuf[j]
				}
				rms := math.Sqrt(sumSq / float64(leadWin))
				if rms >= 0.02 {
					onset = i
					break
				}
			}
			if onset >= 0 {
				buf := leadBuf[onset:]
				leadBuf = nil
				leadDone = true
				return emitFrames(buf, final)
			}
			if len(leadBuf) >= leadCap || final {
				buf := leadBuf
				leadBuf = nil
				leadDone = true
				return emitFrames(buf, final)
			}
			return nil
		}
		return emitFrames(frames, final)
	}

	err := s.backend.StreamSegment(ctx, job.text, req.Voice, req.Speed, req.SampleSteps, req.TextLang, func(raw []byte) error {
		if len(carry) > 0 {
			merged := make([]byte, len(carry)+len(raw))
			copy(merged, carry)
			copy(merged[len(carry):], raw)
			raw = merged
			carry = nil
		}
		even := len(raw) &^ 1
		if even < len(raw) {
			carry = append([]byte(nil), raw[even:]...)
		}
		if even == 0 {
			return nil
		}
		samples := audio.S16LEToFloat64(raw[:even])
		if resampler != nil {
			samples = resampler.Convert(samples, false)
		}
		return feed(samples, false)
	})
	if err != nil {
		job.err = err
		s.stats.mu.Lock()
		s.stats.errors++
		s.stats.mu.Unlock()
		return
	}
	if len(carry) > 0 {
		job.err = errors.New("odd trailing byte from engine")
		s.stats.mu.Lock()
		s.stats.errors++
		s.stats.mu.Unlock()
		return
	}

	// Flush resampler and lead buffer.
	if resampler != nil {
		tail := resampler.Convert(nil, true)
		if err := feed(tail, true); err != nil {
			job.err = err
			return
		}
	} else {
		if err := feed(nil, true); err != nil {
			job.err = err
			return
		}
	}

	expectedS := math.Max(0.6, float64(len([]rune(job.text)))/cfg.Audio.CharsPerSec)
	if job.audioS > expectedS*2.0+1.5 {
		job.runaway = true
		s.stats.mu.Lock()
		s.stats.runaway++
		s.stats.mu.Unlock()
	}
}

// Synthesize synthesizes the full text into a single PCM buffer and optionally
// runs FFmpeg speech finishing (breath suppression + EQ).
func (s *Synthesizer) Synthesize(ctx context.Context, req SynthRequest) ([]byte, audio.PostprocessMetadata, error) {
	cfg := s.Config()
	sr := req.SampleRate
	if sr == 0 {
		sr = cfg.Audio.SampleRate
	}
	var buf bytes.Buffer
	if err := s.Stream(ctx, req, func(chunk []byte) error {
		_, err := buf.Write(chunk)
		return err
	}); err != nil {
		return nil, audio.PostprocessMetadata{}, err
	}
	if req.SkipPostprocess {
		return buf.Bytes(), audio.PostprocessMetadata{Enabled: false}, nil
	}
	voice := req.Voice
	if voice == "" {
		voice = cfg.DefaultVoice
	}
	return audio.PolishPCM(ctx, buf.Bytes(), sr, cfg, voice, req.Postprocess)
}
