// Package driver defines per-family SCPI dialect drivers for Rigol oscilloscopes.
package driver

import (
	"fmt"
	"math"

	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

// Capability names an optional analysis feature whose availability depends on the
// scope family and, for some, on installed licence options. Generic logic queries
// HasCapability before exposing a feature so MHO-only tools fail clearly on DS1000Z.
type Capability string

const (
	// CapAcquireBits is selectable ADC resolution (:ACQuire:BITS); MHO/DHO only.
	CapAcquireBits Capability = "acquire_bits"
	// CapImpedance50 is a 50 Ω input impedance setting (:CHANnel<n>:IMPedance); MHO/DHO only.
	CapImpedance50 Capability = "impedance_50ohm"
	// CapBode is the frequency-response / Bode plot subsystem; requires an AFG option.
	CapBode Capability = "bode_plot"
	// CapAFG is the built-in arbitrary waveform generator; requires an AFG option.
	CapAFG Capability = "afg"
	// CapDVM is the digital voltmeter subsystem; MHO/DHO only.
	CapDVM Capability = "dvm"
	// CapHistogram is the waveform histogram subsystem; MHO/DHO only.
	CapHistogram Capability = "histogram"
	// CapFFTSearch is FFT automatic peak search; MHO/DHO only.
	CapFFTSearch Capability = "fft_peak_search"
)

// ScopeDriver encapsulates the SCPI commands and conventions that differ between
// Rigol scope families. Generic logic delegates to the active driver.
type ScopeDriver interface {
	Name() string

	// Matches returns true if this driver handles the scope identified by idn (*IDN? string).
	Matches(idn string) bool

	// HasCapability reports whether cap is available on this instrument. It may
	// issue SCPI queries (e.g. :SYSTem:OPTion:STATus?) to detect installed options.
	HasCapability(c *scpi.Client, cap Capability) (bool, error)

	// MathPrefix is the SCPI root for the primary math operation: ":MATH" on
	// DS1000Z, ":MATH1" on DHO/MHO which number their math channels. DHO/MHO do
	// not answer the bare ":MATH:..." form, so all math commands route through this.
	MathPrefix() string

	// HasFFTSplit reports whether <MathPrefix>:FFT:SPLit exists (DS1000Z only;
	// DHO/MHO have no split-screen FFT command and never answer the query).
	HasFFTSplit() bool

	// MathDisplayWriteOnly reports whether changing the math display must be the
	// final command in an operation. DS1000Z firmware can wedge its port 5555
	// session when a query immediately follows :MATH:DISPlay ON/OFF.
	MathDisplayWriteOnly() bool

	// ScreenshotQuery returns the :DISPlay:DATA? command string for this family.
	ScreenshotQuery() string

	// Autoscale issues the auto-setup command and blocks until complete.
	Autoscale(c *scpi.Client) error

	// ValidateChannelConfig checks family-specific channel limits before any
	// setting command is sent. probe and scale are the effective values after
	// applying the requested configuration.
	ValidateChannelConfig(probe, scale float64, offset *float64) error

	// ValidateTriggerLevel checks a channel-sourced edge trigger level against
	// the family-specific vertical window.
	ValidateTriggerLevel(level, scale, offset float64) error

	// PrepareWaveform issues any setup needed before :WAV:PRE? / :WAV:DATA?.
	PrepareWaveform(c *scpi.Client) error

	// ReadWaveformData issues :WAV:DATA? and returns the CSV payload (header stripped).
	ReadWaveformData(c *scpi.Client) (string, error)

	// WriteCursorAxis sets cursor axis name ("A" or "B") under prefix to valueS seconds.
	// Returns the command string sent (for error reporting).
	WriteCursorAxis(c *scpi.Client, prefix, name string, valueS float64) (string, error)

	// ReadCursorAxesS returns the (A, B) cursor X positions in seconds.
	ReadCursorAxesS(c *scpi.Client, prefix string) (ax, bx float64, err error)

	// RegisterMeasureItem activates item for the given source(s) so the next
	// :MEASure:ITEM? returns its value.
	RegisterMeasureItem(c *scpi.Client, item string, sources ...string) error

	// ResolveTwoSourceItem maps a requested two-source item onto this family's name.
	// Returns an error if the item is not supported.
	ResolveTwoSourceItem(item string) (string, error)

	// TwoSourceItems returns the set of two-source item names this family accepts.
	TwoSourceItems() map[string]struct{}
}

// ValidateBasicChannelConfig checks constraints common to all supported families.
func ValidateBasicChannelConfig(probe, scale float64, offset *float64) error {
	if math.IsNaN(probe) || math.IsInf(probe, 0) || probe <= 0 {
		return fmt.Errorf("probe must be a finite positive value, got %g", probe)
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return fmt.Errorf("scale_v_div must be a finite positive value, got %g", scale)
	}
	if offset != nil && (math.IsNaN(*offset) || math.IsInf(*offset, 0)) {
		return fmt.Errorf("offset_v must be finite, got %g", *offset)
	}
	return nil
}
