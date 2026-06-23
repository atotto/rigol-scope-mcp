// Package scpi provides a raw TCP/SCPI client for Rigol oscilloscopes.
// The scope listens on port 5555; all commands are newline-terminated strings.
package scpi

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	port           = "5555"
	defaultTimeout = 10 * time.Second // normal queries — short enough to detect dead connections quickly
	slowTimeout    = 60 * time.Second // autoscale, completion barriers, screenshot block reads
)

// Client holds a single TCP connection to the scope.
// All methods are NOT safe for concurrent use; callers must serialise access.
type Client struct {
	conn   net.Conn
	reader *bufio.Reader // created once — recreating discards buffered bytes
}

// NewClient wraps an established connection. It is primarily useful for
// transports and tests that provide their own net.Conn.
func NewClient(conn net.Conn) *Client {
	return &Client{conn: conn, reader: bufio.NewReaderSize(conn, 1<<20)}
}

// Dial opens a TCP connection to the scope at ip:5555 and returns a Client.
func Dial(ip string) (*Client, error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, port), defaultTimeout)
	if err != nil {
		return nil, fmt.Errorf("scpi: connect %s: %w", ip, err)
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(15 * time.Second)
	}
	return NewClient(conn), nil
}

// Close closes the underlying TCP connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// Write sends a SCPI command (without waiting for a response).
func (c *Client) Write(cmd string) error {
	if err := c.conn.SetDeadline(time.Now().Add(defaultTimeout)); err != nil {
		return err
	}
	_, err := fmt.Fprintf(c.conn, "%s\n", cmd)
	return err
}

// Query sends a SCPI query and returns the response (trailing newline stripped).
func (c *Client) Query(cmd string) (string, error) {
	if err := c.conn.SetDeadline(time.Now().Add(defaultTimeout)); err != nil {
		return "", err
	}
	if _, err := fmt.Fprintf(c.conn, "%s\n", cmd); err != nil {
		return "", err
	}
	resp, err := c.reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(resp, "\r\n"), nil
}

// QuerySlow is like Query but uses a longer deadline for blocking operations
// such as :AUToscale;*WAI;*OPC? which can take several seconds.
func (c *Client) QuerySlow(cmd string) (string, error) {
	if err := c.conn.SetDeadline(time.Now().Add(slowTimeout)); err != nil {
		return "", err
	}
	if _, err := fmt.Fprintf(c.conn, "%s\n", cmd); err != nil {
		return "", err
	}
	resp, err := c.reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(resp, "\r\n"), nil
}

// WriteSlow is like Write but extends the deadline for blocking writes (e.g., DHO :AUToset).
func (c *Client) WriteSlow(cmd string) error {
	if err := c.conn.SetDeadline(time.Now().Add(slowTimeout)); err != nil {
		return err
	}
	_, err := fmt.Fprintf(c.conn, "%s\n", cmd)
	return err
}

// ReadBlock reads an IEEE 488.2 definite-length block response.
// The caller must have already written the query command with Write().
// Format: #N<length><payload>\n where N = number of digits in <length>.
func (c *Client) ReadBlock() ([]byte, error) {
	if err := c.conn.SetDeadline(time.Now().Add(slowTimeout)); err != nil {
		return nil, err
	}
	return readBlock(c.reader)
}

// Sync blocks until all prior commands have finished. *WAI guarantees that the
// following *OPC? is not executed until the current operation completes; a bare
// *OPC? is only a status query and may return 0 while an operation is in progress.
func (c *Client) Sync() error {
	resp, err := c.QuerySlow("*WAI;*OPC?")
	if err != nil {
		return err
	}
	if strings.TrimSpace(resp) != "1" {
		return fmt.Errorf("scpi: *WAI;*OPC? returned %q, expected 1", resp)
	}
	return nil
}

// CheckError drains the SCPI error queue and returns the first error, or "" if clear.
// Capped at 16 reads to avoid infinite loops.
func (c *Client) CheckError() (string, error) {
	var first string
	for i := 0; i < 16; i++ {
		resp, err := c.Query(":SYSTem:ERRor?")
		if err != nil {
			return first, err
		}
		if resp == "0" || strings.HasPrefix(resp, "0,") {
			return first, nil
		}
		if first == "" {
			first = resp
		}
	}
	return first, nil
}

// IsRetryable reports whether err warrants a reconnect-and-retry.
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return true
	}
	var netErr *net.OpError
	if ok := isOpError(err, &netErr); ok {
		return true
	}
	return false
}

func isOpError(err error, target **net.OpError) bool {
	e := err
	for e != nil {
		if ne, ok := e.(*net.OpError); ok {
			*target = ne
			return true
		}
		// unwrap one level
		type unwrapper interface{ Unwrap() error }
		if u, ok := e.(unwrapper); ok {
			e = u.Unwrap()
		} else {
			break
		}
	}
	return false
}
