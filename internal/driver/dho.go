package driver

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

var dhoTwoSourceItems = map[string]struct{}{
	"RRDELAY": {}, "RFDELAY": {}, "FRDELAY": {}, "FFDELAY": {},
	"RRPHASE": {}, "RFPHASE": {}, "FRPHASE": {}, "FFPHASE": {},
}

// dhoAliases maps DS1000Z two-source names to DHO's homogeneous-edge equivalents.
var dhoAliases = map[string]string{
	"RDELAY": "RRDELAY",
	"FDELAY": "FFDELAY",
	"RPHASE": "RRPHASE",
	"FPHASE": "FFPHASE",
}

// DHODriver handles the Rigol DHO series (12-bit).
type DHODriver struct{}

func (d *DHODriver) Name() string { return "DHO" }

func (d *DHODriver) Matches(idn string) bool {
	up := strings.ToUpper(idn)
	// The DHO driver also covers the MHO series (MHO900/MHO98); they share the
	// same SCPI dialect and differ only in hardware specs and installed options.
	return strings.Contains(up, "DHO") || strings.Contains(up, "MHO")
}

func (d *DHODriver) MathPrefix() string { return ":MATH1" }

func (d *DHODriver) HasFFTSplit() bool { return false }

func (d *DHODriver) MathDisplayWriteOnly() bool { return false }

func (d *DHODriver) ScreenshotQuery() string {
	// DHO rejects the 3-parameter DS1000Z form.
	return ":DISPlay:DATA? PNG"
}

// HasCapability reports DHO/MHO feature support. Selectable ADC resolution, 50 Ω
// input, DVM, histogram and FFT peak search are standard on the family; Bode plot
// and the AFG require the AFG100 or AFG50 licence option, detected at runtime via
// :SYSTem:OPTion:STATus?.
func (d *DHODriver) HasCapability(c *scpi.Client, cap Capability) (bool, error) {
	switch cap {
	case CapAcquireBits, CapImpedance50, CapDVM, CapHistogram, CapFFTSearch:
		return true, nil
	case CapBode, CapAFG:
		return dhoOptionInstalled(c, "AFG100", "AFG50")
	default:
		return false, nil
	}
}

// dhoOptionInstalled returns true if any of the named licence options reports
// installed (1) via :SYSTem:OPTion:STATus?.
func dhoOptionInstalled(c *scpi.Client, types ...string) (bool, error) {
	for _, t := range types {
		resp, err := c.Query(fmt.Sprintf(":SYSTem:OPTion:STATus? %s", t))
		if err != nil {
			return false, err
		}
		if strings.TrimSpace(resp) == "1" {
			return true, nil
		}
	}
	return false, nil
}

func (d *DHODriver) Autoscale(c *scpi.Client) error {
	// DHO rejects bare :AUToscale; its action is :AUToset.
	if err := c.WriteSlow(":AUToset"); err != nil {
		return err
	}
	return c.Sync()
}

func (d *DHODriver) ValidateChannelConfig(probe, scale float64, offset *float64) error {
	// DHO limits differ by model. Enforce only constraints common to the family
	// until an authoritative per-model table is available.
	return ValidateBasicChannelConfig(probe, scale, offset)
}

func (d *DHODriver) ValidateTriggerLevel(level, scale, offset float64) error {
	if math.IsNaN(level) || math.IsInf(level, 0) {
		return fmt.Errorf("trigger level must be finite, got %g", level)
	}
	return nil
}

func (d *DHODriver) PrepareWaveform(c *scpi.Client) error {
	// DHO :WAV:STOP defaults to 2, not the full screen buffer.
	if err := c.Write(":WAV:STAR 1"); err != nil {
		return err
	}
	return c.Write(":WAV:STOP 1000")
}

func (d *DHODriver) ReadWaveformData(c *scpi.Client) (string, error) {
	// DHO returns bare CSV with no IEEE 488.2 block header.
	// ASCII waveform data never contains 0x0A, so reading to '\n' is safe.
	resp, err := c.Query(":WAV:DATA?")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp), nil
}

func (d *DHODriver) WriteCursorAxis(c *scpi.Client, prefix, name string, valueS float64) (string, error) {
	// DHO addresses cursors in seconds directly using C{name}X notation.
	cmd := fmt.Sprintf("%s:C%sX %g", prefix, name, valueS)
	return cmd, c.Write(cmd)
}

func (d *DHODriver) ReadCursorAxesS(c *scpi.Client, prefix string) (float64, float64, error) {
	axStr, err := c.Query(fmt.Sprintf("%s:CAX?", prefix))
	if err != nil {
		return 0, 0, err
	}
	bxStr, err := c.Query(fmt.Sprintf("%s:CBX?", prefix))
	if err != nil {
		return 0, 0, err
	}
	ax, err := strconv.ParseFloat(strings.TrimSpace(axStr), 64)
	if err != nil {
		return 0, 0, err
	}
	bx, err := strconv.ParseFloat(strings.TrimSpace(bxStr), 64)
	if err != nil {
		return 0, 0, err
	}
	return ax, bx, nil
}

func (d *DHODriver) RegisterMeasureItem(c *scpi.Client, item string, sources ...string) error {
	// :MEASure:STATistic:ITEM registers persistently without clearing cached value,
	// so a stopped DHO returns the last acquisition rather than 9.9E37.
	parts := append([]string{item}, sources...)
	return c.Write(fmt.Sprintf(":MEASure:STATistic:ITEM %s", strings.Join(parts, ",")))
}

func (d *DHODriver) ResolveTwoSourceItem(item string) (string, error) {
	it := strings.ToUpper(item)
	if alias, ok := dhoAliases[it]; ok {
		it = alias
	}
	if _, ok := dhoTwoSourceItems[it]; !ok {
		return "", fmt.Errorf("'%s' is not a valid two-source item for DHO (valid: RRDELAY, RFDELAY, FRDELAY, FFDELAY, RRPHASE, RFPHASE, FRPHASE, FFPHASE)", item)
	}
	return it, nil
}

func (d *DHODriver) TwoSourceItems() map[string]struct{} {
	return dhoTwoSourceItems
}
