// Package analysis provides deterministic heuristics for waveform analysis.
package analysis

import (
	"fmt"
	"math"
	"strings"
)

// Screen geometry constants matching Rigol scope hardware.
const (
	screenVDivisions   = 8    // Rigol scopes are 8 divisions tall
	noiseFillFraction  = 0.10 // below 10%: suppress all analysis (likely noise)
	lowFillFraction    = 0.20 // 10–20%: real signal but low amplitude
	crossingHysteresis = 0.25 // Schmitt-trigger band = (Vpp/2) × 0.25
)

// WaveformData is the input structure for DescribeWaveform, matching the JSON
// format returned by scope.GetWaveform and stored in testdata fixtures.
type WaveformData struct {
	Channel        string    `json:"channel"`
	Points         int       `json:"points"`
	TimeIncrementS float64   `json:"time_increment_s"`
	TimeStartS     float64   `json:"time_start_s"`
	TimeEndS       float64   `json:"time_end_s"`
	VminV          float64   `json:"vmin_v"`
	VmaxV          float64   `json:"vmax_v"`
	VmeanV         float64   `json:"vmean_v"`
	YScaleVPerDiv  *float64  `json:"y_scale_v_per_div"` // nil if scope didn't respond
	YOffsetV       *float64  `json:"y_offset_v"`
	TimesS         []float64 `json:"times_s"`
	VoltagesV      []float64 `json:"voltages_v"`
}

