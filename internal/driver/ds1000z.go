package driver

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

// DS1000Z screen geometry for pixel-based cursor positioning.
const (
	screenDivisions = 12
	pointsPerDiv    = 50                             // 600 points across 12 divisions
	screenPoints    = screenDivisions * pointsPerDiv // 600
	screenCenter    = screenPoints / 2               // 300
	cursorMin       = 5
	cursorMax       = 594
)

var ds1000zTwoSourceItems = map[string]struct{}{
	"RDELAY": {}, "FDELAY": {}, "RPHASE": {}, "FPHASE": {},
}

// DS1000ZDriver handles Rigol DS1000Z / MSO1000Z series (8-bit).
type DS1000ZDriver struct{}

var ds1000zProbeRatios = map[float64]struct{}{
	0.01: {}, 0.02: {}, 0.05: {}, 0.1: {}, 0.2: {}, 0.5: {},
	1: {}, 2: {}, 5: {}, 10: {}, 20: {}, 50: {}, 100: {}, 200: {}, 500: {}, 1000: {},
}

func (d *DS1000ZDriver) Name() string { return "DS1000Z" }

func (d *DS1000ZDriver) Matches(idn string) bool {
	up := strings.ToUpper(idn)
	return strings.Contains(up, "DS1") || strings.Contains(up, "MSO1")
}

func (d *DS1000ZDriver) ScreenshotQuery() string {
	return ":DISPlay:DATA? ON,OFF,PNG"
}

// HasCapability reports DS1000Z feature support. The family has a fixed 8-bit ADC
// and none of the newer analysis subsystems (Bode, AFG, DVM, histogram, FFT search),
// so every optional capability is unavailable.
func (d *DS1000ZDriver) HasCapability(c *scpi.Client, cap Capability) (bool, error) {
	return false, nil
}

func (d *DS1000ZDriver) MathPrefix() string { return ":MATH" }

func (d *DS1000ZDriver) HasFFTSplit() bool { return true }

func (d *DS1000ZDriver) MathDisplayWriteOnly() bool { return true }

func (d *DS1000ZDriver) Autoscale(c *scpi.Client) error {
	_, err := c.QuerySlow(":AUToscale;*WAI;*OPC?")
	return err
}

func (d *DS1000ZDriver) ValidateChannelConfig(probe, scale float64, offset *float64) error {
	if err := ValidateBasicChannelConfig(probe, scale, offset); err != nil {
		return err
	}
	if _, ok := ds1000zProbeRatios[probe]; !ok {
		return fmt.Errorf("probe %g is invalid for DS1000Z", probe)
	}
	minScale, maxScale := 0.001*probe, 10*probe
	if scale < minScale || scale > maxScale {
		return fmt.Errorf("scale_v_div %g is out of range for DS1000Z with %gX probe (valid: %g to %g V/div)", scale, probe, minScale, maxScale)
	}
	if offset != nil {
		maxOffset := 2 * probe
		if scale >= 0.5*probe {
			maxOffset = 100 * probe
		}
		if *offset < -maxOffset || *offset > maxOffset {
			return fmt.Errorf("offset_v %g is out of range for DS1000Z with %gX probe at %g V/div (valid: %g to %g V)", *offset, probe, scale, -maxOffset, maxOffset)
		}
	}
	return nil
}

func (d *DS1000ZDriver) ValidateTriggerLevel(level, scale, offset float64) error {
	if math.IsNaN(level) || math.IsInf(level, 0) {
		return fmt.Errorf("trigger level must be finite, got %g", level)
	}
	minLevel, maxLevel := -5*scale-offset, 5*scale-offset
	margin := math.Max(1e-12, math.Abs(scale)*1e-6)
	// The guide documents inclusive bounds, but DS1000Z firmware can wedge its
	// SCPI session when a level on a bound is applied. Include a small tolerance
	// so floating-point representation cannot move a boundary value inside.
	if level <= minLevel+margin || level >= maxLevel-margin {
		return fmt.Errorf("trigger level %.9g is unsafe for DS1000Z at scale %.9g and offset %.9g (must be strictly between %.9g and %.9g V)", level, scale, offset, minLevel, maxLevel)
	}
	return nil
}

