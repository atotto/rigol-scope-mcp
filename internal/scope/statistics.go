package scope

import (
	"fmt"
	"strings"

	"github.com/atotto/rigol-scope-mcp/internal/driver"
	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

// statisticTypes maps the human-facing result key to the SCPI statistic type
// keyword accepted by :MEASure:STATistic:ITEM? on both families.
var statisticTypes = []struct{ key, scpi string }{
	{"current", "CURRent"},
	{"maximum", "MAXimum"},
	{"minimum", "MINimum"},
	{"average", "AVERages"},
	{"deviation", "DEViation"},
}

// MeasureStatistics enables the statistics function for item over the given
// source(s) and returns its current/maximum/minimum/average/deviation values.
//
// A single-source item (e.g. VPP, FREQUENCY) takes one source; a two-source item
// (delay/phase) takes two and is mapped to the family's name. When reset is true the
// statistics history is cleared first, so the result reflects only new acquisitions.
//
// The statistics command family (:MEASure:STATistic:*) is identical on DS1000Z and
// DHO/MHO, so this is a read-path operation eligible for transient-error retry.
func (s *Scope) MeasureStatistics(item string, sources []string, reset bool) (map[string]string, error) {
	it := strings.ToUpper(item)
	_, isTwoSource := driver.AllTwoSourceItems[it]
	if isTwoSource {
		if len(sources) != 2 {
			return nil, fmt.Errorf("two-source item '%s' requires exactly two sources", item)
		}
	} else {
		if _, ok := measureItems[it]; !ok {
			return nil, fmt.Errorf("unknown measurement item '%s'", item)
		}
		if len(sources) != 1 {
			return nil, fmt.Errorf("item '%s' requires exactly one source", item)
		}
	}
	srcs := make([]string, len(sources))
	for i, s := range sources {
		srcs[i] = strings.ToUpper(s)
	}

	result := map[string]string{}
	err := s.Call(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		name := it
		if isTwoSource {
			resolved, err := d.ResolveTwoSourceItem(it)
			if err != nil {
				return err
			}
			name = resolved
		}
		if err := c.Write(":MEASure:STATistic:DISPlay ON"); err != nil {
			return err
		}
		if reset {
			if err := c.Write(":MEASure:STATistic:RESet"); err != nil {
				return err
			}
		}
		args := strings.Join(append([]string{name}, srcs...), ",")
		if err := c.Write(fmt.Sprintf(":MEASure:STATistic:ITEM %s", args)); err != nil {
			return err
		}
		for _, st := range statisticTypes {
			resp, err := c.Query(fmt.Sprintf(":MEASure:STATistic:ITEM? %s,%s", st.scpi, args))
			if err != nil {
				return err
			}
			result[st.key] = normalizeMeasurementValue(resp)
		}
		return nil
	}))
	if err != nil {
		return nil, err
	}
	return result, nil
}
