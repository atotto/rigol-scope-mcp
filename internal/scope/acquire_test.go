package scope

import (
	"strings"
	"testing"

	"github.com/atotto/rigol-scope-mcp/internal/driver"
)

func TestSetAcquireWritesSettingsOnceWithoutBarrier(t *testing.T) {
	// Responses: CheckError drain returns "0,..." meaning no error.
	c := newScriptedConn("0,\"No error\"\n")
	s := scopeWithDS1000Z(c)

	avg := 128
	depth := "12000"
	typ := "AVERAGES"
	if err := s.SetAcquire(AcquireConfig{Type: &typ, Averages: &avg, MemoryDepth: &depth}); err != nil {
		t.Fatalf("SetAcquire: %v", err)
	}
	writes := c.writes.String()
	for _, cmd := range []string{":ACQ:TYPE AVERAGES\n", ":ACQ:AVER 128\n", ":ACQ:MDEP 12000\n"} {
		if !strings.Contains(writes, cmd) {
			t.Errorf("writes %q do not contain %q", writes, cmd)
		}
	}
	if strings.Contains(writes, "*WAI") || strings.Contains(writes, "*OPC") {
		t.Fatalf("acquisition settings must not use a completion barrier: %q", writes)
	}
}

func TestSetAcquireRejectsNonPowerOfTwoAverages(t *testing.T) {
	c := newScriptedConn("")
	s := scopeWithDS1000Z(c)

	avg := 100
	err := s.SetAcquire(AcquireConfig{Averages: &avg})
	if err == nil || !strings.Contains(err.Error(), "power of two") {
		t.Fatalf("SetAcquire error = %v, want power-of-two error", err)
	}
	if c.writes.Len() != 0 {
		t.Fatalf("no command should be sent for invalid averages: %q", c.writes.String())
	}
}

func TestSetAcquireRejectsBitsOnDS1000Z(t *testing.T) {
	// DS1000Z HasCapability(CapAcquireBits) returns false without any I/O.
	c := newScriptedConn("")
	s := scopeWithDS1000Z(c)

	bits := 12
	err := s.SetAcquire(AcquireConfig{Bits: &bits})
	if err == nil || !strings.Contains(err.Error(), "not configurable") {
		t.Fatalf("SetAcquire error = %v, want unsupported-bits error", err)
	}
	if strings.Contains(c.writes.String(), ":ACQ:BITS") {
		t.Fatalf("bits command must not be sent on DS1000Z: %q", c.writes.String())
	}
}

func TestSetAcquireBitsForcesHResOnDHO(t *testing.T) {
	c := newScriptedConn("0,\"No error\"\n")
	s := scopeWithDHO(c)

	bits := 16
	if err := s.SetAcquire(AcquireConfig{Bits: &bits}); err != nil {
		t.Fatalf("SetAcquire: %v", err)
	}
	writes := c.writes.String()
	if !strings.Contains(writes, ":ACQ:TYPE HRES\n") {
		t.Errorf("bits should force HRES mode: %q", writes)
	}
	if !strings.Contains(writes, ":ACQ:BITS 16\n") {
		t.Errorf("bits value not written: %q", writes)
	}
}

func TestSetAcquireBitsRejectsConflictingType(t *testing.T) {
	c := newScriptedConn("")
	s := scopeWithDHO(c)

	bits := 16
	typ := "NORMAL"
	err := s.SetAcquire(AcquireConfig{Type: &typ, Bits: &bits})
	if err == nil || !strings.Contains(err.Error(), "high-resolution") {
		t.Fatalf("SetAcquire error = %v, want HRES-conflict error", err)
	}
	if c.writes.Len() != 0 {
		t.Fatalf("no command should be sent on conflicting type: %q", c.writes.String())
	}
}

func TestCapabilityCachesResult(t *testing.T) {
	c := newScriptedConn("")
	s := scopeWithDS1000Z(c)

	for i := 0; i < 2; i++ {
		ok, err := s.Capability(driver.CapBode)
		if err != nil {
			t.Fatalf("Capability: %v", err)
		}
		if ok {
			t.Fatalf("DS1000Z should not report Bode capability")
		}
	}
	// DS1000Z resolves capabilities without SCPI I/O.
	if c.writes.Len() != 0 {
		t.Fatalf("DS1000Z capability detection should issue no commands: %q", c.writes.String())
	}
}

func TestMeasureStatisticsReadsAllTypes(t *testing.T) {
	// One response per statistic type query (current, max, min, avg, deviation).
	c := newScriptedConn("1.0\n1.2\n0.9\n1.05\n0.08\n")
	s := scopeWithDS1000Z(c)

	values, err := s.MeasureStatistics("VPP", []string{"CHAN1"}, false)
	if err != nil {
		t.Fatalf("MeasureStatistics: %v", err)
	}
	for _, k := range []string{"current", "maximum", "minimum", "average", "deviation"} {
		if _, ok := values[k]; !ok {
			t.Errorf("missing statistic %q in %v", k, values)
		}
	}
	writes := c.writes.String()
	if !strings.Contains(writes, ":MEASure:STATistic:DISPlay ON\n") {
		t.Errorf("statistics display was not enabled: %q", writes)
	}
	if !strings.Contains(writes, ":MEASure:STATistic:ITEM VPP,CHAN1\n") {
		t.Errorf("statistics item was not registered: %q", writes)
	}
	if !strings.Contains(writes, ":MEASure:STATistic:ITEM? CURRent,VPP,CHAN1\n") {
		t.Errorf("statistic query missing: %q", writes)
	}
}

func TestMeasureStatisticsMarksOnlyInvalidValues(t *testing.T) {
	c := newScriptedConn("1.0\n9.9E37\n0.9\n+9.900000e+37\n0.08\n")
	s := scopeWithDS1000Z(c)

	values, err := s.MeasureStatistics("VPP", []string{"CHAN1"}, false)
	if err != nil {
		t.Fatalf("MeasureStatistics: %v", err)
	}
	for _, key := range []string{"maximum", "average"} {
		if !strings.HasPrefix(values[key], "invalid (scope returned ") {
			t.Errorf("%s = %q, want explicit invalid value", key, values[key])
		}
	}
	for key, want := range map[string]string{
		"current": "1.0", "minimum": "0.9", "deviation": "0.08",
	} {
		if got := values[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestMeasureStatisticsRejectsWrongSourceCount(t *testing.T) {
	c := newScriptedConn("")
	s := scopeWithDS1000Z(c)

	if _, err := s.MeasureStatistics("VPP", []string{"CHAN1", "CHAN2"}, false); err == nil {
		t.Error("expected error for single-source item with two sources")
	}
	if _, err := s.MeasureStatistics("RDELAY", []string{"CHAN1"}, false); err == nil {
		t.Error("expected error for two-source item with one source")
	}
}
