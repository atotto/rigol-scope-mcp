package scope

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/atotto/rigol-scope-mcp/internal/analysis"
	"github.com/atotto/rigol-scope-mcp/internal/driver"
	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

// Idn queries *IDN? and also sets the cached driver from the result.
func (s *Scope) Idn() (string, error) {
	var idn string
	err := s.Call(func(c *scpi.Client, _ driver.ScopeDriver) error {
		resp, err := c.Query("*IDN?")
		if err != nil {
			return err
		}
		idn = resp
		// Populate driver cache so subsequent calls don't need another *IDN? round-trip.
		if d, dErr := driver.DriverFor(idn); dErr == nil {
			s.drv = d
		}
		return nil
	})
	return idn, err
}

// Run starts continuous acquisition. Returns trigger status.
func (s *Scope) Run() (string, error) {
	return s.writeAndStatus(":RUN")
}

// Stop freezes the display. Returns trigger status.
func (s *Scope) Stop() (string, error) {
	return s.writeAndStatus(":STOP")
}

// Single arms for a single acquisition. Returns trigger status.
func (s *Scope) Single() (string, error) {
	return s.writeAndStatus(":SINGle")
}

func (s *Scope) writeAndStatus(cmd string) (string, error) {
	var status string
	err := s.CallOnce(func(c *scpi.Client, _ driver.ScopeDriver) error {
		if err := c.Write(cmd); err != nil {
			return err
		}
		var err error
		status, err = waitForAcquisitionTransition(c, cmd)
		return err
	})
	return status, err
}

