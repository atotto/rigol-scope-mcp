package scope

import (
	"fmt"
	"strconv"
	"strings"
)

const invalidMeasurementThreshold = 9e37

// normalizeMeasurementValue makes the scope's invalid sentinel explicit while
// preserving valid measurement values as strings.
func normalizeMeasurementValue(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "invalid (scope returned no value; value unavailable or not ready)"
	}

	parsed, err := strconv.ParseFloat(value, 64)
	if err == nil && parsed >= invalidMeasurementThreshold {
		return fmt.Sprintf("invalid (scope returned %s; value unavailable or not ready)", value)
	}
	return value
}
