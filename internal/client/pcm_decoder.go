package client

import (
	"encoding/binary"
	"io"
	"sync"
)

// LivePCMDecoder implements github.com/egoist/mygo/audio.Decoder so raw streaming
// s16le mono PCM chunks from Siyin can be played immediately with low latency
// across Windows, macOS, Linux, Android, iOS, and WebAssembly!
type LivePCMDecoder struct {
	rate int

	mu      sync.Mutex
	cond    *sync.Cond
	samples []float32
	pos     int
	eof     bool
	closed  bool
}

// NewLivePCMDecoder creates a streaming audio.Decoder for mono s16le PCM.
func NewLivePCMDecoder(sampleRate int) *LivePCMDecoder {
	if sampleRate <= 0 {
		sampleRate = 24000
	}
	d := &LivePCMDecoder{rate: sampleRate}
	d.cond = sync.NewCond(&d.mu)
	return d
}

// PushPCM appends s16le mono PCM bytes and wakes the audio player.
func (d *LivePCMDecoder) PushPCM(raw []byte) {
	n := len(raw) / 2
	if n == 0 {
		return
	}
	d.mu.Lock()
	if !d.closed {
		for i := 0; i < n; i++ {
			v := int16(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
			d.samples = append(d.samples, float32(v)/32768.0)
		}
		d.cond.Broadcast()
	}
	d.mu.Unlock()
}

// Finish signals that no more PCM bytes will arrive.
func (d *LivePCMDecoder) Finish() {
	d.mu.Lock()
	d.eof = true
	d.cond.Broadcast()
	d.mu.Unlock()
}

// Close aborts playback and unblocks any waiting Read call.
func (d *LivePCMDecoder) Close() error {
	d.mu.Lock()
	d.closed = true
	d.eof = true
	d.cond.Broadcast()
	d.mu.Unlock()
	return nil
}

func (d *LivePCMDecoder) SampleRate() int { return d.rate }
func (d *LivePCMDecoder) Channels() int   { return 1 }
func (d *LivePCMDecoder) Len() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.eof {
		return int64(len(d.samples))
	}
	return -1
}

func (d *LivePCMDecoder) SetPosition(frame int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if frame < 0 {
		frame = 0
	}
	if int(frame) > len(d.samples) {
		frame = int64(len(d.samples))
	}
	d.pos = int(frame)
	return nil
}

func (d *LivePCMDecoder) Read(buf []float32) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.pos >= len(d.samples) && !d.eof && !d.closed {
		d.cond.Wait()
	}
	if d.pos >= len(d.samples) {
		return 0, io.EOF
	}
	n := copy(buf, d.samples[d.pos:])
	d.pos += n
	if d.pos >= len(d.samples) && d.eof {
		return n, io.EOF
	}
	return n, nil
}
