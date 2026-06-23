package scope

import (
	"bytes"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/atotto/rigol-scope-mcp/internal/driver"
	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

type scriptedConn struct {
	read   bytes.Buffer
	writes bytes.Buffer
	closed bool
}

func newScriptedConn(responses string) *scriptedConn {
	c := &scriptedConn{}
	c.read.WriteString(responses)
	return c
}

func (c *scriptedConn) Read(p []byte) (int, error)       { return c.read.Read(p) }
func (c *scriptedConn) Write(p []byte) (int, error)      { return c.writes.Write(p) }
func (c *scriptedConn) Close() error                     { c.closed = true; return nil }
func (c *scriptedConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *scriptedConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *scriptedConn) SetDeadline(time.Time) error      { return nil }
func (c *scriptedConn) SetReadDeadline(time.Time) error  { return nil }
func (c *scriptedConn) SetWriteDeadline(time.Time) error { return nil }

func scopeWithDS1000Z(c net.Conn) *Scope {
	return &Scope{client: scpi.NewClient(c), drv: &driver.DS1000ZDriver{}}
}

func scopeWithDHO(c net.Conn) *Scope {
	return &Scope{client: scpi.NewClient(c), drv: &driver.DHODriver{}}
}

func TestSetChannelRejectsOutOfRangeBeforeSettingWrite(t *testing.T) {
	c := newScriptedConn("10\n0.01\n")
	s := scopeWithDS1000Z(c)
	scale := 0.005

	err := s.SetChannel("CHAN1", nil, &scale, nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("SetChannel error = %v, want range error", err)
	}
	if got := c.writes.String(); strings.Contains(got, ":CHAN1:SCAL ") {
		t.Fatalf("invalid scale was sent to instrument: %q", got)
	}
	if c.closed {
		t.Fatal("validation error should not discard a healthy connection")
	}
}

func TestSetChannelRejectsDisplayedFFTBeforeSettingWrite(t *testing.T) {
	c := newScriptedConn("10\n0.01\n1\nFFT\n")
	s := scopeWithDS1000Z(c)
	scale := 0.02

	err := s.SetChannel("CHAN1", nil, &scale, nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "disable the math display") {
		t.Fatalf("SetChannel error = %v, want FFT display guidance", err)
	}
	if got := c.writes.String(); strings.Contains(got, ":CHAN1:SCAL ") {
		t.Fatalf("scale was sent while FFT was running: %q", got)
	}
}

func TestSetChannelValidatesRequestedProbeAndScaleTogether(t *testing.T) {
	c := newScriptedConn("1\n0.001\n")
	s := scopeWithDS1000Z(c)
	probe, scale := 10.0, 0.005

	err := s.SetChannel("CHAN1", nil, &scale, nil, &probe, nil)
	if err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("SetChannel error = %v, want range error", err)
	}
	writes := c.writes.String()
	if strings.Contains(writes, ":CHAN1:PROB ") || strings.Contains(writes, ":CHAN1:SCAL ") {
		t.Fatalf("invalid probe/scale combination was sent: %q", writes)
	}
}

func TestSetChannelAllowsDisabledFFT(t *testing.T) {
	c := newScriptedConn("10\n0.01\n0\n0\n")
	s := scopeWithDS1000Z(c)
	scale, offset := 0.02, -0.05

	if err := s.SetChannel("CHAN1", nil, &scale, &offset, nil, nil); err != nil {
		t.Fatalf("SetChannel: %v", err)
	}
	writes := c.writes.String()
	for _, command := range []string{":CHAN1:SCAL 0.02\n", ":CHAN1:OFFS -0.05\n"} {
		if !strings.Contains(writes, command) {
			t.Errorf("writes %q do not contain %q", writes, command)
		}
	}
	if strings.Contains(writes, "*WAI") {
		t.Fatalf("ordinary settings must not use a completion barrier: %q", writes)
	}
}

func TestSetMathDisplayIsWriteOnlyOnDS1000Z(t *testing.T) {
	c := newScriptedConn("")
	s := scopeWithDS1000Z(c)
	display := false

	result, err := s.SetMath(MathConfig{Display: &display})
	if err != nil {
		t.Fatalf("SetMath: %v", err)
	}
	if result.ReadbackSafe {
		t.Fatal("DS1000Z math display change must suppress immediate readback")
	}
	if got, want := c.writes.String(), ":MATH:DISP OFF\n"; got != want {
		t.Fatalf("writes = %q, want %q", got, want)
	}
}

func TestSetMathChecksOtherSettingsBeforeDS1000ZDisplay(t *testing.T) {
	c := newScriptedConn("0,\"No error\"\n")
	s := scopeWithDS1000Z(c)
	operator := "FFT"
	display := true

	result, err := s.SetMath(MathConfig{Operator: &operator, Display: &display})
	if err != nil {
		t.Fatalf("SetMath: %v", err)
	}
	if result.ReadbackSafe {
		t.Fatal("DS1000Z math display change must suppress immediate readback")
	}
	writes := c.writes.String()
	operatorAt := strings.Index(writes, ":MATH:OPER FFT\n")
	errorAt := strings.Index(writes, ":SYSTem:ERRor?\n")
	displayAt := strings.Index(writes, ":MATH:DISP ON\n")
	if operatorAt < 0 || errorAt < 0 || displayAt < 0 || !(operatorAt < errorAt && errorAt < displayAt) {
		t.Fatalf("unexpected command order: %q", writes)
	}
	if strings.Contains(writes[displayAt+len(":MATH:DISP ON\n"):], "?") {
		t.Fatalf("query sent after DS1000Z math display change: %q", writes)
	}
}

