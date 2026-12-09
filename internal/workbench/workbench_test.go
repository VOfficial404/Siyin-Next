package workbench

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/VOfficial404/Siyin-Next/internal/audio"
	"github.com/VOfficial404/Siyin-Next/internal/config"
	"github.com/VOfficial404/Siyin-Next/internal/tts"
)

type mockBackend struct {
	mu       sync.Mutex
	onStream func(ctx context.Context, text string) error
	calls    atomic.Int32
}

func (m *mockBackend) StreamSegment(ctx context.Context, text, voice string, speed float64, sampleSteps int, textLang string, emit func([]byte) error) error {
	m.calls.Add(1)
	m.mu.Lock()
	hook := m.onStream
	m.mu.Unlock()
	if hook != nil {
		if err := hook(ctx, text); err != nil {
			return err
		}
	}
	// Emit 100ms of 440Hz tone at 48kHz mono s16le.
	samples := make([]float64, 4800)
	for i := range samples {
		samples[i] = 0.5 * math.Sin(2*math.Pi*440*float64(i)/48000)
	}
	return emit(audio.Float64ToS16LE(samples))
}

func (m *mockBackend) Health(ctx context.Context) (tts.EngineHealth, error) {
	return tts.EngineHealth{OK: true, Voice: "si"}, nil
}

func (m *mockBackend) Models(ctx context.Context) (map[string]any, error) {
	return map[string]any{"current": "si"}, nil
}

func (m *mockBackend) ReloadVoice(ctx context.Context, voice string) (map[string]any, error) {
	return map[string]any{"ok": true, "voice": voice}, nil
}

func (m *mockBackend) setHook(fn func(ctx context.Context, text string) error) {
	m.mu.Lock()
	m.onStream = fn
	m.mu.Unlock()
}

func setupWorkbench(t *testing.T, mb *mockBackend) (*Service, *config.Config) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default(dir)
	cfg.Audio.LeadTrimMs = 0
	cfg.Audio.SegmentPauseMs = 0
	cfg.Postprocess.Enabled = false
	// Keep 1:1 mapping between workbench chunks (<=1800 runes) and synthesizer segments for fast deterministic tests.
	cfg.Segment.FirstMin = 1000
	cfg.Segment.FirstMax = 2000
	cfg.Segment.ChunkMin = 1000
	cfg.Segment.ChunkMax = 2000

	synth := tts.NewSynthesizer(cfg, mb)
	svc, err := Open(cfg, synth, nil)
	if err != nil {
		t.Fatalf("Open workbench: %v", err)
	}
	t.Cleanup(func() {
		if err := svc.Close(); err != nil {
			t.Errorf("Close workbench: %v", err)
		}
	})
	return svc, cfg
}