func (d *DS1000ZDriver) PrepareWaveform(c *scpi.Client) error {
	return nil // DS1000Z uses the full screen buffer by default
}

func (d *DS1000ZDriver) ReadWaveformData(c *scpi.Client) (string, error) {
	// DS1000Z wraps the ASCII CSV in an IEEE 488.2 definite-length block.
	if err := c.Write(":WAV:DATA?"); err != nil {
		return "", err
	}
	payload, err := c.ReadBlock()
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func (d *DS1000ZDriver) WriteCursorAxis(c *scpi.Client, prefix, name string, valueS float64) (string, error) {
	px, err := timeToScreenX(c, valueS)
	if err != nil {
		return "", err
	}
	cmd := fmt.Sprintf("%s:%sX %d", prefix, name, px)
	return cmd, c.Write(cmd)
}

func (d *DS1000ZDriver) ReadCursorAxesS(c *scpi.Client, prefix string) (float64, float64, error) {
	axStr, err := c.Query(fmt.Sprintf("%s:AX?", prefix))
	if err != nil {
		return 0, 0, err
	}
	bxStr, err := c.Query(fmt.Sprintf("%s:BX?", prefix))
	if err != nil {
		return 0, 0, err
	}
	axPx, err := strconv.ParseFloat(strings.TrimSpace(axStr), 64)
	if err != nil {
		return 0, 0, err
	}
	bxPx, err := strconv.ParseFloat(strings.TrimSpace(bxStr), 64)
	if err != nil {
		return 0, 0, err
	}
	ax, err := screenXToTime(c, int(math.Round(axPx)))
	if err != nil {
		return 0, 0, err
	}
	bx, err := screenXToTime(c, int(math.Round(bxPx)))
	if err != nil {
		return 0, 0, err
	}
	return ax, bx, nil
}

func (d *DS1000ZDriver) RegisterMeasureItem(c *scpi.Client, item string, sources ...string) error {
	parts := append([]string{item}, sources...)
	return c.Write(fmt.Sprintf(":MEASure:ITEM %s", strings.Join(parts, ",")))
}

func (d *DS1000ZDriver) ResolveTwoSourceItem(item string) (string, error) {
	it := strings.ToUpper(item)
	if _, ok := ds1000zTwoSourceItems[it]; !ok {
		return "", fmt.Errorf("'%s' is not a valid two-source item for DS1000Z (valid: RDELAY, FDELAY, RPHASE, FPHASE)", item)
	}
	return it, nil
}

func (d *DS1000ZDriver) TwoSourceItems() map[string]struct{} {
	return ds1000zTwoSourceItems
}

// timeToScreenX converts seconds to a DS1000Z screen pixel position (clamped 5–594).
func timeToScreenX(c *scpi.Client, timeS float64) (int, error) {
	scaleStr, err := c.Query(":TIM:SCAL?")
	if err != nil {
		return 0, err
	}
	offsetStr, err := c.Query(":TIM:OFFS?")
	if err != nil {
		return 0, err
	}
	scale, err := strconv.ParseFloat(strings.TrimSpace(scaleStr), 64)
	if err != nil {
		return 0, err
	}
	offset, err := strconv.ParseFloat(strings.TrimSpace(offsetStr), 64)
	if err != nil {
		return 0, err
	}
	px := int(math.Round((timeS-offset)*pointsPerDiv/scale + screenCenter))
	if px < cursorMin {
		px = cursorMin
	}
	if px > cursorMax {
		px = cursorMax
	}
	return px, nil
}

// screenXToTime converts a DS1000Z pixel position back to seconds.
func screenXToTime(c *scpi.Client, screenX int) (float64, error) {
	scaleStr, err := c.Query(":TIM:SCAL?")
	if err != nil {
		return 0, err
	}
	offsetStr, err := c.Query(":TIM:OFFS?")
	if err != nil {
		return 0, err
	}
	scale, err := strconv.ParseFloat(strings.TrimSpace(scaleStr), 64)
	if err != nil {
		return 0, err
	}
	offset, err := strconv.ParseFloat(strings.TrimSpace(offsetStr), 64)
	if err != nil {
		return 0, err
	}
	return float64(screenX-screenCenter)*scale/pointsPerDiv + offset, nil
}