func waitForAcquisitionTransition(c *scpi.Client, cmd string) (string, error) {
	deadline := time.Now().Add(2 * time.Second)
	for {
		status, err := c.Query(":TRIGger:STATus?")
		if err != nil {
			return "", err
		}
		status = strings.TrimSpace(status)
		switch cmd {
		case ":STOP":
			if strings.EqualFold(status, "STOP") {
				return status, nil
			}
		case ":RUN":
			if !strings.EqualFold(status, "STOP") {
				return status, nil
			}
		case ":SINGle":
			if strings.EqualFold(status, "WAIT") || strings.EqualFold(status, "STOP") {
				return status, nil
			}
		default:
			return status, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("%s did not change acquisition state within 2s (last status: %s)", cmd, status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Autoscale runs the scope's auto-setup. Returns scope state afterwards.
func (s *Scope) Autoscale() (map[string]any, error) {
	err := s.CallOnce(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		if err := d.Autoscale(c); err != nil {
			return err
		}
		if msg, err := c.CheckError(); err != nil {
			return err
		} else if msg != "" {
			return fmt.Errorf("SCPI error after autoscale: %s", msg)
		}
		return nil
	}))
	if err != nil {
		return nil, err
	}
	return s.GetScopeState()
}

// GetScopeState returns a snapshot of the scope's configuration.
func (s *Scope) GetScopeState() (map[string]any, error) {
	var state map[string]any
	err := s.Call(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		tb := map[string]string{}
		for _, q := range []struct{ key, cmd string }{
			{"scale_s_div", ":TIM:SCAL?"},
			{"offset_s", ":TIM:OFFS?"},
			{"mode", ":TIM:MODE?"},
		} {
			v, err := c.Query(q.cmd)
			if err != nil {
				return err
			}
			tb[q.key] = v
		}

		channels := map[string]map[string]string{}
		for i := 1; i <= 4; i++ {
			ch := fmt.Sprintf("CHAN%d", i)
			m := map[string]string{}
			for _, q := range []struct{ key, cmd string }{
				{"display", fmt.Sprintf(":%s:DISP?", ch)},
				{"scale_v_div", fmt.Sprintf(":%s:SCAL?", ch)},
				{"offset_v", fmt.Sprintf(":%s:OFFS?", ch)},
				{"coupling", fmt.Sprintf(":%s:COUP?", ch)},
				{"probe", fmt.Sprintf(":%s:PROB?", ch)},
			} {
				v, err := c.Query(q.cmd)
				if err != nil {
					return err
				}
				m[q.key] = v
			}
			channels[ch] = m
		}

		trigMode, err := c.Query(":TRIGger:MODE?")
		if err != nil {
			return err
		}
		trigStatus, err := c.Query(":TRIGger:STATus?")
		if err != nil {
			return err
		}
		trig := map[string]string{"mode": trigMode, "status": trigStatus}
		if strings.ToUpper(trigMode) == "EDGE" || strings.ToUpper(trigMode) == "EDGMODE" {
			for _, q := range []struct{ key, cmd string }{
				{"source", ":TRIGger:EDGE:SOURce?"},
				{"slope", ":TRIGger:EDGE:SLOPe?"},
				{"level_v", ":TRIGger:EDGE:LEVel?"},
			} {
				v, err := c.Query(q.cmd)
				if err != nil {
					return err
				}
				trig[q.key] = v
			}
		}

		mp := d.MathPrefix()
		mathOp, err := c.Query(mp + ":OPER?")
		if err != nil {
			return err
		}
		mathDisp, err := c.Query(mp + ":DISP?")
		if err != nil {
			return err
		}
		math := map[string]string{"display": mathDisp, "operator": mathOp}
		if strings.HasPrefix(strings.ToUpper(mathOp), "FFT") {
			fftQ := []struct{ key, cmd string }{
				{"fft_source", mp + ":FFT:SOUR?"},
				{"fft_window", mp + ":FFT:WIND?"},
				{"fft_unit", mp + ":FFT:UNIT?"},
				{"fft_mode", mp + ":FFT:MODE?"},
				{"fft_hscale", mp + ":FFT:HSCale?"},
				{"fft_hcenter", mp + ":FFT:HCENter?"},
			}
			// :FFT:SPLit exists only on DS1000Z; DHO/MHO never answer the query.
			if d.HasFFTSplit() {
				fftQ = append(fftQ, struct{ key, cmd string }{"fft_split", mp + ":FFT:SPL?"})
			}
			for _, q := range fftQ {
				v, err := c.Query(q.cmd)
				if err != nil {
					return err
				}
				math[q.key] = v
			}
		}

		acquire := map[string]string{}
		for _, q := range []struct{ key, cmd string }{
			{"type", ":ACQ:TYPE?"},
			{"averages", ":ACQ:AVER?"},
			{"memory_depth", ":ACQ:MDEP?"},
			{"sample_rate", ":ACQ:SRAT?"},
		} {
			v, err := c.Query(q.cmd)
			if err != nil {
				return err
			}
			acquire[q.key] = v
		}

		state = map[string]any{
			"timebase": tb,
			"channels": channels,
			"trigger":  trig,
			"math":     math,
			"acquire":  acquire,
		}
		return nil
	}))
	return state, err
}

