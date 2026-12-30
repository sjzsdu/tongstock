package desktop

import (
	"math"
	"math/cmplx"
	"sort"
)

// FourierComponent is one sinusoidal component of a decomposed series:
// its frequency bin, its period in bars, its amplitude, its phase and the
// share of the detrended energy it carries.
type FourierComponent struct {
	Index     int
	Period    float64
	Freq      float64
	Amplitude float64
	Phase     float64
	Share     float64
	Coeff     complex128
	// Stage is where the component stands at the last bar of the series:
	// how far it has gone since its trough, and what that leaves ahead.
	Stage FourierStage
}

// FourierStage is one cycle's place at the last bar, in the words the tab
// uses: the reader wants to know whether the cycle is pushing the price up
// or down now, not what a phase angle is.
type FourierStage struct {
	// Progress is the fraction of the cycle since its trough: 0 is the
	// trough, 0.5 the peak, 1 the trough again.
	Progress float64
	// Label is the short word of the stage: 谷底 / 上行 / 峰顶 / 下行.
	Label string
	// Word says the same in a sentence: what the stage means for the
	// price.
	Word string
	// DaysToPeak and DaysToTrough count the trading days from the last
	// bar to the next turning point of the cycle.
	DaysToPeak   float64
	DaysToTrough float64
}

// FourierView is the result of decomposing one series of closes: the
// original and reconstructed series, the linear trend that was removed
// first, the spectrum and the dominant components.
type FourierView struct {
	N             int
	TopK          int
	Ok            bool
	Original      []float64
	Trend         []float64
	Reconstructed []float64
	Spectrum      []float64
	Components    []FourierComponent
	Top           []FourierComponent
	// TrendEnd is the trend at the last bar, CycleOffsetPct how far the
	// kept components put the price above it (negative below): the
	// cyclical part of the price, in percent of the trend.
	TrendEnd       float64
	CycleOffsetPct float64
}

// fourierComponentCounts are the numbers of components the tab can keep.
var fourierComponentCounts = []int{3, 5, 8, 12}

