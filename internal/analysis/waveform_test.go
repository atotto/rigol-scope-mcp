package analysis

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"strings"
	"testing"
)

// makeCapture constructs a WaveformData from a voltage slice and timing params.
func makeCapture(voltages []float64, xInc, xOrigin float64, channel string) WaveformData {
	n := len(voltages)
	times := make([]float64, n)
	for i := range times {
		times[i] = xOrigin + float64(i)*xInc
	}
	vmin, vmax := voltages[0], voltages[0]
	var vsum float64
	for _, v := range voltages {
		if v < vmin {
			vmin = v
		}
		if v > vmax {
			vmax = v
		}
		vsum += v
	}
	return WaveformData{
		Channel:        channel,
		Points:         n,
		TimeIncrementS: xInc,
		TimeStartS:     times[0],
		TimeEndS:       times[n-1],
		VminV:          vmin,
		VmaxV:          vmax,
		VmeanV:         vsum / float64(n),
		TimesS:         times,
		VoltagesV:      voltages,
	}
}

func makeSine(n, cycles int, amp, offset float64) []float64 {
	v := make([]float64, n)
	for i := range v {
		v[i] = offset + amp*math.Sin(2*math.Pi*float64(cycles)*float64(i)/float64(n))
	}
	return v
}

// --------------------------------------------------------------------------- SI formatting

func TestFmtSI(t *testing.T) {
	cases := []struct {
		value float64
		unit  string
		want  string
	}{
		{0, "Hz", "0 Hz"},
		{1_350_000, "Hz", "1.35 MHz"},
		{1_000, "Hz", "1 kHz"},
		{2.5, "V", "2.5 V"},
		{0.001, "s", "1 ms"},
		{1e-6, "s", "1 µs"},
		{1e-9, "s", "1 ns"},
		{-0.005, "V", "-5 mV"},
	}
	for _, tc := range cases {
		got := fmtSI(tc.value, tc.unit)
		if got != tc.want {
			t.Errorf("fmtSI(%g, %q) = %q, want %q", tc.value, tc.unit, got, tc.want)
		}
	}
}

// --------------------------------------------------------------------------- shape classification

func TestDescribeSineReportsFrequency(t *testing.T) {
	data := makeCapture(makeSine(1000, 5, 1.0, 0), 1e-6, 0, "CHAN1")
	text := DescribeWaveform(data)
	if !strings.Contains(text, "=== Waveform: CHAN1 ===") {
		t.Error("missing header")
	}
	if !strings.Contains(text, "oscillation") {
		t.Error("expected 'oscillation' in output")
	}
	if !strings.Contains(text, "kHz") {
		t.Error("expected frequency in kHz")
	}
}

func TestDescribeDCFlat(t *testing.T) {
	volts := make([]float64, 500)
	for i := range volts {
		volts[i] = 0.5
	}
	text := DescribeWaveform(makeCapture(volts, 1e-6, 0, "CHAN1"))
	if !strings.Contains(text, "DC / flat") {
		t.Errorf("expected 'DC / flat', got: %s", text)
	}
}

func TestDescribeSquareWave(t *testing.T) {
	n := 1000
	volts := make([]float64, n)
	for i := range volts {
		if (i/100)%2 == 0 {
			volts[i] = 1.0
		} else {
			volts[i] = -1.0
		}
	}
	text := DescribeWaveform(makeCapture(volts, 1e-6, 0, "CHAN1"))
	if !strings.Contains(text, "pulse / square wave") {
		t.Error("expected 'pulse / square wave'")
	}
	if !strings.Contains(text, "duty cycle") {
		t.Error("expected 'duty cycle'")
	}
}

func TestDescribeRisingRamp(t *testing.T) {
	volts := make([]float64, 100)
	for i := range volts {
		volts[i] = float64(i) / 100.0
	}
	text := DescribeWaveform(makeCapture(volts, 1e-6, 0, "CHAN1"))
	if !strings.Contains(text, "rising ramp") {
		t.Errorf("expected 'rising ramp', got: %s", text)
	}
}

func TestDescribeDampedOscillation(t *testing.T) {
	n := 1000
	volts := make([]float64, n)
	for i := range volts {
		volts[i] = math.Exp(-3*float64(i)/float64(n)) * math.Sin(2*math.Pi*6*float64(i)/float64(n))
	}
	text := DescribeWaveform(makeCapture(volts, 1e-6, 0, "CHAN1"))
	if !strings.Contains(text, "damped oscillation") {
		t.Errorf("expected 'damped oscillation', got: %s", text)
	}
}

