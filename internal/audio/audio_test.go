package audio

import (
	"math"
	"testing"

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
