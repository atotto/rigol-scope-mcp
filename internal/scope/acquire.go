package scope

import (
	"fmt"
	"strings"

	"github.com/atotto/rigol-scope-mcp/internal/driver"
	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

// AcquireConfig holds the optional parameters for SetAcquire. Only non-nil fields
// are applied.
type AcquireConfig struct {
	Type        *string // :ACQuire:TYPE (NORMAL|AVERAGES|PEAK|HRES)
	Averages    *int    // :ACQuire:AVERages (power of two; used only with type AVERAGES)
	MemoryDepth *string // :ACQuire:MDEPth (AUTO or a numeric point count, e.g. "12000", "1M")
	Bits        *int    // :ACQuire:BITS (MHO/DHO only — selectable ADC resolution)
}

// SetAcquire configures the acquisition system. Only non-nil fields in cfg are
// changed. Acquisition settings issue their writes once and read back the error
// queue; they are not completion-synced (no *WAI/*OPC?), matching the other setters.
func (s *Scope) SetAcquire(cfg AcquireConfig) error {
	if cfg.Averages != nil {
		n := *cfg.Averages
		if n < 2 || n&(n-1) != 0 {
			return fmt.Errorf("averages must be a power of two and at least 2, got %d", n)
		}
	}
	if cfg.MemoryDepth != nil && strings.TrimSpace(*cfg.MemoryDepth) == "" {
		return fmt.Errorf("memory_depth must be AUTO or a point count, got empty string")
	}
	if cfg.Bits != nil {
		if *cfg.Bits <= 0 {
			return fmt.Errorf("bits must be a positive value, got %d", *cfg.Bits)
		}
		ok, err := s.Capability(driver.CapAcquireBits)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("ADC resolution (bits) is not configurable on this model")
		}
		// Selectable resolution exists only in high-resolution mode; other modes
		// are fixed. Reject a conflicting explicit type rather than silently fail.
		if cfg.Type != nil && !strings.EqualFold(strings.TrimSpace(*cfg.Type), "HRES") {
			return fmt.Errorf("bits is only configurable in high-resolution mode; set type=HRES or omit type")
		}
	}

	// bits implies HRES mode, so apply HRES when bits is requested without a type.
	effType := cfg.Type
	if cfg.Bits != nil && effType == nil {
		hres := "HRES"
		effType = &hres
	}

	return s.CallOnce(func(c *scpi.Client, _ driver.ScopeDriver) error {
		if effType != nil {
			if err := c.Write(fmt.Sprintf(":ACQ:TYPE %s", strings.ToUpper(*effType))); err != nil {
				return err
			}
		}
		if cfg.Averages != nil {
			if err := c.Write(fmt.Sprintf(":ACQ:AVER %d", *cfg.Averages)); err != nil {
				return err
			}
		}
		if cfg.MemoryDepth != nil {
			if err := c.Write(fmt.Sprintf(":ACQ:MDEP %s", strings.ToUpper(strings.TrimSpace(*cfg.MemoryDepth)))); err != nil {
				return err
			}
		}
		if cfg.Bits != nil {
			if err := c.Write(fmt.Sprintf(":ACQ:BITS %d", *cfg.Bits)); err != nil {
				return err
			}
		}
		if msg, err := c.CheckError(); err != nil {
			return err
		} else if msg != "" {
			return fmt.Errorf("SCPI error in SetAcquire: %s", msg)
		}
		return nil
	})
}