// SetChannel configures a channel. Only non-nil parameters are changed.
// Probe must be set before scale/offset.
//
// The effective probe/scale combination is validated before any setting is sent.
// A displayed FFT must be disabled before changing channel settings because even
// stopped DS1000Z firmware can wedge its single TCP session during reconfiguration.
func (s *Scope) SetChannel(channel string, display *bool, scale, offset, probe *float64, coupling *string) error {
	return s.CallOnce(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		ch := strings.ToUpper(channel)
		if scale != nil || offset != nil || probe != nil {
			oldProbe, err := queryFloat(c, fmt.Sprintf(":%s:PROB?", ch))
			if err != nil {
				return fmt.Errorf("query current probe for %s: %w", ch, err)
			}
			oldScale, err := queryFloat(c, fmt.Sprintf(":%s:SCAL?", ch))
			if err != nil {
				return fmt.Errorf("query current scale for %s: %w", ch, err)
			}
			effectiveProbe := oldProbe
			if probe != nil {
				effectiveProbe = *probe
			}
			effectiveScale := oldScale
			if scale != nil {
				effectiveScale = *scale
			} else if probe != nil && oldProbe > 0 {
				effectiveScale = oldScale * effectiveProbe / oldProbe
			}
			if err := d.ValidateChannelConfig(effectiveProbe, effectiveScale, offset); err != nil {
				return fmt.Errorf("invalid channel configuration for %s: %w", ch, err)
			}
		}
		if err := rejectConfigWhileFFTIsDisplayed(c, d.MathPrefix()); err != nil {
			return err
		}
		if display != nil {
			if err := c.Write(fmt.Sprintf(":%s:DISP %s", ch, onOff(*display))); err != nil {
				return err
			}
		}
		if probe != nil {
			// Format with %g so 10.0 → "10" (DHO rejects "10.0").
			if err := c.Write(fmt.Sprintf(":%s:PROB %s", ch, strconv.FormatFloat(*probe, 'g', -1, 64))); err != nil {
				return err
			}
		}
		if coupling != nil {
			if err := c.Write(fmt.Sprintf(":%s:COUP %s", ch, strings.ToUpper(*coupling))); err != nil {
				return err
			}
		}
		if scale != nil {
			if err := c.Write(fmt.Sprintf(":%s:SCAL %g", ch, *scale)); err != nil {
				return err
			}
		}
		if offset != nil {
			if err := c.Write(fmt.Sprintf(":%s:OFFS %g", ch, *offset)); err != nil {
				return err
			}
		}
		if msg, err := c.CheckError(); err != nil {
			return err
		} else if msg != "" {
			return fmt.Errorf("SCPI error in SetChannel(%s): %s", ch, msg)
		}
		return nil
	}))
}

// MathConfig holds the optional parameters for SetMath. Only non-nil fields are applied.
type MathConfig struct {
	Display   *bool   // :MATH:DISP
	Operator  *string // :MATH:OPER (e.g. FFT, ADD, SUBT, ...)
	Source1   *string // :MATH:SOUR1 (source A of algebraic/functional operations)
	Source2   *string // :MATH:SOUR2 (source B of algebraic operations)
	FFTSource *string // :MATH:FFT:SOUR
	FFTWindow *string // :MATH:FFT:WIND
	FFTUnit   *string // :MATH:FFT:UNIT
	FFTSplit  *bool   // :MATH:FFT:SPL (half-screen display)
	FFTMode   *string // :MATH:FFT:MODE (TRACe|MEMory)

	FFTHScale  *float64 // :FFT:HSCale frequency span / horizontal scale (Hz)
	FFTHCenter *float64 // :FFT:HCENter center frequency (Hz)
}

// MathApplyResult describes whether it is safe for a caller to query the scope
// immediately after SetMath returns.
type MathApplyResult struct {
	ReadbackSafe bool
}