// DescribeWaveform produces a human-readable analysis of a waveform capture.
func DescribeWaveform(data WaveformData) string {
	voltages := data.VoltagesV
	times := data.TimesS
	n := len(voltages)
	vmin := data.VminV
	vmax := data.VmaxV
	vmean := data.VmeanV
	vpp := vmax - vmin
	tStart := data.TimeStartS
	tEnd := data.TimeEndS
	windowS := tEnd - tStart
	xInc := data.TimeIncrementS
	ch := data.Channel

	var lines []string
	lines = append(lines, fmt.Sprintf("=== Waveform: %s ===", ch))

	lines = append(lines, fmt.Sprintf(
		"Window : %s → %s  (%s total, %s/point, %d pts)",
		fmtSI(tStart, "s"), fmtSI(tEnd, "s"),
		fmtSI(windowS, "s"), fmtSI(xInc, "s"), n,
	))

	lines = append(lines, fmt.Sprintf(
		"Voltage: Vpp=%s, Vmin=%s, Vmax=%s, DC offset=%s",
		fmtSI(vpp, "V"), fmtSI(vmin, "V"), fmtSI(vmax, "V"), fmtSI(vmean, "V"),
	))

	// Vertical scale context (noise floor detection).
	var fillFrac *float64
	var fullScaleVpp float64
	if data.YScaleVPerDiv != nil {
		fullScaleVpp = *data.YScaleVPerDiv * screenVDivisions
		f := vpp / fullScaleVpp
		fillFrac = &f
		lines = append(lines, fmt.Sprintf(
			"Vert   : %s/div, %s full screen (%d div) — signal fills %.1f%% of vertical range",
			fmtSI(*data.YScaleVPerDiv, "V"), fmtSI(fullScaleVpp, "V"),
			screenVDivisions, f*100,
		))
	}

	// Early return for noise floor captures.
	if fillFrac != nil && *fillFrac < noiseFillFraction {
		divsPP := vpp / *data.YScaleVPerDiv
		lines = append(lines, "Shape  : low-amplitude / likely noise — frequency & shape interpretation suppressed")
		lines = append(lines, "")
		lines = append(lines, "Warnings:")
		lines = append(lines, fmt.Sprintf(
			"  ⚠ Vpp (%s) is only %.1f%% of the %s vertical full-scale window (%s/div, ≈%.2f divisions peak-to-peak). "+
				"At this level the trace is dominated by noise / ADC quantisation, so any frequency or shape "+
				"reading would be meaningless. Reduce V/div (zoom in vertically) until the signal fills a few "+
				"divisions, then re-capture — or check the probe/connection if you expected a larger signal.",
			fmtSI(vpp, "V"), *fillFrac*100, fmtSI(fullScaleVpp, "V"),
			fmtSI(*data.YScaleVPerDiv, "V"), divsPP,
		))
		return strings.Join(lines, "\n")
	}

	// Zero-crossing with hysteresis.
	vC := make([]float64, n)
	for i, v := range voltages {
		vC[i] = v - vmean
	}
	hyst := (vpp / 2) * crossingHysteresis
	crossings := hystereticCrossings(vC, times, hyst)

	// Pulse / square wave detection (bimodal — most points near rails).
	railThr := vpp * 0.15
	nearRail := 0
	for _, v := range voltages {
		if math.Abs(v-vmin) < railThr || math.Abs(v-vmax) < railThr {
			nearRail++
		}
	}
	isPulse := float64(nearRail)/float64(n) > 0.70 && vpp > 1e-3

	var freqEst, periodEst, crossingFreq float64
	var halfPeriods []float64

	switch {
	case vpp < 1e-3:
		lines = append(lines, "Shape  : DC / flat (Vpp < 1 mV)")

	case isPulse:
		above := 0
		for _, v := range voltages {
			if v > vmean {
				above++
			}
		}
		duty := float64(above) / float64(n) * 100
		lines = append(lines, fmt.Sprintf("Shape  : pulse / square wave (~%.0f%% duty cycle)", duty))

	case len(crossings) < 2:
		diffs := voltages[1:]
		if len(diffs) > 49 {
			diffs = diffs[:49]
		}
		pos, neg := 0, 0
		for i, v := range diffs {
			d := v - voltages[i]
			if d > 0 {
				pos++
			} else if d < 0 {
				neg++
			}
		}
		nd := len(diffs)
		var shape string
		switch {
		case float64(pos) > float64(nd)*0.7:
			shape = "rising ramp / positive slope"
		case float64(neg) > float64(nd)*0.7:
			shape = "falling ramp / negative slope"
		default:
			shape = "non-periodic / complex"
		}
		lines = append(lines, fmt.Sprintf("Shape  : %s — timebase likely too narrow; widen to see complete cycles", shape))

	default:
		for i := 0; i < len(crossings)-1; i++ {
			halfPeriods = append(halfPeriods, crossings[i+1]-crossings[i])
		}
		avgHP := sum(halfPeriods) / float64(len(halfPeriods))
		periodEst = avgHP * 2
		if periodEst > 0 {
			crossingFreq = 1.0 / periodEst
			freqEst = crossingFreq
		}
		if spectralFreq, ok := spectralFrequency(vC, xInc); ok {
			freqEst = spectralFreq
			periodEst = 1 / spectralFreq
		}
		numCycles := 0.0
		if periodEst > 0 {
			numCycles = windowS / periodEst
		}

		// Envelope detection via RMS of first vs last third.
		third := n / 3
		rmsFirst := rmsSegment(voltages[:third])
		rmsLast := rmsSegment(voltages[n-third:])
		envelopeRatio := 1.0
		if rmsFirst > 0 {
			envelopeRatio = rmsLast / rmsFirst
		}

		var shape string
		switch {
		case envelopeRatio < 0.7:
			decayPct := (1 - envelopeRatio) * 100
			shape = fmt.Sprintf("damped oscillation (RMS amplitude decays ~%.0f%% over capture)", decayPct)
		case envelopeRatio > 1.4:
			growPct := (envelopeRatio - 1) * 100
			shape = fmt.Sprintf("growing oscillation (RMS amplitude grows ~%.0f%% — capture may include startup/ramp-up)", growPct)
		default:
			shape = "sustained oscillation"
		}
		lines = append(lines, fmt.Sprintf("Shape  : %s", shape))
		if freqEst > 0 {
			lines = append(lines, fmt.Sprintf(
				"Freq   : ~%s  (period ~%s,  %.1f cycles visible,  %d zero crossings)",
				fmtSI(freqEst, "Hz"), fmtSI(periodEst, "s"), numCycles, len(crossings),
			))
		}
	}

	// Data quality warnings.
	var warnings []string
	edgeThr := math.Max(vpp*0.05, 4e-3)

	// Low amplitude (10–20% fill).
	if fillFrac != nil && *fillFrac < lowFillFraction {
		warnings = append(warnings, fmt.Sprintf(
			"Low amplitude: Vpp (%s) fills only %.0f%% of the %s vertical window (%s/div). "+
				"The reading is usable but noisy — reduce V/div so the signal fills more of the screen for a cleaner measurement.",
			fmtSI(vpp, "V"), *fillFrac*100, fmtSI(fullScaleVpp, "V"), fmtSI(*data.YScaleVPerDiv, "V"),
		))
	}

	// Clipping: look for flat runs at the rail (not just proximity).
	if !isPulse && vpp > 1e-3 {
		flatEps := math.Max(vpp*0.001, 1e-4)
		railBand := math.Max(vpp*0.03, 1e-3)
		minRun := int(math.Max(float64(n)*0.01, 8))
		flatRun := int(math.Max(float64(maxFlatRun(voltages, vmax, railBand, flatEps)),
			float64(maxFlatRun(voltages, vmin, railBand, flatEps))))
		if flatRun >= minRun {
			warnings = append(warnings, fmt.Sprintf(
				"Possible clipping: flat run of %d samples pinned at the voltage rail. "+
					"Increase V/div or reduce probe attenuation.", flatRun,
			))
		}
	}

	// Period jitter.
	if periodEst > 0 && crossingFreq > 0 && math.Abs(crossingFreq-freqEst)/freqEst < 0.20 && len(halfPeriods) >= 4 {
		sigThr := vpp * 0.15
		var sigHPs []float64
		for i, hp := range halfPeriods {
			if i+1 >= len(crossings) {
				break
			}
			maxAmp := 0.0
			for j, t := range times {
				if t >= crossings[i] && t <= crossings[i+1] {
					if v := math.Abs(vC[j]); v > maxAmp {
						maxAmp = v
					}
				}
			}
			if maxAmp > sigThr {
				sigHPs = append(sigHPs, hp)
			}
		}
		if len(sigHPs) >= 4 {
			hpMean := sum(sigHPs) / float64(len(sigHPs))
			hpStd := stddev(sigHPs, hpMean)
			jitterCV := 0.0
			if hpMean > 0 {
				jitterCV = hpStd / hpMean
			}
			if jitterCV > 0.20 {
				warnings = append(warnings, fmt.Sprintf(
					"Period spacing jitter CV=%.0f%% (over %d significant half-cycles) — "+
						"signal may be non-periodic, frequency-modulated, or aliased. "+
						"Verify sample rate vs signal frequency.",
					jitterCV*100, len(sigHPs),
				))
			}
		}
	}

	// Burst / partial capture.
	if n >= 10 {
		seg := int(math.Max(float64(n/5), 2))
		body := voltages[seg : n-seg]
		if n <= 2*seg {
			body = voltages
		}
		rmsBody := rmsSegment(body)
		if rmsBody > 0 {
			if rmsSegment(voltages[:seg]) < rmsBody*0.15 {
				warnings = append(warnings,
					"Signal is quiet at start then becomes active — burst/transient starts mid-capture. "+
						"Move trigger point earlier or use pre-trigger.")
			}
			if rmsSegment(voltages[n-seg:]) < rmsBody*0.15 {
				warnings = append(warnings,
					"Signal becomes quiet before capture ends — burst/transient ends mid-capture. "+
						"Widen timebase or move trigger point later.")
			}
		}
	}

	// DC baseline wander.
	if periodEst > 0 && xInc > 0 {
		cycSamples := int(math.Round(periodEst / xInc))
		numCycles := windowS / periodEst
		if cycSamples >= 4 && numCycles >= 3 && 2*cycSamples <= n {
			meanHead := sum(voltages[:cycSamples]) / float64(cycSamples)
			meanTail := sum(voltages[n-cycSamples:]) / float64(cycSamples)
			if math.Abs(meanTail-meanHead) > vpp*0.15 && vpp > 1e-3 {
				warnings = append(warnings, fmt.Sprintf(
					"DC baseline shifts %s from start to end — capture may span a transient or settling event.",
					fmtSI(meanTail-meanHead, "V"),
				))
			}
		}
	}

	// Insufficient cycles.
	if len(crossings) < 4 {
		warnings = append(warnings,
			"Fewer than 2 complete cycles captured — FREQUENCY measurement may return "+
				"9.9E37 (scope's invalid sentinel). Widen timebase scale.")
	}

	// Edge alignment.
	if n > 0 && math.Abs(voltages[0]-vmean) > edgeThr {
		warnings = append(warnings, fmt.Sprintf(
			"Left edge = %s (not at mean) — waveform starts mid-cycle. "+
				"Trigger offset or timebase may need adjustment.",
			fmtSI(voltages[0], "V"),
		))
	}
	if n > 0 && math.Abs(voltages[n-1]-vmean) > edgeThr {
		suggested := ""
		if periodEst > 0 {
			suggested = fmt.Sprintf("  To fix: set offset = N×%s − 6×scale for integer N.", fmtSI(periodEst/2, "s"))
		}
		warnings = append(warnings, fmt.Sprintf(
			"Right edge = %s (not at mean) — waveform ends mid-cycle.%s",
			fmtSI(voltages[n-1], "V"), suggested,
		))
	}

	if len(warnings) > 0 {
		lines = append(lines, "")
		lines = append(lines, "Warnings:")
		for _, w := range warnings {
			lines = append(lines, "  ⚠ "+w)
		}
	}

	return strings.Join(lines, "\n")
}

