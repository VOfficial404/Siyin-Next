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

// NewResampler initializes a streaming anti-aliased resampler.
func NewResampler(srcRate, outRate int) *Resampler {
	if srcRate <= 0 {
		srcRate = SrcSampleRate
	}
	if outRate <= 0 {
		outRate = srcRate
	}
	ratio := float64(srcRate) / float64(outRate)
	half := 31 // 63 taps total
	taps := designLowpassFIR(half*2+1, ratio)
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
		r.buf = make([]float64, r.half)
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
		r.buf = append(r.buf, make([]float64, r.half)...)
	}

	limit := float64(len(r.buf) - r.half)
	if r.pos >= limit {
		return nil
	}

	// Fast path for exact integer decimation (e.g. 48kHz -> 24kHz, ratio = 2.0):
	// direct FIR convolution at integer center indices.
	isInt2 := math.Abs(r.ratio-2.0) < 1e-9
	est := int(math.Floor((limit-r.pos)/r.ratio)) + 1
	out := make([]float64, 0, max(est, 0))

	if isInt2 {
		for r.pos < limit {
			c := int(math.Round(r.pos))
			if c-r.half < 0 || c+r.half >= len(r.buf) {
				break
			}
			var acc float64
			base := c - r.half
			for k, coeff := range r.taps {
				acc += r.buf[base+k] * coeff
			}
			out = append(out, acc)
			r.pos += r.ratio
		}
	} else {
		// General ratio: filter at adjacent integer points and interpolate.
		for r.pos < limit-1 {
			c0 := int(math.Floor(r.pos))
			frac := r.pos - float64(c0)
			if c0-r.half < 0 || c0+1+r.half >= len(r.buf) {
				break
			}
			var acc0, acc1 float64
			base0 := c0 - r.half
			base1 := base0 + 1
			for k, coeff := range r.taps {
				acc0 += r.buf[base0+k] * coeff
				acc1 += r.buf[base1+k] * coeff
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