func waitForState(t *testing.T, svc *Service, id, want string, timeout time.Duration) TaskDetail {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last TaskDetail
	for time.Now().Before(deadline) {
		d, err := svc.GetTask(id)
		if err == nil {
			last = d
			if d.State == want {
				return d
			}
			if d.State == "failed" && want != "failed" {
				t.Fatalf("task %s failed unexpectedly: %s", id, d.Error)
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for task %s to reach state %q (last=%+v)", id, want, last)
	return TaskDetail{}
}

func makeTestWAV24k(seconds, amplitude float64) []byte {
	const sr = 24000
	frames := int(float64(sr) * seconds)
	samples := make([]float64, frames)
	for i := range samples {
		samples[i] = amplitude * math.Sin(2*math.Pi*440*float64(i)/float64(sr))
	}
	pcm := audio.Float64ToS16LE(samples)
	hdr := audio.WAVHeader(sr, 1, 16, uint32(len(pcm)))
	out := make([]byte, 0, len(hdr)+len(pcm))
	out = append(out, hdr...)
	out = append(out, pcm...)
	return out
}

func TestSplitDocument(t *testing.T) {
	if got := SplitDocument("", 100); len(got) != 0 {
		t.Fatalf("expected 0 chunks for empty input, got %d", len(got))
	}
	if got := SplitDocument("   \n\t  ", 0); len(got) != 0 {
		t.Fatalf("expected 0 chunks for whitespace-only input with default limit, got %d", len(got))
	}

	short := "你好，祀音工作台！"
	if got := SplitDocument(short, 0); len(got) != 1 || got[0] != short {
		t.Fatalf("default limit short text mismatch: %#v", got)
	}

	// Multi-sentence Chinese & English document exceeding limit.
	var sb strings.Builder
	for i := 0; i < 20; i++ {
		sb.WriteString("这是第几个测试句子，用来验证长文稿按句切分并遵守长度上限。Hello Siyin workbench! ")
	}
	doc := sb.String()
	const limit = 250
	chunks := SplitDocument(doc, limit)
	if len(chunks) < 3 {
		t.Fatalf("expected >=3 chunks for len=%d with limit=%d, got %d", len([]rune(doc)), limit, len(chunks))
	}
	var rejoined strings.Builder
	for idx, c := range chunks {
		n := len([]rune(c))
		if n == 0 || n > limit {
			t.Fatalf("chunk %d rune length %d out of bounds (1..%d)", idx, n, limit)
		}
		rejoined.WriteString(c)
	}
	if strings.TrimSpace(rejoined.String()) != strings.TrimSpace(doc) {
		t.Fatalf("rejoined text lost content: got %d runes, want %d runes",
			len([]rune(strings.TrimSpace(rejoined.String()))), len([]rune(strings.TrimSpace(doc))))
	}

	// Giant unpunctuated sentence must be hard-split cleanly at limit.
	giant := strings.Repeat("甲", 520)
	hard := SplitDocument(giant, 200)
	if len(hard) != 3 {
		t.Fatalf("expected 3 hard-split chunks for 520 runes / 200, got %d", len(hard))
	}
	if len([]rune(hard[0])) != 200 || len([]rune(hard[1])) != 200 || len([]rune(hard[2])) != 120 {
		t.Fatalf("unexpected hard-split rune counts: %d, %d, %d",
			len([]rune(hard[0])), len([]rune(hard[1])), len([]rune(hard[2])))
	}
}

func TestSubmitAndWorkerCompletion(t *testing.T) {
	mb := &mockBackend{}
	svc, _ := setupWorkbench(t, mb)

	// Validation errors.
	if _, err := svc.Submit(SubmitRequest{Text: "   "}); err == nil {
		t.Fatal("expected error for empty text")
	}
	if _, err := svc.Submit(SubmitRequest{Text: "hello", Voice: "nonexistent"}); err == nil {
		t.Fatal("expected error for unknown voice")
	}
	if _, err := svc.Submit(SubmitRequest{Text: "hello", Speed: 3.5}); err == nil {
		t.Fatal("expected error for out-of-range speed")
	}
	if _, err := svc.Submit(SubmitRequest{Text: "hello", SampleRate: 16000}); err == nil {
		t.Fatal("expected error for unsupported sample rate")
	}

	ppFalse := false
	sum, err := svc.Submit(SubmitRequest{
		Title:       "工作台单元测试",
		Text:        "欢迎使用祀音语音工作台进行自动化测试。",
		Voice:       "si",
		SampleRate:  24000,
		TextLang:    "zh",
		Postprocess: &ppFalse,
	})
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if !ValidTaskID(sum.ID) {
		t.Fatalf("invalid task id returned: %q", sum.ID)
	}
	if sum.Title != "工作台单元测试" || sum.Voice != "si" || sum.SampleRate != 24000 {
		t.Fatalf("unexpected initial summary: %+v", sum)
	}

	detail := waitForState(t, svc, sum.ID, "completed", 5*time.Second)
	if detail.Done != detail.Total || detail.Total != 1 {
		t.Fatalf("unexpected progress: done=%d total=%d", detail.Done, detail.Total)
	}
	if detail.Duration <= 0 || !detail.RawAvailable {
		t.Fatalf("expected positive duration and raw_available=true, got %+v", detail)
	}

	tasks, err := svc.ListTasks(10)
	if err != nil {
		t.Fatalf("ListTasks failed: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != sum.ID || tasks[0].State != "completed" {
		t.Fatalf("unexpected ListTasks output: %+v", tasks)
	}

	masterPath, err := svc.AudioFilePath(sum.ID, "master.wav")
	if err != nil {
		t.Fatalf("master.wav missing: %v", err)
	}
	rawPath, err := svc.AudioFilePath(sum.ID, "raw.wav")
	if err != nil {
		t.Fatalf("raw.wav missing: %v", err)
	}
	if _, err := svc.AudioFilePath(sum.ID, "../secret.wav"); err == nil {
		t.Fatal("expected path traversal rejection")
	}

	for _, p := range []string{masterPath, rawPath} {
		dur, sr, err := audio.ReadWAVDurationSeconds(p)
		if err != nil {
			t.Fatalf("ReadWAVDurationSeconds(%s): %v", p, err)
		}
		if sr != 24000 || dur <= 0 {
			t.Fatalf("unexpected WAV metadata for %s: sr=%d dur=%f", p, sr, dur)
		}
	}
}

func TestCancelAndRetryResumableChunking(t *testing.T) {
	mb := &mockBackend{}
	svc, _ := setupWorkbench(t, mb)

	// Build a 2-chunk document where chunk 0 flushes cleanly after >1600 runes of '甲'
	// and chunk 1 consists solely of '乙'.
	chunk0Text := strings.Repeat("甲段测试文稿内容。", 178) // 1602 runes (> 1800-200) -> flushes chunk 0 cleanly
	chunk1Text := strings.Repeat("乙段测试文稿内容。", 100) // 900 runes -> chunk 1
	doc := chunk0Text + chunk1Text
	chunks := SplitDocument(doc, 1800)
	if len(chunks) != 2 {
		t.Fatalf("expected SplitDocument to produce 2 chunks, got %d", len(chunks))
	}
	if !strings.Contains(chunks[0], "甲") || strings.Contains(chunks[0], "乙") {
		t.Fatalf("chunk 0 markers misaligned")
	}
	if !strings.Contains(chunks[1], "乙") || strings.Contains(chunks[1], "甲") {
		t.Fatalf("chunk 1 markers misaligned")
	}

	var chunk0Calls atomic.Int32
	var chunk1Calls atomic.Int32
	var blockChunk1 atomic.Bool
	blockChunk1.Store(true)
	chunk1Entered := make(chan struct{}, 1)

	mb.setHook(func(ctx context.Context, text string) error {
		if strings.Contains(text, "甲") {
			chunk0Calls.Add(1)
			return nil
		}
		if strings.Contains(text, "乙") {
			chunk1Calls.Add(1)
			if blockChunk1.Load() {
				select {
				case chunk1Entered <- struct{}{}:
				default:
				}
				<-ctx.Done()
				return ctx.Err()
			}
		}
		return nil
	})

	ppFalse := false
	sum, err := svc.Submit(SubmitRequest{
		Title:       "断点续合测试",
		Text:        doc,
		Voice:       "si",
		SampleRate:  24000,
		Postprocess: &ppFalse,
	})
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if sum.Total != 2 {
		t.Fatalf("expected 2 total chunks, got %d", sum.Total)
	}

	select {
	case <-chunk1Entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for chunk 1 synthesis to start")
	}

	// Chunk 0 must already be persisted and recorded as done=1 before we cancel chunk 1.
	running, err := svc.GetTask(sum.ID)
	if err != nil {
		t.Fatalf("GetTask while running: %v", err)
	}
	if running.Done != 1 || running.State != "running" {
		t.Fatalf("expected done=1 state=running before cancel, got done=%d state=%s", running.Done, running.State)
	}

	if err := svc.Cancel(sum.ID); err != nil {
		t.Fatalf("Cancel failed: %v", err)
	}

	cancelled := waitForState(t, svc, sum.ID, "cancelled", 5*time.Second)
	if cancelled.Done != 1 {
		t.Fatalf("expected done=1 preserved after cancel, got %d", cancelled.Done)
	}
	if chunk0Calls.Load() != 1 {
		t.Fatalf("expected chunk 0 called once before retry, got %d", chunk0Calls.Load())
	}

	// Unblock chunk 1 and Retry; chunk 0 MUST be skipped (resumed from 00000.wav on disk).
	blockChunk1.Store(false)
	if err := svc.Retry(sum.ID); err != nil {
		t.Fatalf("Retry failed: %v", err)
	}

	completed := waitForState(t, svc, sum.ID, "completed", 5*time.Second)
	if completed.Done != 2 || completed.Total != 2 {
		t.Fatalf("expected done=2 total=2 after retry, got %d/%d", completed.Done, completed.Total)
	}
	if chunk0Calls.Load() != 1 {
		t.Fatalf("resumable chunking failed: chunk 0 was re-synthesized (%d calls)", chunk0Calls.Load())
	}
	if chunk1Calls.Load() != 2 {
		t.Fatalf("expected chunk 1 called twice (cancelled + resumed), got %d", chunk1Calls.Load())
	}

	// Completed task cannot be cancelled or retried.
	if err := svc.Cancel(sum.ID); err == nil {
		t.Fatal("expected Cancel to fail on completed task")
	}
	if err := svc.Retry(sum.ID); err == nil {
		t.Fatal("expected Retry to fail on completed task")
	}

	// Also verify immediate Cancel on a queued task while queue is paused.
	if !svc.TogglePause() {
		t.Fatal("expected queue to enter paused state")
	}
	queued, err := svc.Submit(SubmitRequest{Text: "暂停队列中的任务。", Voice: "si", Postprocess: &ppFalse})
	if err != nil {
		t.Fatalf("Submit while paused failed: %v", err)
	}
	if err := svc.Cancel(queued.ID); err != nil {
		t.Fatalf("Cancel queued task failed: %v", err)
	}
	qDetail, err := svc.GetTask(queued.ID)
	if err != nil || qDetail.State != "cancelled" {
		t.Fatalf("expected queued task to become cancelled immediately, got %+v err=%v", qDetail, err)
	}
	if svc.TogglePause() {
		t.Fatal("expected queue to resume")
	}
}

func TestImportAudioWaveformAndDelete(t *testing.T) {
	mb := &mockBackend{}
	svc, cfg := setupWorkbench(t, mb)

	// Invalid import inputs.
	if _, err := svc.ImportAudio(context.Background(), "empty.wav", nil); err == nil {
		t.Fatal("expected error for empty audio data")
	}
	if _, err := svc.ImportAudio(context.Background(), "notes.txt", []byte("hello")); err == nil {
		t.Fatal("expected error for unsupported audio extension")
	}

	wavData := makeTestWAV24k(0.5, 0.5)
	imported, err := svc.ImportAudio(context.Background(), "studio_take.wav", wavData)
	if err != nil {
		t.Fatalf("ImportAudio valid 24kHz mono WAV failed: %v", err)
	}
	if !ValidTaskID(imported.ID) {
		t.Fatalf("invalid imported task id: %q", imported.ID)
	}
	if imported.State != "completed" || imported.SourceType != "import" {
		t.Fatalf("unexpected imported state/source: %+v", imported)
	}
	if imported.Title != "studio_take" || imported.SampleRate != 24000 {
		t.Fatalf("unexpected imported title/sr: %+v", imported)
	}
	if imported.Duration < 0.45 || imported.Duration > 0.55 {
		t.Fatalf("expected duration ~0.5s, got %f", imported.Duration)
	}

	// Waveform peaks.
	peaks, err := svc.Waveform(imported.ID, 40)
	if err != nil {
		t.Fatalf("Waveform failed: %v", err)
	}
	if len(peaks) != 40 {
		t.Fatalf("expected 40 waveform bars, got %d", len(peaks))
	}
	var maxPeak float64
	for i, p := range peaks {
		if p < 0 || p > 1.0 {
			t.Fatalf("peak[%d]=%f out of [0,1]", i, p)
		}
		if p > maxPeak {
			maxPeak = p
		}
	}
	if maxPeak < 0.4 {
		t.Fatalf("expected max waveform peak >= 0.4 for 0.5 amplitude sine, got %f", maxPeak)
	}
	if _, err := svc.Waveform("bad-id", 10); err == nil {
		t.Fatal("expected error for invalid task id in Waveform")
	}

	// Delete imported task and verify DB row + folder removal.
	taskDir := filepath.Join(cfg.DataDir(), imported.ID)
	if _, err := os.Stat(taskDir); err != nil {
		t.Fatalf("expected task dir %s to exist before delete: %v", taskDir, err)
	}
	if err := svc.Delete(imported.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := svc.GetTask(imported.ID); err == nil {
		t.Fatal("expected GetTask to fail after Delete")
	}
	if _, err := os.Stat(taskDir); !os.IsNotExist(err) {
		t.Fatalf("expected task dir %s to be deleted, stat err=%v", taskDir, err)
	}
	if err := svc.Delete("not-a-valid-id"); err == nil {
		t.Fatal("expected error for invalid task id in Delete")
	}
}

func TestNonBlockingWAVExport(t *testing.T) {
	mb := &mockBackend{}
	svc, _ := setupWorkbench(t, mb)

	ppFalse := false
	// Step 1: Complete Task A so master.wav is ready.
	taskA, err := svc.Submit(SubmitRequest{
		Title:       "已完成作品A",
		Text:        "第一份已完成的作品。",
		Voice:       "si",
		SampleRate:  24000,
		Postprocess: &ppFalse,
	})
	if err != nil {
		t.Fatalf("Submit task A: %v", err)
	}
	waitForState(t, svc, taskA.ID, "completed", 5*time.Second)

	// Step 2: Block Task B inside synthesis so the worker goroutine is busy.
	taskBEntered := make(chan struct{}, 1)
	releaseTaskB := make(chan struct{})
	mb.setHook(func(ctx context.Context, text string) error {
		select {
		case taskBEntered <- struct{}{}:
		default:
		}
		select {
		case <-releaseTaskB:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})

	taskB, err := svc.Submit(SubmitRequest{
		Title:       "进行中作品B",
		Text:        "第二份正在阻塞合成中的作品。",
		Voice:       "si",
		SampleRate:  24000,
		Postprocess: &ppFalse,
	})
	if err != nil {
		t.Fatalf("Submit task B: %v", err)
	}
	select {
	case <-taskBEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for task B to start")
	}

	// Ensure Task B cannot be deleted while running.
	if err := svc.Delete(taskB.ID); err == nil {
		t.Fatal("expected Delete to fail while task B is running")
	}

	// Step 3: Export Task A as WAV while Task B is blocked in the worker loop.
	start := time.Now()
	exportedPath, err := svc.Export(context.Background(), taskA.ID, "wav")
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("non-blocking WAV Export failed: %v", err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("WAV Export blocked for %v while another task was running", elapsed)
	}
	if filepath.Base(exportedPath) != "master.wav" {
		t.Fatalf("expected master.wav path, got %s", exportedPath)
	}
	if _, err := os.Stat(exportedPath); err != nil {
		t.Fatalf("exported master.wav does not exist: %v", err)
	}

	// Empty format defaults to wav.
	defaultPath, err := svc.Export(context.Background(), taskA.ID, "")
	if err != nil || defaultPath != exportedPath {
		t.Fatalf("default format export mismatch: path=%q err=%v", defaultPath, err)
	}

	// Validation errors on Export.
	if _, err := svc.Export(context.Background(), "bad-id", "wav"); err == nil {
		t.Fatal("expected error for invalid task id in Export")
	}
	if _, err := svc.Export(context.Background(), taskA.ID, "midi"); err == nil {
		t.Fatal("expected error for unsupported export format")
	}
	if _, err := svc.Export(context.Background(), taskB.ID, "wav"); err == nil {
		t.Fatal("expected error exporting incomplete task B")
	}

	// Release Task B and confirm clean finish.
	close(releaseTaskB)
	waitForState(t, svc, taskB.ID, "completed", 5*time.Second)
}