// SetMath configures the math operation. Only non-nil fields in cfg are changed.
// The operator is applied first so that subsequent source/FFT settings are valid
// in the new operator context.
//
// DS1000Z math display changes are write-only: querying the error queue or any
// state immediately after :MATH:DISPlay ON/OFF can wedge the port 5555 session.
// Other requested math settings are applied and error-checked before the display
// command, which is always sent last.
func (s *Scope) SetMath(cfg MathConfig) (MathApplyResult, error) {
	result := MathApplyResult{ReadbackSafe: true}
	err := s.CallOnce(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		mp := d.MathPrefix()
		wroteNonDisplay := false
		if cfg.Operator != nil {
			if err := c.Write(fmt.Sprintf("%s:OPER %s", mp, strings.ToUpper(*cfg.Operator))); err != nil {
				return err
			}
			wroteNonDisplay = true
		}
		if cfg.Source1 != nil {
			if err := c.Write(fmt.Sprintf("%s:SOUR1 %s", mp, strings.ToUpper(*cfg.Source1))); err != nil {
				return err
			}
			wroteNonDisplay = true
		}
		if cfg.Source2 != nil {
			if err := c.Write(fmt.Sprintf("%s:SOUR2 %s", mp, strings.ToUpper(*cfg.Source2))); err != nil {
				return err
			}
			wroteNonDisplay = true
		}
		if cfg.FFTSource != nil {
			if err := c.Write(fmt.Sprintf("%s:FFT:SOUR %s", mp, strings.ToUpper(*cfg.FFTSource))); err != nil {
				return err
			}
			wroteNonDisplay = true
		}
		if cfg.FFTWindow != nil {
			if err := c.Write(fmt.Sprintf("%s:FFT:WIND %s", mp, strings.ToUpper(*cfg.FFTWindow))); err != nil {
				return err
			}
			wroteNonDisplay = true
		}
		if cfg.FFTUnit != nil {
			if err := c.Write(fmt.Sprintf("%s:FFT:UNIT %s", mp, strings.ToUpper(*cfg.FFTUnit))); err != nil {
				return err
			}
			wroteNonDisplay = true
		}
		if cfg.FFTSplit != nil {
			// :FFT:SPLit is DS1000Z-only; silently skip on families without it.
			if d.HasFFTSplit() {
				if err := c.Write(fmt.Sprintf("%s:FFT:SPL %s", mp, onOff(*cfg.FFTSplit))); err != nil {
					return err
				}
				wroteNonDisplay = true
			}
		}
		if cfg.FFTMode != nil {
			if err := c.Write(fmt.Sprintf("%s:FFT:MODE %s", mp, strings.ToUpper(*cfg.FFTMode))); err != nil {
				return err
			}
			wroteNonDisplay = true
		}
		// HSCale before HCENter: on DHO/MHO the two are interdependent, so apply
		// the span first and let the requested center be the final value.
		if cfg.FFTHScale != nil {
			if err := c.Write(fmt.Sprintf("%s:FFT:HSCale %g", mp, *cfg.FFTHScale)); err != nil {
				return err
			}
			wroteNonDisplay = true
		}
		if cfg.FFTHCenter != nil {
			if err := c.Write(fmt.Sprintf("%s:FFT:HCENter %g", mp, *cfg.FFTHCenter)); err != nil {
				return err
			}
			wroteNonDisplay = true
		}

		writeOnlyDisplay := cfg.Display != nil && d.MathDisplayWriteOnly()
		if writeOnlyDisplay && wroteNonDisplay {
			if msg, err := c.CheckError(); err != nil {
				return err
			} else if msg != "" {
				return fmt.Errorf("SCPI error in SetMath: %s", msg)
			}
		}
		if cfg.Display != nil {
			if err := c.Write(fmt.Sprintf("%s:DISP %s", mp, onOff(*cfg.Display))); err != nil {
				return err
			}
		}
		if writeOnlyDisplay {
			result.ReadbackSafe = false
			return nil
		}
		if msg, err := c.CheckError(); err != nil {
			return err
		} else if msg != "" {
			return fmt.Errorf("SCPI error in SetMath: %s", msg)
		}
		return nil
	}))
	return result, err
}

// onOff converts a bool to the SCPI "ON"/"OFF" literal.
func onOff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

// SetTimebase sets scale (s/div) and/or offset (s).
//
// A displayed FFT must be disabled before changing the timebase because even
// stopped DS1000Z firmware can wedge its single TCP session during recomputation.
func (s *Scope) SetTimebase(scale, offset *float64) error {
	if scale != nil && (math.IsNaN(*scale) || math.IsInf(*scale, 0) || *scale <= 0) {
		return fmt.Errorf("scale_s_div must be a finite positive value, got %g", *scale)
	}
	if offset != nil && (math.IsNaN(*offset) || math.IsInf(*offset, 0)) {
		return fmt.Errorf("offset_s must be finite, got %g", *offset)
	}
	return s.CallOnce(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		if err := rejectConfigWhileFFTIsDisplayed(c, d.MathPrefix()); err != nil {
			return err
		}
		if scale != nil {
			if err := c.Write(fmt.Sprintf(":TIM:SCAL %g", *scale)); err != nil {
				return err
			}
		}
		if offset != nil {
			if err := c.Write(fmt.Sprintf(":TIM:OFFS %g", *offset)); err != nil {
				return err
			}
		}
		if msg, err := c.CheckError(); err != nil {
			return err
		} else if msg != "" {
			return fmt.Errorf("SCPI error in SetTimebase: %s", msg)
		}
		return nil
	}))
}

