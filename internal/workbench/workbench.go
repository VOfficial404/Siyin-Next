package workbench

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/VOfficial404/Siyin-Next/internal/api"
	"github.com/VOfficial404/Siyin-Next/internal/audio"
	"github.com/VOfficial404/Siyin-Next/internal/config"
	"github.com/VOfficial404/Siyin-Next/internal/runtime"
	"github.com/VOfficial404/Siyin-Next/internal/tts"
	_ "modernc.org/sqlite"
)

type (
	TaskSummary   = api.TaskSummary
	TaskDetail    = api.TaskDetail
	SubmitRequest = api.SubmitRequest
	LoadPoint     = api.LoadPoint
)

// Service manages the persistent SQLite task library, resumable serial synthesis queue,
// thermal throttling (80°C pause / 75°C resume), and non-blocking multi-format exports.
type Service struct {
	mu      sync.RWMutex
	cfg     *config.Config
	db      *sql.DB
	dataDir string
	synth   *tts.Synthesizer
	mgr     *runtime.Manager

	paused  bool
	hot     bool
	current string
	history []LoadPoint

	wakeCh chan struct{}
	stopCh chan struct{}
	wg     sync.WaitGroup
}

// Open initializes the SQLite workbench library and starts background queue & telemetry loops.
func Open(cfg *config.Config, synth *tts.Synthesizer, mgr *runtime.Manager) (*Service, error) {
	dataDir := cfg.DataDir()
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "library.sqlite")
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(15000)&_pragma=journal_mode(WAL)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	db.SetMaxOpenConns(4)

	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	// Mark any tasks left running before an unexpected crash as interrupted (resumable!).
	_, _ = db.Exec(`UPDATE tasks SET state='interrupted' WHERE state IN ('queued','running','stopping')`)

	s := &Service{
		cfg:     cfg,
		db:      db,
		dataDir: dataDir,
		synth:   synth,
		mgr:     mgr,
		wakeCh:  make(chan struct{}, 1),
		stopCh:  make(chan struct{}),
	}
	s.wg.Add(2)
	go s.workerLoop()
	go s.telemetryLoop()
	return s, nil
}

// Close stops background workers and closes SQLite cleanly.
func (s *Service) Close() error {
	close(s.stopCh)
	s.wg.Wait()
	return s.db.Close()
}

// UpdateConfig hot-reloads configuration.
func (s *Service) UpdateConfig(cfg *config.Config) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS tasks (
		id TEXT PRIMARY KEY,
		title TEXT,
		text TEXT,
		voice TEXT,
		speed REAL,
		sr INTEGER,
		state TEXT,
		done INTEGER DEFAULT 0,
		total INTEGER,
		created REAL,
		error TEXT DEFAULT '',
		first_ms REAL DEFAULT 0,
		total_ms REAL DEFAULT 0,
		duration REAL DEFAULT 0,
		source_type TEXT DEFAULT 'synthesis',
		title_source TEXT DEFAULT 'text',
		identity TEXT DEFAULT '{}',
		text_lang TEXT DEFAULT 'zh',
		postprocess INTEGER DEFAULT 1,
		postprocess_config TEXT DEFAULT '{}',
		post_ms REAL DEFAULT 0,
		raw_available INTEGER DEFAULT 0
	)`)
	if err != nil {
		return err
	}
	// Ensure legacy Siyin databases get any missing columns.
	rows, err := db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		return err
	}
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil {
			cols[name] = true
		}
	}
	rows.Close()

	alters := map[string]string{
		"source_type":        "TEXT DEFAULT 'synthesis'",
		"title_source":       "TEXT DEFAULT 'text'",
		"identity":           "TEXT DEFAULT '{}'",
		"text_lang":          "TEXT DEFAULT 'zh'",
		"postprocess":        "INTEGER DEFAULT 0",
		"postprocess_config": "TEXT DEFAULT '{}'",
		"post_ms":            "REAL DEFAULT 0",
		"raw_available":      "INTEGER DEFAULT 0",
	}
	for col, def := range alters {
		if !cols[col] {
			_, _ = db.Exec("ALTER TABLE tasks ADD COLUMN " + col + " " + def)
		}
	}
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_tasks_state_created ON tasks(state, created)`)
	return nil
}

