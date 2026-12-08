package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

const (
	SrcSampleRate = 48000
	SrcChannels   = 1
	SrcBits       = 16
)

// WAVFormat describes parsed PCM WAV metadata.
type WAVFormat struct {
	Channels   int
	SampleRate int
	Bits       int
	DataOffset int
	DataSize   uint32
}

// ParseWAVHeader parses a RIFF/WAVE header buffer and returns format + byte offset of PCM data.
func ParseWAVHeader(buf []byte) (WAVFormat, error) {
	if len(buf) < 12 || string(buf[0:4]) != "RIFF" || string(buf[8:12]) != "WAVE" {
		return WAVFormat{}, errors.New("not a RIFF/WAVE payload")
	}
	pos := 12
	var out WAVFormat
	haveFmt := false
	for pos+8 <= len(buf) {
		cid := string(buf[pos : pos+4])
		size := binary.LittleEndian.Uint32(buf[pos+4 : pos+8])
		switch cid {
		case "fmt ":
			if pos+8+16 > len(buf) {
				return WAVFormat{}, errors.New("short fmt chunk")
			}
			body := buf[pos+8 : pos+8+16]
			out.Channels = int(binary.LittleEndian.Uint16(body[2:4]))
			out.SampleRate = int(binary.LittleEndian.Uint32(body[4:8]))
			out.Bits = int(binary.LittleEndian.Uint16(body[14:16]))
			haveFmt = true
		case "data":
			if !haveFmt {
				return WAVFormat{}, errors.New("data chunk before fmt chunk")
			}
			out.DataOffset = pos + 8
			out.DataSize = size
			return out, nil
		}
		// Chunks are word-aligned (padded to even size).
		step := int(size)
		if step%2 == 1 {
			step++
		}
		if step < 0 || pos+8+step < pos {
			return WAVFormat{}, errors.New("corrupt chunk size")
		}
		pos += 8 + step
	}
	return WAVFormat{}, errors.New("no data chunk in header")
}

// WAVHeader constructs a standard 44-byte PCM s16le WAV header.
// Pass dataBytes = 0xFFFFFFFF for streaming WAV headers.
func WAVHeader(sampleRate, channels, bits int, dataBytes uint32) []byte {
	byteRate := uint32(sampleRate * channels * bits / 8)
	blockAlign := uint16(channels * bits / 8)
	riffSize := uint32(0xFFFFFFFF)
	if dataBytes != 0xFFFFFFFF {
		riffSize = 36 + dataBytes
	}
	hdr := make([]byte, 44)
	copy(hdr[0:4], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:8], riffSize)
	copy(hdr[8:12], "WAVE")
	copy(hdr[12:16], "fmt ")
	binary.LittleEndian.PutUint32(hdr[16:20], 16)
	binary.LittleEndian.PutUint16(hdr[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(hdr[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(hdr[28:32], byteRate)
	binary.LittleEndian.PutUint16(hdr[32:34], blockAlign)
	binary.LittleEndian.PutUint16(hdr[34:36], uint16(bits))
	copy(hdr[36:40], "data")
	binary.LittleEndian.PutUint32(hdr[40:44], dataBytes)
	return hdr
}

// S16LEToFloat64 converts mono little-endian signed 16-bit PCM bytes to [-1.0, 1.0].
func S16LEToFloat64(raw []byte) []float64 {
	n := len(raw) / 2
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		v := int16(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
		out[i] = float64(v) / 32768.0
	}
	return out
}

// Float64ToS16LE converts normalized float64 samples to s16le PCM bytes with clamping.
func Float64ToS16LE(samples []float64) []byte {
	if len(samples) == 0 {
		return nil
	}
	out := make([]byte, len(samples)*2)
	for i, s := range samples {
		scaled := s * 32768.0
		if scaled > 32767.0 {
			scaled = 32767.0
		} else if scaled < -32768.0 {
			scaled = -32768.0
		}
		binary.LittleEndian.PutUint16(out[i*2:i*2+2], uint16(int16(math.Round(scaled))))
	}
	return out
}

// SilencePCM returns ms milliseconds of zero s16le mono PCM at sampleRate.
func SilencePCM(ms, sampleRate int) []byte {
	if ms <= 0 || sampleRate <= 0 {
		return nil
	}
	frames := sampleRate * ms / 1000
	return make([]byte, frames*2)
}

// WriteWAVFile writes raw mono 16-bit PCM into a WAV file atomically.
func WriteWAVFile(path string, sampleRate int, pcm []byte) error {
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := f.Write(WAVHeader(sampleRate, 1, 16, uint32(len(pcm)))); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if _, err := f.Write(pcm); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// ReadWAVDurationSeconds inspects a WAV file header and returns duration in seconds.
func ReadWAVDurationSeconds(path string) (float64, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	hdr := make([]byte, 4096)
	n, err := f.Read(hdr)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, 0, err
	}
	wf, err := ParseWAVHeader(hdr[:n])
	if err != nil {
		return 0, 0, err
	}
	if wf.SampleRate <= 0 || wf.Channels <= 0 || wf.Bits <= 0 {
		return 0, 0, fmt.Errorf("invalid wav format: %+v", wf)
	}
	info, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	dataBytes := int64(wf.DataSize)
	maxBytes := info.Size() - int64(wf.DataOffset)
	if wf.DataSize == 0xFFFFFFFF || dataBytes > maxBytes {
		dataBytes = maxBytes
	}
	bytesPerSec := float64(wf.SampleRate * wf.Channels * (wf.Bits / 8))
	return float64(dataBytes) / bytesPerSec, wf.SampleRate, nil
}

// WaveformPeaks computes bars normalized amplitude peaks (0..1) from a 16-bit mono WAV file.
func WaveformPeaks(path string, bars int) ([]float64, error) {
	if bars <= 0 {
		bars = 180
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	hdr := make([]byte, 4096)
	n, err := f.Read(hdr)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	wf, err := ParseWAVHeader(hdr[:n])
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	dataBytes := info.Size() - int64(wf.DataOffset)
	totalFrames := dataBytes / 2
	if totalFrames <= 0 {
		return make([]float64, bars), nil
	}

	peaks := make([]float64, bars)
	buf := make([]byte, 2048)
	for i := 0; i < bars; i++ {
		frameStart := int64(i) * totalFrames / int64(bars)
		readFrames := totalFrames / int64(bars)
		if readFrames < 1 {
			readFrames = 1
		}
		if readFrames > 1024 {
			readFrames = 1024
		}
		if _, err := f.Seek(int64(wf.DataOffset)+frameStart*2, io.SeekStart); err != nil {
			break
		}
		rn, _ := f.Read(buf[:readFrames*2])
		var peak float64
		for j := 0; j+1 < rn; j += 2 {
			v := int16(binary.LittleEndian.Uint16(buf[j : j+2]))
			a := math.Abs(float64(v)) / 32768.0
			if a > peak {
				peak = a
			}
		}
		peaks[i] = peak
	}
	return peaks, nil
}