// --------------------------------------------------------------------------- warnings

func TestWarnsTooFewCycles(t *testing.T) {
	data := makeCapture(makeSine(200, 1, 1.0, 0), 1e-6, 0, "CHAN1")
	text := DescribeWaveform(data)
	if !strings.Contains(text, "Fewer than 2 complete cycles") {
		t.Error("expected 'Fewer than 2 complete cycles' warning")
	}
}

func TestWarnsMidCycleEdges(t *testing.T) {
	n := 600
	volts := make([]float64, n)
	for i := range volts {
		volts[i] = math.Sin(2*math.Pi*5*float64(i)/float64(n) + 1.0)
	}
	text := DescribeWaveform(makeCapture(volts, 1e-6, 0, "CHAN1"))
	if !strings.Contains(text, "mid-cycle") {
		t.Error("expected 'mid-cycle' warning")
	}
}

func TestOutputIsMultiline(t *testing.T) {
	text := DescribeWaveform(makeCapture(makeSine(1000, 5, 1.0, 0), 1e-6, 0, "CHAN1"))
	if strings.Count(text, "\n") < 2 {
		t.Error("expected multiline output")
	}
}

// --------------------------------------------------------------------------- vertical scale / noise floor

func TestLowAmplitudeFlaggedAsNoise(t *testing.T) {
	data := makeCapture(makeSine(1000, 50, 0.16, 0), 2e-6, 0, "CHAN1")
	scale := 1.25
	data.YScaleVPerDiv = &scale
	text := DescribeWaveform(data)
	if !strings.Contains(text, "likely noise") {
		t.Error("expected 'likely noise'")
	}
	if !strings.Contains(text, "%") {
		t.Error("expected fill fraction percentage")
	}
	if strings.Contains(text, "kHz") {
		t.Error("spurious kHz frequency should not be reported for noise")
	}
	if strings.Contains(text, "oscillation") {
		t.Error("spurious oscillation should not be reported for noise")
	}
}

func TestRealSignalWithScaleAnalysed(t *testing.T) {
	data := makeCapture(makeSine(1000, 5, 1.0, 0), 1e-6, 0, "CHAN1")
	scale := 0.5
	data.YScaleVPerDiv = &scale
	text := DescribeWaveform(data)
	if !strings.Contains(text, "oscillation") {
		t.Error("expected 'oscillation'")
	}
	if !strings.Contains(text, "kHz") {
		t.Error("expected kHz frequency")
	}
	if !strings.Contains(text, "full screen") {
		t.Error("expected vertical context line")
	}
	if strings.Contains(text, "Low amplitude") {
		t.Error("50% fill should not trigger low amplitude warning")
	}
}

func TestSmallSignalWarnsLowAmplitude(t *testing.T) {
	data := makeCapture(makeSine(1000, 5, 0.75, 0), 1e-6, 0, "CHAN1")
	scale := 1.25
	data.YScaleVPerDiv = &scale
	text := DescribeWaveform(data)
	if !strings.Contains(text, "oscillation") {
		t.Error("signal should still be analysed")
	}
	if !strings.Contains(text, "kHz") {
		t.Error("frequency should be reported")
	}
	if !strings.Contains(text, "Low amplitude") {
		t.Error("expected 'Low amplitude' warning")
	}
}

func TestNoiseFloorSkippedWithoutScale(t *testing.T) {
	data := makeCapture(makeSine(1000, 50, 0.16, 0), 2e-6, 0, "CHAN1")
	// YScaleVPerDiv is nil
	text := DescribeWaveform(data)
	if strings.Contains(text, "likely noise") {
		t.Error("no noise check without scale")
	}
	if !strings.Contains(text, "oscillation") {
		t.Error("should still report oscillation without scale")
	}
}

// --------------------------------------------------------------------------- regression: issue #2