// SetTrigger configures the edge trigger. Only non-empty/non-nil parameters are changed.
func (s *Scope) SetTrigger(source, slope *string, level *float64) error {
	return s.CallOnce(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		if err := rejectConfigWhileFFTIsDisplayed(c, d.MathPrefix()); err != nil {
			return err
		}
		if level != nil {
			effectiveSource := ""
			if source != nil {
				effectiveSource = strings.ToUpper(*source)
			} else {
				resp, err := c.Query(":TRIGger:EDGE:SOURce?")
				if err != nil {
					return err
				}
				effectiveSource = strings.ToUpper(strings.TrimSpace(resp))
			}
			if strings.HasPrefix(effectiveSource, "CHAN") {
				scale, err := queryFloat(c, fmt.Sprintf(":%s:SCAL?", effectiveSource))
				if err != nil {
					return err
				}
				offset, err := queryFloat(c, fmt.Sprintf(":%s:OFFS?", effectiveSource))
				if err != nil {
					return err
				}
				if err := d.ValidateTriggerLevel(*level, scale, offset); err != nil {
					return fmt.Errorf("invalid edge trigger configuration: %w", err)
				}
			}
		}
		if err := c.Write(":TRIGger:MODE EDGE"); err != nil {
			return err
		}
		if source != nil {
			if err := c.Write(fmt.Sprintf(":TRIGger:EDGE:SOURce %s", strings.ToUpper(*source))); err != nil {
				return err
			}
		}
		if slope != nil {
			if err := c.Write(fmt.Sprintf(":TRIGger:EDGE:SLOPe %s", strings.ToUpper(*slope))); err != nil {
				return err
			}
		}
		if level != nil {
			if err := c.Write(fmt.Sprintf(":TRIGger:EDGE:LEVel %g", *level)); err != nil {
				return err
			}
		}
		if msg, err := c.CheckError(); err != nil {
			return err
		} else if msg != "" {
			return fmt.Errorf("SCPI error in SetTrigger: %s", msg)
		}
		return nil
	}))
}

// Measure queries a single-source built-in measurement.
func (s *Scope) Measure(channel, item string) (string, error) {
	ch := strings.ToUpper(channel)
	it := strings.ToUpper(item)
	if _, isTwoSource := driver.AllTwoSourceItems[it]; isTwoSource {
		return "", fmt.Errorf("'%s' requires two sources — use MeasureBetween()", item)
	}
	if _, ok := measureItems[it]; !ok {
		return "", fmt.Errorf("unknown measurement item '%s'", item)
	}
	var value string
	err := s.Call(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		if err := d.RegisterMeasureItem(c, it, ch); err != nil {
			return err
		}
		resp, err := c.Query(fmt.Sprintf(":MEASure:ITEM? %s,%s", it, ch))
		if err != nil {
			return err
		}
		value = normalizeMeasurementValue(resp)
		return nil
	}))
	return value, err
}

// MeasureBetween queries a two-source delay or phase measurement.
func (s *Scope) MeasureBetween(source1, source2, item string) (string, error) {
	s1 := strings.ToUpper(source1)
	s2 := strings.ToUpper(source2)
	var value string
	err := s.Call(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		it, err := d.ResolveTwoSourceItem(item)
		if err != nil {
			return err
		}
		if err := d.RegisterMeasureItem(c, it, s1, s2); err != nil {
			return err
		}
		resp, err := c.Query(fmt.Sprintf(":MEASure:ITEM? %s,%s,%s", it, s1, s2))
		if err != nil {
			return err
		}
		value = normalizeMeasurementValue(resp)
		return nil
	}))
	return value, err
}