func newTaskID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

var taskIDRe = regexp.MustCompile(`^[a-f0-9]{32}$`)

// ValidTaskID guards filesystem paths against directory traversal.
func ValidTaskID(id string) bool {
	return taskIDRe.MatchString(id)
}

var sentenceRe = regexp.MustCompile(`[^。！？!?\n]+[。！？!?\n]*|[。！？!?\n]+`)

// SplitDocument splits long manuscripts into <=limit rune resumable chunks.
func SplitDocument(text string, limit int) []string {
	if limit <= 0 {
		limit = 1800
	}
	matches := sentenceRe.FindAllString(text, -1)
	var result []string
	var chunk []rune
	for _, m := range matches {
		s := []rune(m)
		if len(chunk) > 0 && len(chunk)+len(s) > limit {
			result = append(result, string(chunk))
			chunk = nil
		}
		for len(s) > 0 {
			space := limit - len(chunk)
			if space <= 0 {
				result = append(result, string(chunk))
				chunk = nil
				space = limit
			}
			take := min(space, len(s))
			chunk = append(chunk, s[:take]...)
			s = s[take:]
			if len(chunk) == limit || len(s) > 0 {
				result = append(result, string(chunk))
				chunk = nil
			}
		}
		if len(chunk) > limit-200 {
			result = append(result, string(chunk))
			chunk = nil
		}
	}
	if strings.TrimSpace(string(chunk)) != "" {
		result = append(result, string(chunk))
	}
	return result
}

func deriveTitle(text, custom, filename string) (string, string) {
	if t := strings.TrimSpace(custom); t != "" {
		r := []rune(t)
		if len(r) > 120 {
			r = r[:120]
		}
		return string(r), "custom"
	}
	if fn := strings.TrimSpace(filename); fn != "" {
		base := strings.TrimSuffix(filepath.Base(fn), filepath.Ext(fn))
		r := []rune(base)
		if len(r) > 120 {
			r = r[:120]
		}
		return string(r), "filename"
	}
	cleaned := strings.Join(strings.Fields(text), " ")
	for _, seg := range strings.FieldsFunc(cleaned, func(r rune) bool {
		return r == '。' || r == '！' || r == '？' || r == '!' || r == '?' || r == '\n'
	}) {
		seg = strings.TrimSpace(seg)
		hasAlnum := false
		for _, r := range seg {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				hasAlnum = true
				break
			}
		}
		if hasAlnum {
			r := []rune(seg)
			if len(r) > 24 {
				return string(r[:24]) + "…", "text"
			}
			return string(r), "text"
		}
	}
	return "语音作品 " + time.Now().Format("20060102-150405"), "fallback"
}

