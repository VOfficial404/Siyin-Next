package audio

import "math"

// Resampler performs streaming, phase-continuous, anti-aliased sample-rate
// conversion. Specifically, for 48kHz -> 24kHz downsampling it applies a
// 63-tap Blackman-windowed sinc low-pass FIR filter (cutoff at 0.45 * Nyquist_out,
// ~74 dB stopband attenuation) before decimation, eliminating the aliasing
// distortion present in raw linear decimation.
type Resampler struct {
	srcRate int
	outRate int
	ratio   float64
	taps    []float64
	half    int
	buf     []float64 // rolling unconsumed input samples
	pos     float64   // next output sampling position relative to buf[0]
	started bool
}

const (
	defaultFIRHalf = 31
	defaultFIRTaps = defaultFIRHalf*2 + 1 // 63 taps
)

var (
	defaultTaps2x = designLowpassFIR(defaultFIRTaps, 2.0)
	zeroPad31     [defaultFIRHalf]float64
)

// NewResampler initializes a streaming anti-aliased resampler.
func NewResampler(srcRate, outRate int) *Resampler {
	if srcRate <= 0 {
		srcRate = SrcSampleRate
	}
	if outRate <= 0 {
		outRate = srcRate
	}
	ratio := float64(srcRate) / float64(outRate)
	half := defaultFIRHalf // 63 taps total
	var taps []float64
	if math.Abs(ratio-2.0) < 1e-9 {
		taps = defaultTaps2x
	} else {
		taps = designLowpassFIR(half*2+1, ratio)
	}
	return &Resampler{
		srcRate: srcRate,
		outRate: outRate,
		ratio:   ratio,
		taps:    taps,
		half:    half,
	}
}

// designLowpassFIR creates a normalized Blackman-windowed sinc FIR filter.
// When downsampling (ratio > 1), cutoff is set safely below the output Nyquist
// frequency (0.45 / ratio of srcRate) to prevent aliasing of sibilants/frictions.
func designLowpassFIR(n int, ratio float64) []float64 {
	taps := make([]float64, n)
	center := float64(n-1) / 2.0
	// Normalized cutoff frequency relative to srcRate (Nyquist = 0.5).
	fc := 0.45
	if ratio > 1.0 {
		fc = 0.45 / ratio
	}
	var sum float64
	for i := 0; i < n; i++ {
		x := float64(i) - center
		var h float64
		if math.Abs(x) < 1e-12 {
			h = 2.0 * fc
		} else {
			h = math.Sin(2.0*math.Pi*fc*x) / (math.Pi * x)
		}
		// Blackman window for ~74 dB stopband rejection.
		w := 0.42 - 0.5*math.Cos(2.0*math.Pi*float64(i)/float64(n-1)) +
			0.08*math.Cos(4.0*math.Pi*float64(i)/float64(n-1))
		taps[i] = h * w
		sum += taps[i]
	}
	if sum != 0 {
		for i := range taps {
			taps[i] /= sum
		}
	}
	return taps
}

// Convert processes the next streaming chunk of mono float64 samples.
// Pass final=true on the last call to flush remaining buffered samples.
func (r *Resampler) Convert(samples []float64, final bool) []float64 {
	if r.srcRate == r.outRate {
		if len(samples) == 0 {
			return nil
		}
		out := make([]float64, len(samples))
		copy(out, samples)
		return out
	}

	if !r.started && (len(samples) > 0 || final) {
		// Pre-pad with half zeros so phase aligns cleanly at sample 0.
		// Reserve room for rolling tail + final zero-pad (3*half) + chunk size
		// so streaming chunks and the final flush never reallocate r.buf.
		r.buf = make([]float64, r.half, r.half*3+len(samples))
		r.pos = float64(r.half)
		r.started = true
	}
	if len(samples) > 0 {
		r.buf = append(r.buf, samples...)
	}
	if !r.started {
		return nil
	}
	if final {
		// Append half zeros to flush tail through FIR kernel.
		if r.half == defaultFIRHalf {
			r.buf = append(r.buf, zeroPad31[:]...)
		} else {
			r.buf = append(r.buf, make([]float64, r.half)...)
		}
	}

	limit := float64(len(r.buf) - r.half)
	if r.pos >= limit {
		return nil
	}

	// Fast path for exact integer decimation (e.g. 48kHz -> 24kHz, ratio = 2.0):
	// exploit exact 63-tap FIR symmetry (taps[k] == taps[62-k]) to halve multiplies
	// and use bounded window slicing + BCE hints to eliminate bounds checks.
	isInt2 := math.Abs(r.ratio-2.0) < 1e-9
	var out []float64

	if isInt2 && r.half == defaultFIRHalf && len(r.taps) == defaultFIRTaps {
		taps := r.taps[:32]
		_ = taps[31]
		buf := r.buf
		lim := len(buf) - defaultFIRHalf
		c := int(math.Round(r.pos))
		if c >= defaultFIRHalf && c < lim {
			nOut := (lim-1-c)/2 + 1
			out = make([]float64, nOut)
			base := c - defaultFIRHalf
			for i := range out {
				win := buf[base : base+defaultFIRTaps]
				_ = win[62]
				acc := win[31] * taps[31]
				for k := 0; k < 31; k++ {
					acc += (win[k] + win[62-k]) * taps[k]
				}
				out[i] = acc
				base += 2
			}
			c += nOut * 2
		}
		r.pos = float64(c)
	} else {
		// General ratio: filter at adjacent integer points and interpolate.
		est := int(math.Floor((limit-r.pos)/r.ratio)) + 1
		out = make([]float64, 0, max(est, 0))
		half := r.half
		nTaps := len(r.taps)
		buf := r.buf
		bufLen := len(buf)
		symmetric := nTaps == half*2+1
		for r.pos < limit-1 {
			c0 := int(math.Floor(r.pos))
			frac := r.pos - float64(c0)
			base0 := c0 - half
			if base0 < 0 || base0+nTaps >= bufLen {
				break
			}
			var acc0, acc1 float64
			win0 := buf[base0 : base0+nTaps]
			win1 := buf[base0+1 : base0+1+nTaps]
			if symmetric {
				taps := r.taps[:half+1]
				_ = win0[nTaps-1]
				_ = win1[nTaps-1]
				acc0 = win0[half] * taps[half]
				acc1 = win1[half] * taps[half]
				last := nTaps - 1
				for k := 0; k < half; k++ {
					coeff := taps[k]
					acc0 += (win0[k] + win0[last-k]) * coeff
					acc1 += (win1[k] + win1[last-k]) * coeff
				}
			} else {
				for k, coeff := range r.taps {
					acc0 += win0[k] * coeff
					acc1 += win1[k] * coeff
				}
			}
			out = append(out, acc0*(1.0-frac)+acc1*frac)
			r.pos += r.ratio
		}
	}

	// Discard samples no longer needed by the FIR window.
	drop := int(math.Floor(r.pos)) - r.half
	if drop > 0 && drop < len(r.buf) {
		copy(r.buf, r.buf[drop:])
		r.buf = r.buf[:len(r.buf)-drop]
		r.pos -= float64(drop)
	}
	return out
}