// GetWaveform downloads the waveform for channel and returns analysis data.
//
// Acquisition is frozen for the read: DS1000Z wedges its single TCP session if
// :WAV:DATA? is issued while the scope is running, even though the data still
// comes back. The scope is stopped before the read and, if it had been running,
// resumed afterwards so a coherent snapshot is captured without altering the
// caller's run state.
func (s *Scope) GetWaveform(channel string) (analysis.WaveformData, error) {
	ch := strings.ToUpper(channel)
	var data analysis.WaveformData
	err := s.Call(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		wasRunning, err := freezeForWaveform(c)
		if err != nil {
			return err
		}
		if err := c.Write(fmt.Sprintf(":WAV:SOUR %s", ch)); err != nil {
			return err
		}
		if err := c.Write(":WAV:MODE NORM"); err != nil {
			return err
		}
		if err := c.Write(":WAV:FORM ASC"); err != nil {
			return err
		}
		if err := d.PrepareWaveform(c); err != nil {
			return err
		}

		preStr, err := c.Query(":WAV:PRE?")
		if err != nil {
			return err
		}
		pre := strings.Split(preStr, ",")
		if len(pre) < 7 {
			return fmt.Errorf("unexpected preamble: %q", preStr)
		}
		xInc, err := strconv.ParseFloat(strings.TrimSpace(pre[4]), 64)
		if err != nil {
			return err
		}
		xOrigin, err := strconv.ParseFloat(strings.TrimSpace(pre[5]), 64)
		if err != nil {
			return err
		}
		xRef, err := strconv.ParseFloat(strings.TrimSpace(pre[6]), 64)
		if err != nil {
			return err
		}

		csvStr, err := d.ReadWaveformData(c)
		if err != nil {
			return err
		}
		parts := strings.Split(strings.TrimSpace(csvStr), ",")
		voltages := make([]float64, 0, len(parts))
		for _, p := range parts {
			v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil {
				continue
			}
			voltages = append(voltages, v)
		}
		n := len(voltages)
		if n == 0 {
			return fmt.Errorf("no waveform data received")
		}
		times := make([]float64, n)
		for i := range times {
			times[i] = xOrigin + (float64(i)-xRef)*xInc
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

		// Best-effort: read vertical scale/offset for noise floor detection.
		var yScale, yOffset *float64
		if resp, err := c.Query(fmt.Sprintf(":%s:SCAL?", ch)); err == nil {
			if v, err := strconv.ParseFloat(strings.TrimSpace(resp), 64); err == nil {
				yScale = &v
			}
		}
		if resp, err := c.Query(fmt.Sprintf(":%s:OFFS?", ch)); err == nil {
			if v, err := strconv.ParseFloat(strings.TrimSpace(resp), 64); err == nil {
				yOffset = &v
			}
		}

		data = analysis.WaveformData{
			Channel:        ch,
			Points:         n,
			TimeIncrementS: xInc,
			TimeStartS:     times[0],
			TimeEndS:       times[n-1],
			VminV:          vmin,
			VmaxV:          vmax,
			VmeanV:         vsum / float64(n),
			YScaleVPerDiv:  yScale,
			YOffsetV:       yOffset,
			TimesS:         times,
			VoltagesV:      voltages,
		}
		if wasRunning {
			// Resume acquisition; the read happened while stopped, so this :RUN
			// does not race the waveform transfer that wedges DS1000Z.
			if err := c.Write(":RUN"); err != nil {
				return err
			}
		}
		return nil
	}))
	return data, err
}