func TestSetMathWithoutDisplayChecksErrorOnDS1000Z(t *testing.T) {
	c := newScriptedConn("0,\"No error\"\n")
	s := scopeWithDS1000Z(c)
	window := "HANN"

	result, err := s.SetMath(MathConfig{FFTWindow: &window})
	if err != nil {
		t.Fatalf("SetMath: %v", err)
	}
	if !result.ReadbackSafe {
		t.Fatal("DS1000Z math setting without a display change should allow readback")
	}
	writes := c.writes.String()
	if !strings.Contains(writes, ":MATH:FFT:WIND HANN\n") ||
		!strings.Contains(writes, ":SYSTem:ERRor?\n") {
		t.Fatalf("unexpected writes: %q", writes)
	}
}

func TestSetMathDisplayKeepsReadbackOnDHO(t *testing.T) {
	c := newScriptedConn("0,\"No error\"\n")
	s := scopeWithDHO(c)
	display := false

	result, err := s.SetMath(MathConfig{Display: &display})
	if err != nil {
		t.Fatalf("SetMath: %v", err)
	}
	if !result.ReadbackSafe {
		t.Fatal("DHO math display change should preserve readback")
	}
	if got, want := c.writes.String(), ":MATH1:DISP OFF\n:SYSTem:ERRor?\n"; got != want {
		t.Fatalf("writes = %q, want %q", got, want)
	}
}

func TestStopReturnsPostCommandStatus(t *testing.T) {
	// DS1000Z can return the pre-command status once before the transition is visible.
	c := newScriptedConn("AUTO\nSTOP\n")
	s := &Scope{client: scpi.NewClient(c)}

	status, err := s.Stop()
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if status != "STOP" {
		t.Fatalf("Stop status = %q, want STOP", status)
	}
	if strings.Contains(c.writes.String(), "*WAI") {
		t.Fatalf("Stop must not use a completion barrier: %q", c.writes.String())
	}
}

func TestRunReturnsPostCommandStatus(t *testing.T) {
	c := newScriptedConn("STOP\nAUTO\n")
	s := &Scope{client: scpi.NewClient(c)}

	status, err := s.Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if status != "AUTO" {
		t.Fatalf("Run status = %q, want AUTO", status)
	}
}

func TestSingleReturnsSettledStatus(t *testing.T) {
	c := newScriptedConn("TD\nSTOP\n")
	s := &Scope{client: scpi.NewClient(c)}

	status, err := s.Single()
	if err != nil {
		t.Fatalf("Single: %v", err)
	}
	if status != "STOP" {
		t.Fatalf("Single status = %q, want STOP", status)
	}
	if strings.Contains(c.writes.String(), "*WAI") || strings.Contains(c.writes.String(), ":SYSTem:ERRor?") {
		t.Fatalf("Single must use status readback only: %q", c.writes.String())
	}
}

func TestSetTimebaseRejectsDisplayedFFTBeforeSettingWrite(t *testing.T) {
	c := newScriptedConn("1\nFFT\n")
	s := scopeWithDS1000Z(c)
	scale := 0.001

	err := s.SetTimebase(&scale, nil)
	if err == nil || !strings.Contains(err.Error(), "disable the math display") {
		t.Fatalf("SetTimebase error = %v, want FFT display guidance", err)
	}
	if got := c.writes.String(); strings.Contains(got, ":TIM:SCAL ") {
		t.Fatalf("timebase was sent while FFT was running: %q", got)
	}
}

func TestSetTriggerRejectsDisplayedFFTBeforeSettingWrite(t *testing.T) {
	c := newScriptedConn("1\nFFT\n")
	s := scopeWithDS1000Z(c)
	level := 0.06

	err := s.SetTrigger(nil, nil, &level)
	if err == nil || !strings.Contains(err.Error(), "disable the math display") {
		t.Fatalf("SetTrigger error = %v, want FFT display guidance", err)
	}
	if got := c.writes.String(); strings.Contains(got, ":TRIGger:MODE EDGE\n") {
		t.Fatalf("trigger setting was sent while FFT was displayed: %q", got)
	}
}

func TestSetTriggerRejectsUnsafeBoundaryBeforeSettingWrite(t *testing.T) {
	c := newScriptedConn("0\n0.01\n-0.057\n")
	s := scopeWithDS1000Z(c)
	source := "CHAN1"
	level := 0.007

	err := s.SetTrigger(&source, nil, &level)
	if err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("SetTrigger error = %v, want unsafe boundary error", err)
	}
	if got := c.writes.String(); strings.Contains(got, ":TRIGger:MODE EDGE\n") {
		t.Fatalf("unsafe trigger setting was sent: %q", got)
	}
}

func TestCallOnceDoesNotRetryCommunicationFailure(t *testing.T) {
	c := newScriptedConn("")
	s := &Scope{client: scpi.NewClient(c)}
	attempts := 0

	err := s.CallOnce(func(*scpi.Client, driver.ScopeDriver) error {
		attempts++
		return &net.OpError{Op: "read", Err: net.ErrClosed}
	})
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	if err == nil || !strings.Contains(err.Error(), "was not retried") {
		t.Fatalf("CallOnce error = %v, want no-retry warning", err)
	}
	if !c.closed || s.client != nil {
		t.Fatal("communication failure should invalidate the connection")
	}
}