func freqHz(text string) float64 {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Freq") {
			// "Freq   : ~5 kHz  (period ...)" -> "5 kHz"
			after := strings.SplitN(line, "~", 2)
			if len(after) < 2 {
				return 0
			}
			tok := strings.SplitN(after[1], "(", 2)[0]
			tok = strings.TrimSpace(tok)
			parts := strings.Fields(tok)
			if len(parts) < 2 {
				return 0
			}
			valStr, unitStr := parts[0], parts[1]
			var val float64
			if _, err := parseFloat(valStr, &val); err != nil {
				return 0
			}
			scale := map[string]float64{"Hz": 1, "kHz": 1e3, "MHz": 1e6}[unitStr]
			return val * scale
		}
	}
	return 0
}

func parseFloat(s string, v *float64) (int, error) {
	n, err := fmt.Sscanf(s, "%f", v)
	return n, err
}

func TestNoisySineReportsTrueFrequency(t *testing.T) {
	n, xInc, f0, amp := 1200, 5e-6, 971.0, 2.0
	rng := rand.New(rand.NewSource(1))
	volts := make([]float64, n)
	for i := range volts {
		volts[i] = amp*math.Sin(2*math.Pi*f0*float64(i)*xInc) + rng.NormFloat64()*0.16
	}
	data := makeCapture(volts, xInc, 0, "CHAN1")
	scale := 1.0
	data.YScaleVPerDiv = &scale
	text := DescribeWaveform(data)

	freq := freqHz(text)
	if freq == 0 {
		t.Fatalf("no frequency found in output:\n%s", text)
	}
	if math.Abs(freq-f0)/f0 >= 0.10 {
		t.Errorf("reported %.1f Hz, expected ~%.1f Hz (±10%%)\n%s", freq, f0, text)
	}
	if strings.Contains(text, "clipping") {
		t.Error("noisy sine should not trigger clipping")
	}
	if strings.Contains(text, "DC baseline shifts") {
		t.Error("noisy sine should not trigger baseline shift")
	}
}

func TestLowFrequencySineWithHighFrequencyNoise(t *testing.T) {
	n, xInc, f0 := 1200, 20e-6, 440.0
	rng := rand.New(rand.NewSource(2))
	volts := make([]float64, n)
	for i := range volts {
		timeS := float64(i) * xInc
		volts[i] = 0.063 + 0.010*math.Sin(2*math.Pi*f0*timeS) +
			0.006*math.Sin(2*math.Pi*8_000*timeS) + rng.NormFloat64()*0.002
	}
	data := makeCapture(volts, xInc, -0.0132, "CHAN1")
	scale := 0.01
	data.YScaleVPerDiv = &scale
	text := DescribeWaveform(data)

	freq := freqHz(text)
	if math.Abs(freq-f0)/f0 >= 0.05 {
		t.Errorf("reported %.1f Hz, expected ~%.1f Hz (±5%%)\n%s", freq, f0, text)
	}
}

func TestCleanSineNoClipping(t *testing.T) {
	data := makeCapture(makeSine(1000, 5, 1.0, 0), 1e-6, 0, "CHAN1")
	text := DescribeWaveform(data)
	if strings.Contains(text, "clipping") {
		t.Error("clean sine should not report clipping")
	}
}

func TestGenuinelyClippedSineFlagged(t *testing.T) {
	n := 1000
	volts := make([]float64, n)
	for i := range volts {
		v := 3.0 * math.Sin(2*math.Pi*5*float64(i)/float64(n))
		if v > 2.0 {
			v = 2.0
		}
		if v < -2.0 {
			v = -2.0
		}
		volts[i] = v
	}
	text := DescribeWaveform(makeCapture(volts, 1e-6, 0, "CHAN1"))
	if !strings.Contains(text, "clipping") {
		t.Error("clipped sine should report clipping")
	}
}

func TestNonIntegerCycleNoBaselineWarning(t *testing.T) {
	n := 1000
	volts := make([]float64, n)
	for i := range volts {
		volts[i] = 2.0 * math.Sin(2*math.Pi*5.7*float64(i)/float64(n)+1.4)
	}
	text := DescribeWaveform(makeCapture(volts, 1e-6, 0, "CHAN1"))
	if strings.Contains(text, "DC baseline shifts") {
		t.Error("non-integer cycle sine should not trigger baseline warning")
	}
}

func TestTrueBaselineDriftFlagged(t *testing.T) {
	n := 1000
	volts := make([]float64, n)
	for i := range volts {
		volts[i] = math.Sin(2*math.Pi*5*float64(i)/float64(n)) + (-0.6 + 1.2*float64(i)/float64(n))
	}
	text := DescribeWaveform(makeCapture(volts, 1e-6, 0, "CHAN1"))
	if !strings.Contains(text, "DC baseline shifts") {
		t.Error("true baseline drift should be flagged")
	}
}