// Submit queues a new synthesis task and wakes the background worker immediately.
func (s *Service) Submit(req SubmitRequest) (TaskSummary, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" || len([]rune(text)) > 500000 {
		return TaskSummary{}, errors.New("请输入文本，单个文稿最多 50 万字")
	}

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	voice := req.Voice
	if voice == "" {
		voice = cfg.DefaultVoice
	}
	if _, ok := cfg.Voices[voice]; !ok {
		return TaskSummary{}, fmt.Errorf("音色不存在: %s", voice)
	}
	speed := req.Speed
	if speed <= 0 {
		speed = cfg.DefaultSpeed(voice)
	}
	if speed < 0.5 || speed > 2.0 {
		return TaskSummary{}, errors.New("语速须在 0.5～2.0 之间")
	}
	sr := req.SampleRate
	if sr == 0 {
		sr = cfg.Audio.SampleRate
	}
	if sr != 24000 && sr != 48000 {
		return TaskSummary{}, errors.New("采样率必须为 24000 或 48000")
	}
	lang, err := tts.ValidateLanguage(req.TextLang)
	if err != nil {
		return TaskSummary{}, err
	}
	if lang == "" {
		lang = cfg.Voices[voice].TextLang
		if lang == "" {
			lang = "zh"
		}
	}

	finishing, err := audio.ResolveProfile(cfg, voice, req.Postprocess)
	if err != nil {
		return TaskSummary{}, err
	}
	if req.BreathGuard != nil {
		finishing.BreathGuard = *req.BreathGuard
	}
	if req.EQ != nil {
		finishing.EQ = *req.EQ
	}
	finishing.Enabled = finishing.Enabled && (finishing.BreathGuard || finishing.EQ)
	finJSON, _ := json.Marshal(finishing)

	id := newTaskID()
	title, titleSrc := deriveTitle(text, req.Title, req.Filename)
	chunks := SplitDocument(text, 1800)
	now := float64(time.Now().UnixNano()) / 1e9
	ppInt := 0
	if finishing.Enabled {
		ppInt = 1
	}

	_, err = s.db.Exec(
		`INSERT INTO tasks(id,title,text,voice,speed,sr,state,done,total,created,title_source,source_type,text_lang,postprocess,postprocess_config)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, title, text, voice, speed, sr, "queued", 0, len(chunks), now, titleSrc, "synthesis", lang, ppInt, string(finJSON),
	)
	if err != nil {
		return TaskSummary{}, err
	}
	s.wake()
	return TaskSummary{
		ID:          id,
		Title:       title,
		Voice:       voice,
		Speed:       speed,
		SampleRate:  sr,
		TextLang:    lang,
		State:       "queued",
		Done:        0,
		Total:       len(chunks),
		Created:     now,
		Postprocess: finishing.Enabled,
		SourceType:  "synthesis",
	}, nil
}

// ListTasks returns task summaries WITHOUT scanning the heavy `text` column.
func (s *Service) ListTasks(limit int) ([]TaskSummary, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.Query(
		`SELECT id,title,voice,speed,sr,COALESCE(text_lang,'zh'),state,COALESCE(done,0),COALESCE(total,0),
		        COALESCE(created,0),COALESCE(error,''),COALESCE(first_ms,0),COALESCE(total_ms,0),
		        COALESCE(post_ms,0),COALESCE(duration,0),COALESCE(postprocess,0),COALESCE(raw_available,0),
		        COALESCE(source_type,'synthesis')
		 FROM tasks ORDER BY created DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TaskSummary, 0)
	for rows.Next() {
		var t TaskSummary
		var pp, rawAvail int
		if err := rows.Scan(&t.ID, &t.Title, &t.Voice, &t.Speed, &t.SampleRate, &t.TextLang,
			&t.State, &t.Done, &t.Total, &t.Created, &t.Error, &t.FirstMs, &t.TotalMs,
			&t.PostMs, &t.Duration, &pp, &rawAvail, &t.SourceType); err != nil {
			return nil, err
		}
		t.Postprocess = pp != 0
		t.RawAvailable = rawAvail != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTask loads one task including its full text.
func (s *Service) GetTask(id string) (TaskDetail, error) {
	if !ValidTaskID(id) {
		return TaskDetail{}, errors.New("invalid task id")
	}
	var d TaskDetail
	var pp, rawAvail int
	err := s.db.QueryRow(
		`SELECT id,title,COALESCE(text,''),voice,speed,sr,COALESCE(text_lang,'zh'),state,COALESCE(done,0),COALESCE(total,0),
		        COALESCE(created,0),COALESCE(error,''),COALESCE(first_ms,0),COALESCE(total_ms,0),
		        COALESCE(post_ms,0),COALESCE(duration,0),COALESCE(postprocess,0),COALESCE(raw_available,0),
		        COALESCE(source_type,'synthesis'),COALESCE(postprocess_config,'{}')
		 FROM tasks WHERE id=?`, id,
	).Scan(&d.ID, &d.Title, &d.Text, &d.Voice, &d.Speed, &d.SampleRate, &d.TextLang,
		&d.State, &d.Done, &d.Total, &d.Created, &d.Error, &d.FirstMs, &d.TotalMs,
		&d.PostMs, &d.Duration, &pp, &rawAvail, &d.SourceType, &d.PostprocessConfig)
	if err != nil {
		return TaskDetail{}, err
	}
	d.Postprocess = pp != 0
	d.RawAvailable = rawAvail != 0
	return d, nil
}

// Cancel requests cancellation of a queued or running task.
func (s *Service) Cancel(id string) error {
	if !ValidTaskID(id) {
		return errors.New("invalid task id")
	}
	var state string
	if err := s.db.QueryRow(`SELECT state FROM tasks WHERE id=?`, id).Scan(&state); err != nil {
		return err
	}
	switch state {
	case "queued":
		_, err := s.db.Exec(`UPDATE tasks SET state='cancelled' WHERE id=?`, id)
		return err
	case "running":
		_, err := s.db.Exec(`UPDATE tasks SET state='stopping' WHERE id=?`, id)
		return err
	default:
		return errors.New("此任务不可取消")
	}
}

// Retry re-queues a failed, interrupted, or cancelled task, resuming from already completed chunks.
func (s *Service) Retry(id string) error {
	if !ValidTaskID(id) {
		return errors.New("invalid task id")
	}
	var state string
	if err := s.db.QueryRow(`SELECT state FROM tasks WHERE id=?`, id).Scan(&state); err != nil {
		return err
	}
	if state != "failed" && state != "interrupted" && state != "cancelled" {
		return errors.New("此任务不可重试")
	}
	if _, err := s.db.Exec(`UPDATE tasks SET state='queued', error='' WHERE id=?`, id); err != nil {
		return err
	}
	s.wake()
	return nil
}

// Delete removes a non-running task and its audio directory.
func (s *Service) Delete(id string) error {
	if !ValidTaskID(id) {
		return errors.New("invalid task id")
	}
	var state string
	if err := s.db.QueryRow(`SELECT state FROM tasks WHERE id=?`, id).Scan(&state); err != nil {
		return err
	}
	if state == "running" || state == "stopping" {
		return errors.New("运行中的任务请先取消再删除")
	}
	if _, err := s.db.Exec(`DELETE FROM tasks WHERE id=?`, id); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(s.dataDir, id))
}