// fmtSI formats value with an SI prefix (e.g. 1350000 Hz → "1.35 MHz").
func fmtSI(value float64, unit string) string {
	if value == 0 {
		return fmt.Sprintf("0 %s", unit)
	}
	absV := math.Abs(value)
	type tier struct {
		threshold float64
		prefix    string
	}
	tiers := []tier{
		{1e9, "G"}, {1e6, "M"}, {1e3, "k"}, {1.0, ""},
		{1e-3, "m"}, {1e-6, "µ"}, {1e-9, "n"},
	}
	for _, t := range tiers {
		if absV >= t.threshold {
			return fmt.Sprintf("%s %s%s", strconv4g(value/t.threshold), t.prefix, unit)
		}
	}
	return fmt.Sprintf("%g %s", value, unit)
}

// strconv4g formats a float with %.4g precision (matching Python's :.4g).
func strconv4g(v float64) string {
	return fmt.Sprintf("%.4g", v)
}

// hystereticCrossings returns interpolated zero-crossing times using a Schmitt-trigger
// state machine. Without hysteresis, noise near the mean inflates the crossing count.
func hystereticCrossings(vC, times []float64, hyst float64) []float64 {
	var crossings []float64
	state := 0 // +1 = above +hyst, -1 = below -hyst, 0 = undefined
	pending := math.NaN()

	n := len(vC)
	for i := 1; i < n; i++ {
		// Detect raw mean-crossing via sign change.
		if vC[i-1]*vC[i] <= 0 && vC[i] != vC[i-1] {
			pending = times[i-1] + (times[i]-times[i-1])*(-vC[i-1])/(vC[i]-vC[i-1])
		}
		// Commit crossing when signal exits the hysteresis band.
		if vC[i] > hyst {
			if state == -1 && !math.IsNaN(pending) {
				crossings = append(crossings, pending)
				pending = math.NaN()
			}
			state = 1
		} else if vC[i] < -hyst {
			if state == 1 && !math.IsNaN(pending) {
				crossings = append(crossings, pending)
				pending = math.NaN()
			}
			state = -1
		}
	}
	return crossings
}