// --------------------------------------------------------------------------- hardware fixture

type fixtureData struct {
	Channel        string    `json:"channel"`
	Points         int       `json:"points"`
	TimeIncrementS float64   `json:"time_increment_s"`
	TimeStartS     float64   `json:"time_start_s"`
	TimeEndS       float64   `json:"time_end_s"`
	VminV          float64   `json:"vmin_v"`
	VmaxV          float64   `json:"vmax_v"`
	VmeanV         float64   `json:"vmean_v"`
	YScaleVPerDiv  *float64  `json:"y_scale_v_per_div"`
	YOffsetV       *float64  `json:"y_offset_v"`
	HWFrequencyHz  float64   `json:"hw_frequency_hz"`
	HWVppV         float64   `json:"hw_vpp_v"`
	VoltagesV      []float64 `json:"voltages_v"`
}

func loadFixture(t *testing.T, path string) (fixtureData, WaveformData) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture not found: %v", err)
	}
	var fix fixtureData
	if err := json.Unmarshal(raw, &fix); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	// Reconstruct times_s (not stored in fixture, deterministic).
	n := len(fix.VoltagesV)
	times := make([]float64, n)
	for i := range times {
		times[i] = fix.TimeStartS + float64(i)*fix.TimeIncrementS
	}

	return fix, WaveformData{
		Channel:        fix.Channel,
		Points:         fix.Points,
		TimeIncrementS: fix.TimeIncrementS,
		TimeStartS:     fix.TimeStartS,
		TimeEndS:       fix.TimeEndS,
		VminV:          fix.VminV,
		VmaxV:          fix.VmaxV,
		VmeanV:         fix.VmeanV,
		YScaleVPerDiv:  fix.YScaleVPerDiv,
		YOffsetV:       fix.YOffsetV,
		TimesS:         times,
		VoltagesV:      fix.VoltagesV,
	}
}

func TestHardware100kHzTinySASineFrequencyMatchesScope(t *testing.T) {
	fix, data := loadFixture(t, "../../testdata/ds1104z_100khz_tinysa_minus19dbm.json")

	text := DescribeWaveform(data)
	fTrue := fix.HWFrequencyHz // scope hardware measurement: 100 kHz
	freq := freqHz(text)

	if freq == 0 {
		t.Fatalf("no frequency found in output:\n%s", text)
	}
	if math.Abs(freq-fTrue)/fTrue >= 0.10 {
		t.Errorf("reported %.1f Hz vs scope %.1f Hz (±10%%)\n%s", freq, fTrue, text)
	}
	if strings.Contains(text, "clipping") {
		t.Error("tinySA sine should not trigger clipping")
	}
	if strings.Contains(text, "DC baseline shifts") {
		t.Error("should not trigger baseline shift on hardware fixture")
	}
}

func TestHardwareMHO98100kHzTinySASineFrequencyMatchesScope(t *testing.T) {
	fix, data := loadFixture(t, "../../testdata/mho98_100khz_tinysa_minus20dbm.json")
	text := DescribeWaveform(data)
	freq := freqHz(text)

	if freq == 0 {
		t.Fatalf("no frequency found in output:\n%s", text)
	}
	if math.Abs(freq-fix.HWFrequencyHz)/fix.HWFrequencyHz >= 0.05 {
		t.Errorf("reported %.1f Hz vs MHO98 %.1f Hz (±5%%)\n%s", freq, fix.HWFrequencyHz, text)
	}
	if strings.Contains(text, "Warnings:") {
		t.Errorf("clean MHO98 sine should not produce warnings:\n%s", text)
	}
}

func TestHardware440HzNoisySineFrequency(t *testing.T) {
	fix, data := loadFixture(t, "../../testdata/ds1104z_440hz_noisy.json")
	text := DescribeWaveform(data)
	freq := freqHz(text)

	if freq == 0 {
		t.Fatalf("no frequency found in output:\n%s", text)
	}
	if math.Abs(freq-fix.HWFrequencyHz)/fix.HWFrequencyHz >= 0.05 {
		t.Errorf("reported %.1f Hz vs known %.1f Hz (±5%%)\n%s", freq, fix.HWFrequencyHz, text)
	}
}