// TogglePause toggles queue pause state and returns the new value.
func (s *Service) TogglePause() bool {
	s.mu.Lock()
	s.paused = !s.paused
	paused := s.paused
	s.mu.Unlock()
	if !paused {
		s.wake()
	}
	return paused
}

// StateSnapshot returns current queue flags and recent 15-minute load history.
func (s *Service) StateSnapshot() (paused, hot bool, current string, history []LoadPoint) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cutoff := time.Now().Add(-15 * time.Minute).Unix()
	out := make([]LoadPoint, 0, len(s.history))
	for _, pt := range s.history {
		if pt.TS >= cutoff {
			out = append(out, pt)
		}
	}
	return s.paused, s.hot, s.current, out
}

// Export transcodes a completed task's master.wav to format WITHOUT blocking on
// unrelated synthesis tasks currently running in the queue.
func (s *Service) Export(ctx context.Context, id, format string) (string, error) {
	if !ValidTaskID(id) {
		return "", errors.New("invalid task id")
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "wav"
	}
	if _, ok := audio.SupportedFormats[format]; !ok {
		return "", fmt.Errorf("无效导出格式: %s", format)
	}
	folder := filepath.Join(s.dataDir, id)
	master := filepath.Join(folder, "master.wav")
	if _, err := os.Stat(master); err != nil {
		return "", errors.New("请等待作品合成完成")
	}
	if format == "wav" {
		return master, nil
	}
	target := filepath.Join(folder, "export."+format)
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	if err := audio.TranscodeFile(ctx, master, target, format, cfg); err != nil {
		return "", err
	}
	return target, nil
}

// AudioFilePath resolves a safe audio artifact path inside a task directory.
func (s *Service) AudioFilePath(id, name string) (string, error) {
	if !ValidTaskID(id) {
		return "", errors.New("invalid task id")
	}
	clean := filepath.Base(name)
	if clean != name || strings.Contains(clean, "..") {
		return "", errors.New("invalid file name")
	}
	ext := strings.ToLower(filepath.Ext(clean))
	switch ext {
	case ".wav", ".mp3", ".flac", ".m4a", ".ogg", ".opus", ".aac", ".pcm":
	default:
		return "", errors.New("unsupported audio file")
	}
	p := filepath.Join(s.dataDir, id, clean)
	if _, err := os.Stat(p); err != nil {
		return "", err
	}
	return p, nil
}

// Waveform computes normalized waveform peaks for a completed task.
func (s *Service) Waveform(id string, bars int) ([]float64, error) {
	p, err := s.AudioFilePath(id, "master.wav")
	if err != nil {
		return nil, err
	}
	return audio.WaveformPeaks(p, bars)
}

