package render

import (
	"math"

	"github.com/thetanil/osif/v2/osifmeta"
)

// MaxFilterQ is the Q of the filter's resonant stage at a resonance of 1.
//
// The format leaves the filter's response to the implementation (section 8).
// Each voice filters each channel with a state-variable filter in the
// trapezoidal form of Andrew Simper (Cytomic), which stays stable and
// smooth while its cutoff moves every sample:
//
//   - A slope of 12 dB is one two-pole stage, and 24 dB is two in series.
//   - Low-pass and high-pass at 24 dB use the Q of a fourth-order Butterworth
//     filter, 0.541 and 1.307, and resonance raises the second stage's Q.
//   - Band-pass is normalised to unity gain at the centre frequency, and
//     notch removes the centre frequency. At 24 dB both stages share one Q.
//   - Resonance r from 0 to 1 sets the Q of the resonant stage to
//     q0 · (MaxFilterQ / q0)^r, where q0 is its Q at r = 0 (1/√2 for a
//     single stage). At 1 the peak is strong but the filter never
//     self-oscillates.
//   - The cutoff is limited to MinCutoff and to 0.45 times the output
//     sample rate, below the Nyquist frequency.
//   - Unless declicking is off, the cutoff, in octaves, and the resonance
//     follow their control values through a one-pole filter with the time
//     constant GainTimeConstant, so a step in either does not click.
//
// The trace records the cutoff and resonance after combination (section
// 9.2), before that smoothing and limiting.
const MaxFilterQ = 8

// MinCutoff is the lowest cutoff the filter uses, in Hz.
const MinCutoff = 10

const (
	butterworthQ  = math.Sqrt2 / 2
	butterworth4a = 0.5411961001461970 // Q of the first stage of a 4th-order Butterworth
	butterworth4b = 1.3065629648763766 // and of the second
)

// filterState is one channel of a voice's filter: two stages, and the
// smoothed cutoff, in octaves above 1 Hz, and resonance.
type filterState struct {
	stage  [2]svf
	logHz  float64
	res    float64
	primed bool
}

type svf struct{ ic1, ic2 float64 }

// tick runs one sample through a stage with g = tan(π fc / fs) and damping
// k = 1/Q, and returns the output for the filter's mode.
func (s *svf) tick(x, g, k float64, mode string) float64 {
	a1 := 1 / (1 + g*(g+k))
	a2 := g * a1
	a3 := g * a2
	v3 := x - s.ic2
	v1 := a1*s.ic1 + a2*v3
	v2 := s.ic2 + a2*s.ic1 + a3*v3
	s.ic1 = 2*v1 - s.ic1
	s.ic2 = 2*v2 - s.ic2
	switch mode {
	case "highpass":
		return x - k*v1 - v2
	case "bandpass":
		return k * v1
	case "notch":
		return x - k*v1
	}
	return v2
}

// filterCoefs smooths the voice's cutoff and resonance towards their control
// values and returns g and the damping of the two stages. The smoothing state
// is kept on the left channel's filter.
func (r *renderer) filterCoefs(v *voice, cutoff, res float64) (g, k1, k2 float64) {
	fs := &v.filter[0]
	target := math.Log2(math.Max(MinCutoff, math.Min(0.45*r.outRate, cutoff)))
	if !fs.primed {
		fs.logHz, fs.res, fs.primed = target, res, true
	} else {
		fs.logHz += r.smooth * (target - fs.logHz)
		fs.res += r.smooth * (res - fs.res)
	}
	g = math.Tan(math.Pi * math.Exp2(fs.logHz) / r.outRate)
	q := func(q0 float64) float64 { return q0 * math.Pow(MaxFilterQ/q0, fs.res) }
	f := r.filter
	switch {
	case f.SlopeOrDefault() != 24:
		return g, 1 / q(butterworthQ), 0
	case f.Mode == "lowpass" || f.Mode == "highpass":
		return g, 1 / butterworth4a, 1 / q(butterworth4b)
	default:
		k := 1 / q(butterworthQ)
		return g, k, k
	}
}

// process filters one sample of one channel.
func (fs *filterState) process(x, g, k1, k2 float64, f *osifmeta.Filter) float64 {
	y := fs.stage[0].tick(x, g, k1, f.Mode)
	if f.SlopeOrDefault() == 24 {
		y = fs.stage[1].tick(y, g, k2, f.Mode)
	}
	return y
}