// freezeForWaveform stops acquisition if the scope is running so that a
// subsequent :WAV:DATA? reads a coherent, frozen buffer. It returns whether the
// scope had been running so the caller can restore that state afterwards.
func freezeForWaveform(c *scpi.Client) (bool, error) {
	status, err := c.Query(":TRIGger:STATus?")
	if err != nil {
		return false, err
	}
	if strings.EqualFold(strings.TrimSpace(status), "STOP") {
		return false, nil
	}
	if err := c.Write(":STOP"); err != nil {
		return false, err
	}
	if _, err := waitForAcquisitionTransition(c, ":STOP"); err != nil {
		return false, err
	}
	return true, nil
}

// SendRaw sends an arbitrary SCPI command.
// Queries (ending with '?') return the response; writes return "" and check the error queue.
func (s *Scope) SendRaw(command string) (string, error) {
	var resp string
	// A query contains '?' (often followed by arguments, e.g. ":SYST:OPT:STAT? AFG100"),
	// so detect it anywhere — not just as a trailing character.
	query := strings.Contains(command, "?")
	call := s.CallOnce
	if query {
		call = s.Call
	}
	err := call(func(c *scpi.Client, _ driver.ScopeDriver) error {
		if query {
			r, err := c.Query(command)
			if err != nil {
				return err
			}
			resp = r
			return nil
		}
		if err := c.Write(command); err != nil {
			return err
		}
		if msg, err := c.CheckError(); err != nil {
			return err
		} else if msg != "" {
			return fmt.Errorf("SCPI error after '%s': %s", command, msg)
		}
		return nil
	})
	return resp, err
}

func queryFloat(c *scpi.Client, command string) (float64, error) {
	resp, err := c.Query(command)
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(resp), 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s response %q: %w", command, resp, err)
	}
	return v, nil
}

func rejectConfigWhileFFTIsDisplayed(c *scpi.Client, mathPrefix string) error {
	display, err := c.Query(mathPrefix + ":DISPlay?")
	if err != nil {
		return err
	}
	if display != "1" && !strings.EqualFold(display, "ON") {
		return nil
	}
	operator, err := c.Query(mathPrefix + ":OPERator?")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(operator)), "FFT") {
		return nil
	}
	return fmt.Errorf("configuration rejected: FFT is displayed; call stop, disable the math display, apply the setting, then restore the math display and call run")
}

// CheckError queries the SCPI error queue.
func (s *Scope) CheckError() (string, error) {
	var msg string
	err := s.Call(func(c *scpi.Client, _ driver.ScopeDriver) error {
		m, err := c.CheckError()
		if err != nil {
			return err
		}
		msg = m
		return nil
	})
	return msg, err
}

// ScreenshotPNG returns raw PNG bytes from the scope display.
func (s *Scope) ScreenshotPNG() ([]byte, error) {
	var png []byte
	err := s.CallScreenshot(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		if err := c.Write(d.ScreenshotQuery()); err != nil {
			return err
		}
		data, err := c.ReadBlock()
		if err != nil {
			return err
		}
		png = data
		return nil
	}))
	return png, err
}

// measureItems is the set of valid single-source measurement item names.
var measureItems = func() map[string]struct{} {
	items := []string{
		"VMAX", "VMIN", "VPP", "VTOP", "VBASE", "VAMP", "VAVG", "VRMS",
		"OVERSHOOT", "PRESHOOT", "MAREA", "MPAREA",
		"VUPPER", "VMID", "VLOWER", "VARIANCE", "PVRMS",
		"PERIOD", "FREQUENCY", "RTIME", "FTIME",
		"PWIDTH", "NWIDTH", "PDUTY", "NDUTY",
		"TVMAX", "TVMIN", "PSLEWRATE", "NSLEWRATE",
		"PPULSES", "NPULSES", "PEDGES", "NEDGES",
	}
	m := make(map[string]struct{}, len(items))
	for _, it := range items {
		m[it] = struct{}{}
	}
	return m
}()
