package scope

import (
	"strings"
	"testing"
)

// blockResponses is the shared tail of a DS1000Z waveform read: preamble line,
// an IEEE 488.2 block of 5 ASCII samples, then channel scale/offset.
const wfTail = "0,0,5,1,0.001,-0.002,0\n" + "#191,2,3,2,1\n" + "1.0\n0.0\n"

func TestGetWaveformStopsRunningScopeBeforeReadAndRestoresRun(t *testing.T) {
	// Scope is running (AUTO); freezeForWaveform must STOP, then transition to STOP.
	c := newScriptedConn("AUTO\n" + "STOP\n" + wfTail)
	s := scopeWithDS1000Z(c)

	data, err := s.GetWaveform("CHAN1")
	if err != nil {
		t.Fatalf("GetWaveform: %v", err)
	}
	if data.Points != 5 {
		t.Fatalf("Points = %d, want 5", data.Points)
	}
	writes := c.writes.String()
	stopAt := strings.Index(writes, ":STOP")
	dataAt := strings.Index(writes, ":WAV:DATA?")
	if stopAt < 0 {
		t.Fatalf("expected a :STOP before reading the waveform: %q", writes)
	}
	if dataAt < 0 || stopAt > dataAt {
		t.Fatalf(":STOP must precede :WAV:DATA?: %q", writes)
	}
	if !strings.Contains(writes, ":RUN") {
		t.Errorf("a previously running scope must be resumed with :RUN: %q", writes)
	}
	if strings.Contains(writes, "*WAI") || strings.Contains(writes, "*OPC") {
		t.Fatalf("waveform read must not use a completion barrier: %q", writes)
	}
}

func TestGetWaveformLeavesStoppedScopeStopped(t *testing.T) {
	// Scope already STOP; no extra :STOP and no :RUN restore.
	c := newScriptedConn("STOP\n" + wfTail)
	s := scopeWithDS1000Z(c)

	if _, err := s.GetWaveform("CHAN1"); err != nil {
		t.Fatalf("GetWaveform: %v", err)
	}
	writes := c.writes.String()
	if strings.Contains(writes, ":STOP") {
		t.Errorf("already-stopped scope should not be sent :STOP: %q", writes)
	}
	if strings.Contains(writes, ":RUN") {
		t.Errorf("already-stopped scope must not be resumed: %q", writes)
	}
}
