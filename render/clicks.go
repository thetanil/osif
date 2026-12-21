package render

import "math"

// ClickThreshold is the ClickScore above which output is taken to click.
// Clean output, including drum hits and fast envelopes, scores below 3; a
// sudden step in gain, a voice that stops dead or a hard ping-pong turn
// scores 15 or more.
const ClickThreshold = 5

// ClickScore measures how much rendered audio clicks. A click is a sudden
// burst of high frequencies that the sound around it does not have, so the
// score compares each millisecond of the output with its neighbours:
//
//  1. Mix the channels to mono and take the third difference of the
//     samples, a steep high-pass filter that is near zero for smooth audio
//     and large where the waveform has a step or a corner.
//  2. Take the largest value of that in each block of 1 ms.
//  3. Score each block as its value over the largest value among the blocks
//     from 3 to 50 ms before and after it. The 2 ms on either side are left
//     out, so that a click spread over two blocks still stands out.
//  4. Return the highest block score and the time of that block in seconds.
//
// A block of near silence, quieter than a thousandth of the loudest block,
// is compared with that level instead, so silence never scores high on its
// own. A periodic sharp feature, such as the crest of a bright waveform,
// scores near 1, because the same feature is in the neighbouring blocks.
//
// The score is a heuristic, not a measure of what a listener hears. It finds
// steps and corners that stand out from the surrounding sound by a factor; it
// does not find a click masked by louder high frequencies around it, and it
// can score a sound's own sharp attack after silence a little above 1.
func ClickScore(channels [][]float64, rate int) (score, at float64) {
	if len(channels) == 0 {
		return 0, 0
	}
	// Silence on either side, so that sound starting at the first sample or
	// stopping at the last is measured too.
	const pad = 3
	n := len(channels[0]) + 2*pad
	mono := make([]float64, n)
	for _, ch := range channels {
		for i, v := range ch {
			mono[pad+i] += v / float64(len(channels))
		}
	}
	block := max(1, int(math.Round(float64(rate)/1000)))
	var peaks []float64
	for i := 0; i+3 < n; i += block {
		p := 0.0
		for j := i; j < i+block && j+3 < n; j++ {
			p = math.Max(p, math.Abs(mono[j+3]-3*mono[j+2]+3*mono[j+1]-mono[j]))
		}
		peaks = append(peaks, p)
	}
	loudest := 0.0
	for _, p := range peaks {
		loudest = math.Max(loudest, p)
	}
	if loudest == 0 {
		return 0, 0
	}
	const near, far = 2, 50
	for b, p := range peaks {
		ref := loudest * 1e-3
		for k := b - far; k <= b+far; k++ {
			if k >= 0 && k < len(peaks) && (k < b-near || k > b+near) {
				ref = math.Max(ref, peaks[k])
			}
		}
		if s := p / ref; s > score {
			score, at = s, math.Max(0, float64(b*block-pad)/float64(rate))
		}
	}
	return score, at
}
