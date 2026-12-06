package main

import (
	"math"
	"math/bits"
	"math/cmplx"
	"sort"
)

// Audio fingerprints for finding a series' intro and credits: the same theme plays in every
// episode, so two episodes' audio has one long stretch in common. Each ~46 ms of sound gets a
// 32-bit hash of how its energy moves across 33 frequency bands (300–2000 Hz) from the frame
// before (the Philips / Haitsma–Kalker fingerprint). Two episodes vote on how far apart their
// equal hashes are; along the best few alignments the longest stretch where the hashes stay
// close (few differing bits) is the shared part.

const (
	fpRate  = 5512
	fpFrame = 2048 // samples per frame (~372 ms)
	fpHop   = 64   // ~11.6 ms: 31/32 overlap, so where a sound starts between steps barely matters
	fpBands = 33
)

// fpSec is the length of one fingerprint step in seconds.
const fpSec = float64(fpHop) / fpRate

func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := 0; k < size/2; k++ {
				u, v := a[start+k], a[start+k+size/2]*wk
				a[start+k], a[start+k+size/2] = u+v, u-v
				wk *= w
			}
		}
	}
}

// fingerprint: one hash per hop of 16-bit mono PCM at fpRate.
func fingerprint(pcm []int16) []uint32 {
	if len(pcm) < fpFrame*2 {
		return nil
	}
	// band edges, log-spaced 300–2000 Hz, as FFT bins
	var edges [fpBands + 1]int
	for b := 0; b <= fpBands; b++ {
		f := 300 * math.Pow(2000.0/300, float64(b)/fpBands)
		edges[b] = int(f * fpFrame / fpRate)
	}
	win := make([]float64, fpFrame)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fpFrame-1))
	}
	buf := make([]complex128, fpFrame)
	n := (len(pcm)-fpFrame)/fpHop + 1
	out := make([]uint32, 0, n)
	var prev, cur [fpBands]float64
	for f := 0; f < n; f++ {
		o := f * fpHop
		for i := 0; i < fpFrame; i++ {
			buf[i] = complex(float64(pcm[o+i])*win[i], 0)
		}
		fft(buf)
		for b := 0; b < fpBands; b++ {
			e := 0.0
			for k := edges[b]; k < edges[b+1] || k == edges[b]; k++ {
				r, im := real(buf[k]), imag(buf[k])
				e += r*r + im*im
			}
			cur[b] = e
		}
		if f > 0 {
			var h uint32
			for m := 0; m < 32; m++ {
				if (cur[m]-cur[m+1])-(prev[m]-prev[m+1]) > 0 {
					h |= 1 << m
				}
			}
			out = append(out, h)
		}
		prev = cur
	}
	return out
}

// fpMatch: the longest stretch a and b have in common, as step indexes in each
// (end exclusive), and how close it is (mean share of differing bits, 0…1). ok=false: none at least minLen steps.
type fpSpan struct {
	A0, A1, B0, B1 int
	BER            float64
}

func fpMatch(a, b []uint32, minLen, maxLen int) (fpSpan, bool) {
	if len(a) == 0 || len(b) == 0 {
		return fpSpan{}, false
	}
	// votes for "b is d steps after a"
	idx := map[uint32][]int32{}
	for j, h := range b {
		idx[h] = append(idx[h], int32(j))
	}
	votes := map[int]int{}
	for i, h := range a {
		l := idx[h]
		if len(l) > 40 { // a hash that's everywhere (silence, hum) says nothing
			continue
		}
		for _, j := range l {
			votes[int(j)-i]++
		}
	}
	type dv struct{ d, v int }
	var top []dv
	for d, v := range votes {
		// neighbours count too: an alignment can be off by a step
		top = append(top, dv{d, v + votes[d-1]/2 + votes[d+1]/2})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].v > top[j].v })
	if len(top) > 8 {
		top = top[:8]
	}
	const win = 86      // ~1 s smoothing
	const thresh = 0.33 // the same sound stays well under; unrelated sound is ~0.5
	best, found := fpSpan{}, false
	for _, t := range top {
		if t.v < 8 {
			break
		}
		d := t.d
		i0 := max(0, -d)
		i1 := min(len(a), len(b)-d)
		if i1-i0 < minLen {
			continue
		}
		ber := make([]float64, i1-i0)
		for i := i0; i < i1; i++ {
			ber[i-i0] = float64(bits.OnesCount32(a[i]^b[i+d])) / 32
		}
		// moving average, then the longest run under the threshold
		sm := make([]float64, len(ber))
		sum := 0.0
		for i := range ber {
			sum += ber[i]
			if i >= win {
				sum -= ber[i-win]
			}
			sm[i] = sum / float64(min(i+1, win))
		}
		runStart := -1
		for i := 0; i <= len(sm); i++ {
			if i < len(sm) && sm[i] < thresh {
				if runStart < 0 {
					runStart = i
				}
				continue
			}
			if runStart >= 0 {
				// the average lags the edges by about half a window: take it back
				s, e := max(0, runStart-win/2), min(len(sm), i-win/2+1)
				if e-s >= minLen && (maxLen <= 0 || e-s <= maxLen) && e-s > best.A1-best.A0 {
					m := 0.0
					for k := s; k < e; k++ {
						m += ber[k]
					}
					best = fpSpan{A0: s + i0, A1: e + i0, B0: s + i0 + d, B1: e + i0 + d, BER: m / float64(e-s)}
					found = true
				}
				runStart = -1
			}
		}
	}
	return best, found
}

// steps: seconds as a number of fingerprint steps
func steps(sec float64) int { return int(sec / fpSec) }