// spectralFrequency estimates the dominant frequency using a Hann-windowed DFT
// and parabolic peak interpolation. It is more robust than zero crossings when
// a low-frequency signal has high-frequency noise on top of it.
func spectralFrequency(centered []float64, sampleInterval float64) (float64, bool) {
	n := len(centered)
	if n < 16 || sampleInterval <= 0 {
		return 0, false
	}
	minBin := 2 // require at least two cycles in the capture
	maxBin := n / 4
	if maxBin <= minBin {
		return 0, false
	}
	powers := make([]float64, maxBin+1)
	bestBin := minBin
	for k := minBin; k <= maxBin; k++ {
		var re, im float64
		for i, value := range centered {
			window := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n-1))
			angle := 2 * math.Pi * float64(k*i) / float64(n)
			re += value * window * math.Cos(angle)
			im -= value * window * math.Sin(angle)
		}
		powers[k] = re*re + im*im
		if powers[k] > powers[bestBin] {
			bestBin = k
		}
	}
	if powers[bestBin] <= 0 {
		return 0, false
	}
	peakBin := float64(bestBin)
	if bestBin > minBin && bestBin < maxBin {
		left := math.Log(math.Max(powers[bestBin-1], math.SmallestNonzeroFloat64))
		mid := math.Log(powers[bestBin])
		right := math.Log(math.Max(powers[bestBin+1], math.SmallestNonzeroFloat64))
		denom := left - 2*mid + right
		if denom != 0 {
			delta := 0.5 * (left - right) / denom
			if math.Abs(delta) <= 1 {
				peakBin += delta
			}
		}
	}
	return peakBin / (float64(n) * sampleInterval), true
}

// maxFlatRun finds the longest run of consecutive samples near target that are also flat.
func maxFlatRun(voltages []float64, target, railBand, flatEps float64) int {
	best, run := 0, 0
	for i, v := range voltages {
		if math.Abs(v-target) < railBand {
			if run > 0 && math.Abs(v-voltages[i-1]) < flatEps {
				run++
			} else {
				run = 1
			}
			if run > best {
				best = run
			}
		} else {
			run = 0
		}
	}
	return best
}

func rmsSegment(seg []float64) float64 {
	if len(seg) == 0 {
		return 0
	}
	m := sum(seg) / float64(len(seg))
	var acc float64
	for _, v := range seg {
		d := v - m
		acc += d * d
	}
	return math.Sqrt(acc / float64(len(seg)))
}

func sum(s []float64) float64 {
	var acc float64
	for _, v := range s {
		acc += v
	}
	return acc
}

func stddev(s []float64, mean float64) float64 {
	var acc float64
	for _, v := range s {
		d := v - mean
		acc += d * d
	}
	return math.Sqrt(acc / float64(len(s)))
}
