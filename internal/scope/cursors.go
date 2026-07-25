package scope

import (
	"fmt"
	"strings"

	"github.com/atotto/rigol-scope-mcp/internal/driver"
	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

// SetCursorMode sets the cursor mode (OFF, MANUAL, TRACK).
func (s *Scope) SetCursorMode(mode string) error {
	return s.CallOnce(func(c *scpi.Client, _ driver.ScopeDriver) error {
		if err := c.Write(fmt.Sprintf(":CURSor:MODE %s", strings.ToUpper(mode))); err != nil {
			return err
		}
		if msg, err := c.CheckError(); err != nil {
			return err
		} else if msg != "" {
			return fmt.Errorf("SCPI error after :CURSor:MODE: %s", msg)
		}
		return nil
	})
}

// GetCursorMode queries the current cursor mode.
func (s *Scope) GetCursorMode() (string, error) {
	var mode string
	err := s.Call(func(c *scpi.Client, _ driver.ScopeDriver) error {
		resp, err := c.Query(":CURSor:MODE?")
		if err != nil {
			return err
		}
		mode = resp
		return nil
	})
	return mode, err
}

// SetCursorPositions sets cursor A and/or B time positions (in seconds).
func (s *Scope) SetCursorPositions(mode string, ax, bx *float64) error {
	return s.CallOnce(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		m := strings.ToUpper(mode)
		prefix := ":CURSor:MANual"
		if m == "TRACK" || m == "TRAC" {
			prefix = ":CURSor:TRACk"
		}
		for _, pair := range []struct {
			name  string
			value *float64
		}{{"A", ax}, {"B", bx}} {
			if pair.value == nil {
				continue
			}
			cmd, err := d.WriteCursorAxis(c, prefix, pair.name, *pair.value)
			if err != nil {
				return err
			}
			if msg, err := c.CheckError(); err != nil {
				return err
			} else if msg != "" {
				return fmt.Errorf("SCPI error after '%s': %s", cmd, msg)
			}
		}
		return nil
	}))
}

// GetCursorValues reads the current cursor mode and all available readouts.
func (s *Scope) GetCursorValues() (map[string]string, error) {
	var result map[string]string
	err := s.Call(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		mode, err := c.Query(":CURSor:MODE?")
		if err != nil {
			return err
		}
		res := map[string]string{"mode": mode}
		m := strings.ToUpper(mode)
		if m != "MANUAL" && m != "MAN" && m != "TRACK" && m != "TRAC" {
			result = res
			return nil
		}
		prefix := ":CURSor:MANual"
		if m == "TRACK" || m == "TRAC" {
			prefix = ":CURSor:TRACk"
		}
		axS, bxS, err := d.ReadCursorAxesS(c, prefix)
		if err != nil {
			return err
		}
		res["AX_s"] = fmt.Sprintf("%g", axS)
		res["BX_s"] = fmt.Sprintf("%g", bxS)

		for _, q := range []struct{ key, cmd string }{
			{"AX_value", fmt.Sprintf("%s:AXValue?", prefix)},
			{"BX_value", fmt.Sprintf("%s:BXValue?", prefix)},
			{"delta_x", fmt.Sprintf("%s:XDELta?", prefix)},
			{"inv_delta_x", fmt.Sprintf("%s:IXDELta?", prefix)},
		} {
			v, err := c.Query(q.cmd)
			if err != nil {
				return err
			}
			res[q.key] = normalizeMeasurementValue(v)
		}
		if m == "TRACK" || m == "TRAC" {
			for _, q := range []struct{ key, cmd string }{
				{"AY_value", fmt.Sprintf("%s:AYValue?", prefix)},
				{"BY_value", fmt.Sprintf("%s:BYValue?", prefix)},
				{"delta_y", fmt.Sprintf("%s:YDELta?", prefix)},
			} {
				v, err := c.Query(q.cmd)
				if err != nil {
					return err
				}
				res[q.key] = normalizeMeasurementValue(v)
			}
		}
		result = res
		return nil
	}))
	return result, err
}