// ImportAudio imports a local audio file (WAV directly or MP3/FLAC/M4A/OGG via FFmpeg)
// into the workbench library so it can be played, visualized, and exported to other formats.
func (s *Service) ImportAudio(ctx context.Context, filename string, data []byte) (TaskSummary, error) {
	if len(data) == 0 {
		return TaskSummary{}, errors.New("空音频文件")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".wav", ".mp3", ".flac", ".m4a", ".ogg", ".opus", ".aac":
	default:
		return TaskSummary{}, fmt.Errorf("不支持导入的音频格式: %s", ext)
	}
	id := newTaskID()
	folder := filepath.Join(s.dataDir, id)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return TaskSummary{}, err
	}
	master := filepath.Join(folder, "master.wav")
	sr := 24000

	// Fast path: already a valid mono 16-bit WAV -> keep directly without requiring FFmpeg.
	if ext == ".wav" {
		if wf, err := audio.ParseWAVHeader(data); err == nil && wf.Channels == 1 && wf.Bits == 16 && (wf.SampleRate == 24000 || wf.SampleRate == 48000) {
			sr = wf.SampleRate
			if err := os.WriteFile(master, data, 0o644); err != nil {
				_ = os.RemoveAll(folder)
				return TaskSummary{}, err
			}
		}
	}
	if _, err := os.Stat(master); err != nil {
		s.mu.RLock()
		cfg := s.cfg
		s.mu.RUnlock()
		tmpIn := filepath.Join(folder, "import_src"+ext)
		if err := os.WriteFile(tmpIn, data, 0o644); err != nil {
			_ = os.RemoveAll(folder)
			return TaskSummary{}, err
		}
		defer os.Remove(tmpIn)
		if err := audio.NormalizeToWAV24k(ctx, tmpIn, master, cfg); err != nil {
			_ = os.RemoveAll(folder)
			return TaskSummary{}, err
		}
	}

	dur, detectedSR, err := audio.ReadWAVDurationSeconds(master)
	if err != nil {
		_ = os.RemoveAll(folder)
		return TaskSummary{}, err
	}
	if detectedSR > 0 {
		sr = detectedSR
	}
	title, _ := deriveTitle("", "", filename)
	now := float64(time.Now().UnixNano()) / 1e9
	_, err = s.db.Exec(
		`INSERT INTO tasks(id,title,text,voice,speed,sr,state,done,total,created,duration,title_source,source_type,text_lang,postprocess,raw_available)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, title, "", "", 1.0, sr, "completed", 1, 1, now, dur, "filename", "import", "zh", 0, 0,
	)
	if err != nil {
		_ = os.RemoveAll(folder)
		return TaskSummary{}, err
	}
	return TaskSummary{
		ID:         id,
		Title:      title,
		SampleRate: sr,
		State:      "completed",
		Done:       1,
		Total:      1,
		Created:    now,
		Duration:   dur,
		SourceType: "import",
	}, nil
}

func (s *Service) wake() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

func (s *Service) telemetryLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			var pt LoadPoint
			pt.TS = time.Now().Unix()
			if s.mgr != nil {
				if gpu := s.mgr.QueryGPU(); gpu != nil {
					u, tc, v := gpu.UtilPct, gpu.TempC, gpu.VRAMUsedMB
					pt.GPU, pt.TempC, pt.VRAMMB = &u, &tc, &v
					s.mu.Lock()
					if gpu.TempC >= 80 {
						s.hot = true
					} else if gpu.TempC <= 75 {
						s.hot = false
					}
					s.mu.Unlock()
				}
			}
			s.mu.Lock()
			if len(s.history) >= 450 {
				s.history = append(s.history[1:], pt)
			} else {
				s.history = append(s.history, pt)
			}
			s.mu.Unlock()
		}
	}
}

func (s *Service) workerLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-s.wakeCh:
		case <-ticker.C:
		}
		s.mu.RLock()
		blocked := s.paused || s.hot
		s.mu.RUnlock()
		if blocked {
			continue
		}

		// Indexed single-row query instead of scanning all tasks!
		var nextID string
		err := s.db.QueryRow(`SELECT id FROM tasks WHERE state='queued' ORDER BY created ASC LIMIT 1`).Scan(&nextID)
		if err != nil {
			continue
		}
		s.processTask(nextID)
	}
}

func (s *Service) taskState(id string) string {
	var st string
	_ = s.db.QueryRow(`SELECT state FROM tasks WHERE id=?`, id).Scan(&st)
	return st
}

func (s *Service) processTask(id string) {
	task, err := s.GetTask(id)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.current = id
	cfg := s.cfg
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.current = ""
		s.mu.Unlock()
	}()

	start := time.Now()
	_, _ = s.db.Exec(`UPDATE tasks SET state='running', error='' WHERE id=?`, id)

	folder := filepath.Join(s.dataDir, id)
	rawFolder := filepath.Join(folder, "raw_segments")
	if err := os.MkdirAll(rawFolder, 0o755); err != nil {
		_, _ = s.db.Exec(`UPDATE tasks SET state='failed', error=? WHERE id=?`, err.Error(), id)
		return
	}

	var finOpts config.PostprocessOptions
	_ = json.Unmarshal([]byte(task.PostprocessConfig), &finOpts)
	finOpts.Enabled = task.Postprocess
	ppCfg := *cfg
	ppCfg.Postprocess = config.PostprocessConfig{
		Enabled:     finOpts.Enabled,
		BreathGuard: finOpts.BreathGuard,
		EQ:          finOpts.EQ,
		Threshold:   finOpts.Threshold,
		Ratio:       finOpts.Ratio,
		Attack:      finOpts.Attack,
		Release:     finOpts.Release,
		Range:       finOpts.Range,
		NR:          finOpts.NR,
		NF:          finOpts.NF,
	}

	chunks := SplitDocument(task.Text, 1800)
	livePath := filepath.Join(folder, "live.pcm")
	_ = os.WriteFile(livePath, nil, 0o644)

	processingMs := int64(task.PostMs)
	firstRecorded := task.FirstMs > 0
	var polishedPaths []string
	var rawPaths []string

	for idx, segText := range chunks {
		if s.taskState(id) == "stopping" {
			_, _ = s.db.Exec(`UPDATE tasks SET state='cancelled' WHERE id=?`, id)
			return
		}
		segName := fmt.Sprintf("%05d.wav", idx)
		targetWAV := filepath.Join(folder, segName)
		rawWAV := filepath.Join(rawFolder, segName)

		if idx < task.Done {
			if _, err := os.Stat(targetWAV); err == nil {
				polishedPaths = append(polishedPaths, targetWAV)
				if _, err := os.Stat(rawWAV); err == nil {
					rawPaths = append(rawPaths, rawWAV)
				} else {
					rawPaths = append(rawPaths, targetWAV)
				}
				continue
			}
		}

		// Synthesize raw segment if missing on disk.
		if _, err := os.Stat(rawWAV); err != nil {
			var pcmBuf bytes.Buffer
			liveF, _ := os.OpenFile(livePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			ctx, cancel := context.WithCancel(context.Background())
			// Watch cancellation/shutdown in background.
			doneWatch := make(chan struct{})
			go func() {
				t := time.NewTicker(300 * time.Millisecond)
				defer t.Stop()
				for {
					select {
					case <-doneWatch:
						return
					case <-s.stopCh:
						cancel()
						return
					case <-t.C:
						if s.taskState(id) == "stopping" {
							cancel()
							return
						}
					}
				}
			}()

			serr := s.synth.Stream(ctx, tts.SynthRequest{
				Text:       segText,
				Voice:      task.Voice,
				Speed:      task.Speed,
				SampleRate: task.SampleRate,
				TextLang:   task.TextLang,
			}, func(chunk []byte) error {
				if !firstRecorded {
					firstRecorded = true
					_, _ = s.db.Exec(`UPDATE tasks SET first_ms=? WHERE id=?`, time.Since(start).Milliseconds(), id)
				}
				if liveF != nil {
					_, _ = liveF.Write(chunk)
				}
				_, err := pcmBuf.Write(chunk)
				return err
			})
			close(doneWatch)
			cancel()
			if liveF != nil {
				_ = liveF.Close()
			}
			if serr != nil {
				if s.taskState(id) == "stopping" {
					_, _ = s.db.Exec(`UPDATE tasks SET state='cancelled' WHERE id=?`, id)
				} else {
					_, _ = s.db.Exec(`UPDATE tasks SET state='failed', error=? WHERE id=?`, serr.Error(), id)
				}
				return
			}
			if err := audio.WriteWAVFile(rawWAV, task.SampleRate, pcmBuf.Bytes()); err != nil {
				_, _ = s.db.Exec(`UPDATE tasks SET state='failed', error=? WHERE id=?`, err.Error(), id)
				return
			}
		}

		if s.taskState(id) == "stopping" {
			_, _ = s.db.Exec(`UPDATE tasks SET state='cancelled' WHERE id=?`, id)
			return
		}

		enabled := finOpts.Enabled
		meta, err := audio.PolishFile(context.Background(), rawWAV, targetWAV, task.SampleRate, &ppCfg, task.Voice, &enabled)
		if err != nil {
			_, _ = s.db.Exec(`UPDATE tasks SET state='failed', error=? WHERE id=?`, err.Error(), id)
			return
		}
		processingMs += meta.ElapsedMs
		_, _ = s.db.Exec(`UPDATE tasks SET done=?, post_ms=? WHERE id=?`, idx+1, processingMs, id)
		polishedPaths = append(polishedPaths, targetWAV)
		rawPaths = append(rawPaths, rawWAV)
	}

	masterWAV := filepath.Join(folder, "master.wav")
	rawMasterWAV := filepath.Join(folder, "raw.wav")
	if err := mergeWAVFiles(polishedPaths, masterWAV, task.SampleRate); err != nil {
		_, _ = s.db.Exec(`UPDATE tasks SET state='failed', error=? WHERE id=?`, err.Error(), id)
		return
	}
	if err := mergeWAVFiles(rawPaths, rawMasterWAV, task.SampleRate); err != nil {
		_, _ = s.db.Exec(`UPDATE tasks SET state='failed', error=? WHERE id=?`, err.Error(), id)
		return
	}
	dur, _, _ := audio.ReadWAVDurationSeconds(masterWAV)
	_, _ = s.db.Exec(
		`UPDATE tasks SET state='completed', duration=?, total_ms=?, raw_available=1 WHERE id=?`,
		dur, time.Since(start).Milliseconds(), id,
	)
}

func mergeWAVFiles(segments []string, target string, sampleRate int) error {
	var totalBytes uint32
	for _, seg := range segments {
		f, err := os.Open(seg)
		if err != nil {
			return err
		}
		hdr := make([]byte, 4096)
		n, _ := f.Read(hdr)
		wf, err := audio.ParseWAVHeader(hdr[:n])
		info, _ := f.Stat()
		f.Close()
		if err != nil {
			return err
		}
		if wf.SampleRate != sampleRate || wf.Channels != 1 || wf.Bits != 16 {
			return fmt.Errorf("分段音频格式不一致: %s", seg)
		}
		totalBytes += uint32(info.Size() - int64(wf.DataOffset))
	}

	partial := target + ".part"
	out, err := os.Create(partial)
	if err != nil {
		return err
	}
	if _, err := out.Write(audio.WAVHeader(sampleRate, 1, 16, totalBytes)); err != nil {
		out.Close()
		_ = os.Remove(partial)
		return err
	}
	buf := make([]byte, 65536)
	for _, seg := range segments {
		in, err := os.Open(seg)
		if err != nil {
			out.Close()
			_ = os.Remove(partial)
			return err
		}
		hdr := make([]byte, 4096)
		n, _ := in.Read(hdr)
		wf, err := audio.ParseWAVHeader(hdr[:n])
		if err != nil {
			in.Close()
			out.Close()
			_ = os.Remove(partial)
			return err
		}
		if _, err := in.Seek(int64(wf.DataOffset), io.SeekStart); err != nil {
			in.Close()
			out.Close()
			_ = os.Remove(partial)
			return err
		}
		_, copyErr := io.CopyBuffer(out, in, buf)
		in.Close()
		if copyErr != nil {
			out.Close()
			_ = os.Remove(partial)
			return copyErr
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(partial)
		return err
	}
	return os.Rename(partial, target)
}