// computeFourier decomposes the closes of points into a linear trend plus
// sinusoidal components. The trend is removed first, because a stock's
// price is dominated by its drift and the Fourier bins would otherwise
// only describe that drift. The components are sorted by amplitude, and
// the top topK of them are summed back (with the trend) to give the
// reconstructed series.
func computeFourier(points []KlinePoint, topK int) FourierView {
	out := FourierView{TopK: topK}
	n := len(points)
	if n < 16 {
		return out
	}
	if topK <= 0 {
		topK = 5
	}
	closes := make([]float64, n)
	for i, p := range points {
		closes[i] = p.Close
	}
	// Linear trend through the closes: y = a + b*i.
	var sx, sy, sxx, sxy float64
	for i := 0; i < n; i++ {
		x := float64(i)
		sx += x
		sy += closes[i]
		sxx += x * x
		sxy += x * closes[i]
	}
	den := float64(n)*sxx - sx*sx
	var a, b float64
	if den != 0 {
		b = (float64(n)*sxy - sx*sy) / den
		a = (sy - b*sx) / float64(n)
	}
	trend := make([]float64, n)
	resid := make([]float64, n)
	for i := 0; i < n; i++ {
		trend[i] = a + b*float64(i)
		resid[i] = closes[i] - trend[i]
	}
	half := n / 2
	// Raw complex coefficients X[k] = sum_t resid[t] * exp(-i*2*pi*k*t/n).
	coeffs := make([]complex128, half+1)
	for k := 0; k <= half; k++ {
		var re, im float64
		for t := 0; t < n; t++ {
			angle := 2 * math.Pi * float64(k) * float64(t) / float64(n)
			re += resid[t] * math.Cos(angle)
			im -= resid[t] * math.Sin(angle)
		}
		coeffs[k] = complex(re, im)
	}
	// Amplitudes: the two-sided spectrum folded into one side.
	amps := make([]float64, half+1)
	for k := 0; k <= half; k++ {
		amp := cmplx.Abs(coeffs[k])
		if k == 0 || k == half {
			amps[k] = amp / float64(n)
		} else {
			amps[k] = 2 * amp / float64(n)
		}
	}
	// Energy of each bin (k>=1), for the share figures.
	energies := make([]float64, half+1)
	var energySum float64
	for k := 1; k < half; k++ {
		e := float64(n) * amps[k] * amps[k] / 2
		energies[k] = e
		energySum += e
	}
	comps := make([]FourierComponent, 0, half-1)
	for k := 1; k < half; k++ {
		period := float64(n) / float64(k)
		share := 0.0
		if energySum > 0 {
			share = energies[k] / energySum
		}
		comps = append(comps, FourierComponent{
			Index:     k,
			Period:    period,
			Freq:      float64(k) / float64(n),
			Amplitude: amps[k],
			Phase:     cmplx.Phase(coeffs[k]),
			Share:     share,
			Coeff:     coeffs[k],
		})
	}
	// Sort by amplitude, highest first.
	sort.Slice(comps, func(i, j int) bool {
		if comps[i].Amplitude != comps[j].Amplitude {
			return comps[i].Amplitude > comps[j].Amplitude
		}
		return comps[i].Index < comps[j].Index
	})
	if topK > len(comps) {
		topK = len(comps)
	}
	top := make([]FourierComponent, topK)
	copy(top, comps[:topK])
	// Reconstruct: trend plus the selected components. A selected bin k
	// contributes (2/n)*Re(X[k]*exp(i*2*pi*k*t/n)); the conjugate bin
	// is implied by the real series.
	recon := make([]float64, n)
	copy(recon, trend)
	selected := make(map[int]bool, topK)
	for _, c := range top {
		selected[c.Index] = true
	}
	for k := 1; k < half; k++ {
		if !selected[k] {
			continue
		}
		ck := coeffs[k]
		for t := 0; t < n; t++ {
			angle := 2 * math.Pi * float64(k) * float64(t) / float64(n)
			recon[t] += real(ck*cmplx.Exp(complex(0, angle))) * (2.0 / float64(n))
		}
	}
	// Spectrum slice (amplitude per bin, index = bin).
	spectrum := make([]float64, half+1)
	copy(spectrum, amps)

	out.N = n
	out.Ok = true
	out.Original = closes
	out.Trend = trend
	out.Reconstructed = recon
	out.Spectrum = spectrum
	out.Components = comps
	out.Top = top
	// Where the kept components stand now, and how far they put the price
	// from the trend: the two figures the reader acts on.
	out.TrendEnd = trend[n-1]
	if trend[n-1] != 0 {
		out.CycleOffsetPct = 100 * (recon[n-1] - trend[n-1]) / trend[n-1]
	}
	for i := range out.Top {
		out.Top[i].Stage = fourierStageAt(out.Top[i], n-1, n)
	}
	return out
}

// fourierStageAt says where one component stands at bar last of a series of
// n bars: the fraction of its cycle gone since the trough, and the trading
// days left to its next peak and trough.
func fourierStageAt(c FourierComponent, last, n int) FourierStage {
	if c.Period <= 0 || n <= 0 {
		return FourierStage{}
	}
	// The contribution of the bin at bar t is |X[k]|·cos(2πkt/n + φ):
	// the angle tells the place in the cycle, φ being the phase of X[k].
	theta := 2*math.Pi*float64(c.Index)*float64(last)/float64(n) + c.Phase
	progress := math.Mod((theta-math.Pi)/(2*math.Pi), 1)
	if progress < 0 {
		progress += 1
	}
	stage := FourierStage{
		Progress:     progress,
		Label:        "谷底",
		Word:         "谷底附近（由弱转强）",
		DaysToPeak:   positiveMod(0.5-progress) * c.Period,
		DaysToTrough: positiveMod(1-progress) * c.Period,
	}
	switch {
	case progress < 0.125 || progress >= 0.875:
		// Just past the trough: the cycle turns from weak to strong.
	case progress < 0.375:
		stage.Label, stage.Word = "上行", "上行段（周期强势）"
	case progress < 0.625:
		stage.Label, stage.Word = "峰顶", "峰顶附近（由强转弱）"
	default:
		stage.Label, stage.Word = "下行", "下行段（周期弱势）"
	}
	return stage
}

// fourierStrengthLabel is the word for the share of one component: little
// energy means the cycle is noise, whatever its period is.
func fourierStrengthLabel(share float64) string {
	switch {
	case share >= 0.2:
		return "强"
	case share >= 0.1:
		return "中"
	default:
		return "弱"
	}
}

// positiveMod is x modulo 1, kept in [0,1): the fraction of a cycle left
// after x took out the whole ones.
func positiveMod(x float64) float64 {
	v := math.Mod(x, 1)
	if v < 0 {
		v += 1
	}
	return v
}
