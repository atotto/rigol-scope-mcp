package scope

import (
	"strings"
	"testing"
)

func TestNormalizeMeasurementValue(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "normal", raw: "1.250000E+00", want: "1.250000E+00"},
		{name: "trim normal", raw: "  2.5\n", want: "2.5"},
		{name: "sentinel", raw: "9.9E37", want: "invalid (scope returned 9.9E37; value unavailable or not ready)"},
		{name: "sentinel notation", raw: "+9.900000e+37", want: "invalid (scope returned +9.900000e+37; value unavailable or not ready)"},
		{name: "empty", raw: " \n", want: "invalid (scope returned no value; value unavailable or not ready)"},
		{name: "malformed", raw: "OVR", want: "OVR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeMeasurementValue(tt.raw); got != tt.want {
				t.Fatalf("normalizeMeasurementValue(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestMeasureMarksInvalidSentinel(t *testing.T) {
	c := newScriptedConn("9.9E37\n")
	s := scopeWithDS1000Z(c)

	value, err := s.Measure("CHAN1", "VPP")
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	if !strings.HasPrefix(value, "invalid (scope returned 9.9E37;") {
		t.Fatalf("Measure value = %q, want explicit invalid value", value)
	}
}

func TestMeasureBetweenMarksInvalidSentinel(t *testing.T) {
	c := newScriptedConn("9.9E37\n")
	s := scopeWithDS1000Z(c)

	value, err := s.MeasureBetween("CHAN1", "CHAN2", "RDELAY")
	if err != nil {
		t.Fatalf("MeasureBetween: %v", err)
	}
	if !strings.HasPrefix(value, "invalid (scope returned 9.9E37;") {
		t.Fatalf("MeasureBetween value = %q, want explicit invalid value", value)
	}
}

func TestGetCursorValuesMarksInvalidSentinel(t *testing.T) {
	c := newScriptedConn("MANUAL\n0\n0.001\n9.9E37\n1.0\n0.001\n1000\n")
	s := scopeWithDHO(c)

	values, err := s.GetCursorValues()
	if err != nil {
		t.Fatalf("GetCursorValues: %v", err)
	}
	if !strings.HasPrefix(values["AX_value"], "invalid (scope returned 9.9E37;") {
		t.Fatalf("AX_value = %q, want explicit invalid value", values["AX_value"])
	}
	if got, want := values["BX_value"], "1.0"; got != want {
		t.Fatalf("BX_value = %q, want %q", got, want)
	}
}

func TestSendRawPreservesInvalidSentinel(t *testing.T) {
	c := newScriptedConn("9.9E37\n")
	s := scopeWithDS1000Z(c)

	value, err := s.SendRaw(":MEASure:ITEM? VPP,CHAN1")
	if err != nil {
		t.Fatalf("SendRaw: %v", err)
	}
	if got, want := value, "9.9E37"; got != want {
		t.Fatalf("SendRaw value = %q, want %q", got, want)
	}
}
