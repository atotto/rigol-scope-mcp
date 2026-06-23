package scpi

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// mockConn implements net.Conn backed by two byte buffers.
type mockConn struct {
	read  *bytes.Buffer // data the client will read
	write *bytes.Buffer // data the client has written
}

func newMock(readData string) *mockConn {
	return &mockConn{
		read:  bytes.NewBufferString(readData),
		write: &bytes.Buffer{},
	}
}

func (m *mockConn) Read(b []byte) (int, error)         { return m.read.Read(b) }
func (m *mockConn) Write(b []byte) (int, error)        { return m.write.Write(b) }
func (m *mockConn) Close() error                       { return nil }
func (m *mockConn) LocalAddr() net.Addr                { return &net.TCPAddr{} }
func (m *mockConn) RemoteAddr() net.Addr               { return &net.TCPAddr{} }
func (m *mockConn) SetDeadline(t time.Time) error      { return nil }
func (m *mockConn) SetReadDeadline(t time.Time) error  { return nil }
func (m *mockConn) SetWriteDeadline(t time.Time) error { return nil }

// clientFromMock creates a Client backed by a mockConn (bypasses Dial).
func clientFromMock(readData string) (*Client, *mockConn) {
	mc := newMock(readData)
	c := &Client{conn: mc, reader: bufio.NewReaderSize(mc, 1<<20)}
	return c, mc
}

// MakeBlock builds an IEEE 488.2 definite-length block with 9-digit length field.
func MakeBlock(payload []byte) []byte {
	lenStr := fmt.Sprintf("%09d", len(payload))
	var buf bytes.Buffer
	buf.WriteString("#9")
	buf.WriteString(lenStr)
	buf.Write(payload)
	buf.WriteByte('\n')
	return buf.Bytes()
}

func TestQuery(t *testing.T) {
	c, mc := clientFromMock("RIGOL TECHNOLOGIES,DS1054Z,DS1ZA000000000,00.04.04\n")
	resp, err := c.Query("*IDN?")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if resp != "RIGOL TECHNOLOGIES,DS1054Z,DS1ZA000000000,00.04.04" {
		t.Errorf("unexpected response: %q", resp)
	}
	if !strings.HasSuffix(mc.write.String(), "*IDN?\n") {
		t.Errorf("unexpected write: %q", mc.write.String())
	}
}

func TestWrite(t *testing.T) {
	c, mc := clientFromMock("")
	if err := c.Write(":RUN"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if mc.write.String() != ":RUN\n" {
		t.Errorf("unexpected write: %q", mc.write.String())
	}
}

func TestSyncUsesWaitBarrier(t *testing.T) {
	c, mc := clientFromMock("1\n")
	if err := c.Sync(); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if got, want := mc.write.String(), "*WAI;*OPC?\n"; got != want {
		t.Fatalf("Sync wrote %q, want %q", got, want)
	}
}

func TestReadBlock(t *testing.T) {
	payload := []byte("hello world PNG data")
	c, _ := clientFromMock(string(MakeBlock(payload)))
	got, err := c.ReadBlock()
	if err != nil {
		t.Fatalf("ReadBlock: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("payload mismatch: got %q, want %q", got, payload)
	}
}

func TestReadBlockWithNullBytes(t *testing.T) {
	// PNG payloads contain 0x0A bytes — must not stop at them
	payload := bytes.Repeat([]byte{0x00, 0x0A, 0xFF}, 50)
	c, _ := clientFromMock(string(MakeBlock(payload)))
	got, err := c.ReadBlock()
	if err != nil {
		t.Fatalf("ReadBlock with 0x0A: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Error("payload corrupted by 0x0A bytes")
	}
}

func TestCheckError_NoError(t *testing.T) {
	c, _ := clientFromMock("0\n")
	msg, err := c.CheckError()
	if err != nil {
		t.Fatalf("CheckError: %v", err)
	}
	if msg != "" {
		t.Errorf("expected empty, got %q", msg)
	}
}

func TestCheckError_WithError(t *testing.T) {
	c, _ := clientFromMock("-113,\"Undefined header\"\n0\n")
	msg, err := c.CheckError()
	if err != nil {
		t.Fatalf("CheckError: %v", err)
	}
	if msg != `-113,"Undefined header"` {
		t.Errorf("unexpected msg: %q", msg)
	}
}

func TestIsRetryable(t *testing.T) {
	if IsRetryable(nil) {
		t.Error("nil should not be retryable")
	}
	if !IsRetryable(fmt.Errorf("wrapped: %w", &net.OpError{Op: "read"})) {
		t.Error("net.OpError should be retryable")
	}
	if IsRetryable(fmt.Errorf("scpi error")) {
		t.Error("generic error should not be retryable")
	}
}
